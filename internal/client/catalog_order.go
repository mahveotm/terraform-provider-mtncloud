package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// CatalogOrderRequest is for typed resource adapters. Values use the live
// form's keys. Never log a request: it may contain write-only credentials.
type CatalogOrderRequest struct {
	Code             string
	ProductID        int64 // Optional binding to the product whose form the adapter resolved.
	InstanceID       int64
	Values           map[string]any
	version          catalogVersion
	lockedNumbers    map[string]int64
	disallowDefaults []string // Never inherit these settings from the live form.
}

func (c *Client) ValidateCatalogOrder(ctx context.Context, req CatalogOrderRequest) error {
	_, err := c.prepareCatalogOrder(ctx, req)
	return err
}

func (c *Client) prepareCatalogOrder(ctx context.Context, req CatalogOrderRequest) (map[string]any, error) {
	if c.PlacementEnforced() {
		return nil, fmt.Errorf("placement policy cannot verify catalog workflow destinations")
	}
	if req.Code == "" {
		return nil, fmt.Errorf("a product code is required to order a workflow")
	}
	items, err := c.ListCatalogItems(ctx)
	if err != nil {
		return nil, err
	}
	item, err := findCatalogItem(items, 0, req.Code, "")
	if err != nil {
		return nil, fmt.Errorf("resolve catalog workflow %q: %w", req.Code, err)
	}
	if req.ProductID != 0 && req.ProductID != item.ID {
		return nil, fmt.Errorf("catalog product changed during order preparation. Refresh before retrying")
	}
	if item.Enabled == nil || !*item.Enabled || item.Type != "workflow" {
		return nil, fmt.Errorf("cannot confirm an enabled catalog workflow for code %q", req.Code)
	}
	// MTN accepts the current name, even though the resource uses a stable code.
	for _, p := range items {
		if p.ID != item.ID && strings.EqualFold(p.Name, item.Name) {
			return nil, fmt.Errorf("ambiguous catalog name for code %q", req.Code)
		}
	}
	data := map[string]any{"type": map[string]string{"name": item.Name}, "context": item.Context}
	switch item.Context {
	case "appliance":
		if req.InstanceID != 0 {
			return nil, fmt.Errorf("catalog item %q does not accept an instance target", req.Code)
		}
	case "instance":
		if req.InstanceID <= 0 {
			return nil, fmt.Errorf("catalog item %q requires an instance target", req.Code)
		}
		data["targets"] = []map[string]string{{"id": strconv.FormatInt(req.InstanceID, 10)}}
	default:
		return nil, fmt.Errorf("unsupported order context for catalog item %q", req.Code)
	}
	fields, err := c.readCatalogForm(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("cannot verify form for catalog item %q", req.Code)
	}
	values, err := c.validateCatalogForm(ctx, item.ID, fields, req)
	if err != nil {
		return nil, fmt.Errorf("catalog item %q: %w", req.Code, err)
	}
	for _, key := range req.disallowDefaults {
		if _, explicit := req.Values[key]; !explicit && !missingFormValue(values[key]) {
			return nil, fmt.Errorf("catalog field %q has an unexpected default. Refusing to submit the order", key)
		}
	}
	data["config"] = values
	return map[string]any{"order": map[string]any{"items": []any{data}}}, nil
}

// SubmitCatalogOrder rechecks the form at apply. Return the inventory ID
// before waiting so the caller can retain it even if later reads fail.
func (c *Client) SubmitCatalogOrder(ctx context.Context, req CatalogOrderRequest) (int64, error) {
	payload, err := c.prepareCatalogOrder(ctx, req)
	if err != nil {
		return 0, err
	}
	var response struct {
		Order struct{ Items []struct{ ID int64 } }
	}
	// An order can be billable. Disable transport redirects and the normal
	// 429 retry for this POST only, without modifying the shared client.
	once := *c
	once.maxRetries = 0
	transport := *c.httpClient
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	once.httpClient = &transport
	if err := once.post(ctx, "/catalog/orders", payload, &response); err != nil {
		// MTN can echo submitted fields in its error body.
		var api *APIError
		if errors.As(err, &api) && api.StatusCode >= 400 && api.StatusCode < 500 && api.StatusCode != http.StatusRequestTimeout {
			fields, _ := api.Body["errors"].(map[string]any)
			if message := policyRefusal(fields); message != "" {
				return 0, fmt.Errorf("catalog order rejected (HTTP %d). %s", api.StatusCode, message)
			}
			return 0, fmt.Errorf("catalog order rejected (%s). Check Catalog > Inventory before retrying", optionalReadIssue(err))
		}
		return 0, fmt.Errorf("%w (%s). Check Catalog > Inventory before retrying", ErrCatalogOutcomeUnknown, optionalReadIssue(err))
	}
	if len(response.Order.Items) != 1 || response.Order.Items[0].ID <= 0 {
		return 0, fmt.Errorf("%w because MTN returned no unique item ID. Check Catalog > Inventory before retrying", ErrCatalogOutcomeUnknown)
	}
	return response.Order.Items[0].ID, nil
}

