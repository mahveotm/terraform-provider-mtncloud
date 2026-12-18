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
	Code       string
	InstanceID int64
	Values     map[string]any
}

func (c *Client) ValidateCatalogOrder(ctx context.Context, req CatalogOrderRequest) error {
	_, err := c.prepareCatalogOrder(ctx, req)
	return err
}

func (c *Client) prepareCatalogOrder(ctx context.Context, req CatalogOrderRequest) (map[string]any, error) {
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
	values, err := c.validateCatalogForm(ctx, item.ID, fields, req.Values)
	if err != nil {
		return nil, fmt.Errorf("catalog item %q: %w", req.Code, err)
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
		if errors.As(err, &api) && api.StatusCode >= 400 && api.StatusCode < 500 {
			return 0, fmt.Errorf("catalog order rejected (%s). Check Catalog > Inventory before retrying", optionalReadIssue(err))
		}
		return 0, fmt.Errorf("catalog order outcome unknown (%s). Check Catalog > Inventory before retrying", optionalReadIssue(err))
	}
	if len(response.Order.Items) != 1 || response.Order.Items[0].ID <= 0 {
		return 0, fmt.Errorf("catalog order returned no unique item ID. Check Catalog > Inventory before retrying")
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

// WaitForCatalogExecution is only for products that publish execution
// status. ORDERED alone does not prove workflow or service readiness.
func (c *Client) WaitForCatalogExecution(ctx context.Context, id int64) (*CatalogOrder, error) {
	if id <= 0 {
		return nil, fmt.Errorf("invalid catalog inventory ID")
	}
	last := "not visible"
	for {
		item, err := c.GetCatalogOrder(ctx, id)
		if err == nil {
			if catalogFailure(item.Status) {
				return item, fmt.Errorf("catalog item %d ended with status %q", id, item.Status)
			}
			last = "no execution status"
			if item.Execution != nil {
				status := item.Execution.Status
				if catalogFailure(status) {
					return item, fmt.Errorf("catalog item %d workflow ended with status %q", id, status)
				}
				switch strings.ToLower(status) {
				case "success", "complete", "completed":
					return item, nil
				}
				if safe := diagnosticText(status); safe != "" {
					last = safe
				}
			}
		} else if !IsNotFound(err) && ctx.Err() == nil {
			return nil, fmt.Errorf("cannot verify catalog item %d (%s). Check Catalog > Inventory before retrying", id, optionalReadIssue(err))
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("catalog item %d outcome unknown (last observation %q). Check Catalog > Inventory before retrying: %w", id, last, ctx.Err())
		case <-time.After(3 * time.Second):
		}
	}
}