func catalogFailure(s string) bool {
	switch strings.ToLower(s) {
	case "failed", "failure", "error", "cancelled", "canceled", "rejected", "denied":
		return true
	}
	return false
}

// ErrCatalogOutcomeUnknown means the POST may have succeeded without a usable receipt.
var ErrCatalogOutcomeUnknown = errors.New("catalog order outcome unknown")

// A workflow can finish before its service is visible. The resource adapter
// supplies a read-only readiness check. A terminal failure is distinct from
// a read error: only the latter leaves an order pending.
type catalogCheck struct {
	evidence    catalogEvidence
	item        *CatalogOrder
	done        bool
	observation string
}

type catalogReady func(context.Context) (bool, error)

func (c *Client) checkCatalog(ctx context.Context, id int64, ready catalogReady) (catalogCheck, error) {
	if id <= 0 {
		return catalogCheck{}, fmt.Errorf("invalid catalog inventory ID")
	}
	item, err := c.GetCatalogOrder(ctx, id)
	if IsNotFound(err) {
		return catalogCheck{observation: "not visible"}, nil
	}
	if err != nil {
		return catalogCheck{observation: "inventory read interrupted"}, fmt.Errorf("cannot verify catalog item %d (%s). Check Catalog > Inventory before retrying", id, optionalReadIssue(err))
	}
	check := catalogCheck{item: item, observation: "waiting for execution"}
	check.evidence = c.inspectCatalog(ctx, item, ready == nil)
	if err := check.evidence.failure; err != nil {
		check.done = true
		return check, err
	}
	if item.Execution == nil {
		return check, nil
	}
	if catalogComplete(item.Execution.Status) {
		check.done = true
		if ready != nil {
			check.observation = "workflow completed, waiting for inventory"
			ok, err := ready(ctx)
			check.done = ok && err == nil
			if err != nil {
				return check, fmt.Errorf("cannot confirm service inventory after catalog item %d (%s). Refresh before retrying", id, optionalReadIssue(err))
			}
		}
	}
	return check, nil
}

func (c *Client) waitCatalog(ctx context.Context, id int64, ready catalogReady) (catalogCheck, error) {
	for {
		check, err := c.checkCatalog(ctx, id, ready)
		if check.done || (err != nil && ctx.Err() == nil) {
			return check, err
		}
		select {
		case <-ctx.Done():
			return check, fmt.Errorf("catalog item %d outcome unknown (%s). Check Catalog > Inventory before retrying: %w", id, check.observation, ctx.Err())
		case <-time.After(3 * time.Second):
		}
	}
}

// WaitForCatalogExecution checks execution only. ORDERED is not completion.
func (c *Client) WaitForCatalogExecution(ctx context.Context, id int64) (*CatalogOrder, error) {
	check, err := c.waitCatalog(ctx, id, nil)
	return check.item, err
}

// A completed workflow is still unverified until product-specific evidence
// establishes delivery. Receipt-only workflows never confer VM ownership.
func receiptStatus(item *CatalogOrder, evidence catalogEvidence) (string, error) {
	if evidence.failure != nil {
		return "failed", evidence.failure
	}
	if item.Execution == nil || !catalogComplete(item.Execution.Status) {
		return "pending", nil
	}
	return "unverified", nil
}

func (c *Client) WaitForCatalogReceipt(ctx context.Context, id int64) (*CatalogOrder, string, error) {
	check, err := c.waitCatalog(ctx, id, nil)
	if err != nil && check.evidence.failure == nil {
		return check.item, "unverified", err
	}
	status, issue := receiptStatus(check.item, check.evidence)
	return check.item, status, issue
}

func (c *Client) VerifyCatalogReceipt(ctx context.Context, item *CatalogOrder) (string, error) {
	return receiptStatus(item, c.inspectCatalog(ctx, item, true))
}
