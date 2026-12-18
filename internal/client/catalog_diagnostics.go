package client

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// MTN can return ORDERED for a failed workflow. Execution events may contain
// credentials and entire request bodies. Only extract allowlisted facts.
var priceOverage = regexp.MustCompile(`(?i)\bexceed(?:s|ed)?\s+price\s+policy\s+limits?\s+by\s+(NGN|USD)\s*((?:[0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)\.[0-9]{2})\b`)

// Keep only safe evidence. Event text may include the entire form and password.
type catalogEvidence struct {
	failure     error
	instanceID  int64
	processVM   int64
	processApp  int64
	unavailable bool
}

func (e *catalogEvidence) link(id int64) {
	if id <= 0 || e.instanceID == id {
		return
	}
	if e.instanceID != 0 {
		e.instanceID = -1
		return
	}
	e.instanceID = id
}

func catalogComplete(status string) bool {
	switch strings.ToLower(status) {
	case "success", "complete", "completed":
		return true
	}
	return false
}

type catalogJob struct {
	ID      int64
	Status  string
	Process struct {
		Status     string
		InstanceID int64
		AppID      int64
		Events     []struct {
			ID, InstanceID        int64
			Status, Error, Output string
		}
	}
}

func (c *Client) CatalogOrderFailure(ctx context.Context, item *CatalogOrder) error {
	return c.inspectCatalog(ctx, item, true).failure
}

// Peering has its own membership checks. Inspect completed event output for
// order receipts without altering the peering wait or its retry semantics.
func (c *Client) inspectCatalog(ctx context.Context, item *CatalogOrder, inspectSuccess bool) catalogEvidence {
	var evidence catalogEvidence
	status := item.Status
	exec := item.Execution
	if !catalogFailure(status) {
		if exec == nil {
			return evidence
		}
		status = exec.Status
	}
	failed := catalogFailure(status)
	if !failed && (!inspectSuccess || !catalogComplete(status)) {
		return evidence
	}
	summary := fmt.Sprintf("Catalog item %d", item.ID)
	const recovery = "Check Catalog > Inventory for partial resources before retrying."
	var reason string
	if exec != nil && exec.ID != nil && *exec.ID > 0 {
		summary += fmt.Sprintf(", execution %d", *exec.ID)
		ctx, cancel := context.WithTimeout(ctx, optionalReadTimeout)
		defer cancel()
		var res struct{ JobExecution catalogJob }
		err := c.get(ctx, fmt.Sprintf("/job-executions/%d", *exec.ID), nil, &res)
		if err != nil || res.JobExecution.ID != *exec.ID {
			evidence.unavailable = true
			reason = "Execution details are unavailable. " + recovery
		} else {
			var eventID int64
			var rejected bool
			rejected, eventID, reason = res.JobExecution.inspect(&evidence)
			if !failed && rejected {
				if eventID > 0 {
					summary += fmt.Sprintf(", event %d", eventID)
				}
				if reason == "" {
					reason = recovery
				}
				evidence.failure = fmt.Errorf("%s reports workflow completion but a provisioning operation failed. %s", summary, reason)
			}
		}
	}
	if failed {
		if reason == "" {
			reason = recovery
		}
		evidence.failure = fmt.Errorf("%s ended with status %q. %s", summary, strings.ToLower(status), reason)
	}
	return evidence
}

func (j *catalogJob) inspect(e *catalogEvidence) (rejected bool, eventID int64, reason string) {
	if catalogComplete(j.Status) && catalogComplete(j.Process.Status) {
		// An application workflow may also reference a member VM.
		// That member cannot be claimed for standalone VM removal.
		if j.Process.AppID == 0 {
			e.processVM = j.Process.InstanceID
		}
		e.processApp = j.Process.AppID
	}
	e.link(j.Process.InstanceID)
	rejected = catalogFailure(j.Status) || catalogFailure(j.Process.Status)
	for _, event := range j.Process.Events {
		e.link(event.InstanceID)
		if denied, detail := catalogEventResult(event.Output, e); denied {
			return true, event.ID, detail
		}
		if catalogFailure(event.Status) {
			rejected = true
			if reason == "" {
				eventID = event.ID
				reason = catalogFailureReason(event.Error + "\n" + event.Output)
			}
		}
	}
	return rejected, eventID, reason
}

// MTN prints a multi-line request followed by a standalone JSON response.
// Only interpret a top-level success flag. A nested flag, quoted example,
// or price-policy phrase in a successful log isn't a provisioning result.
func catalogEventResult(output string, evidence *catalogEvidence) (bool, string) {
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") || !strings.HasSuffix(line, "}") {
			continue
		}
		var result struct {
			Success  *Flag
			Msg      json.RawMessage
			Errors   json.RawMessage
			Instance json.RawMessage
		}
		if json.Unmarshal([]byte(line), &result) != nil || result.Success == nil {
			continue
		}
		if !*result.Success {
			return true, catalogFailureReason(string(result.Msg) + "\n" + string(result.Errors))
		}
		var vm struct{ ID int64 }
		if json.Unmarshal(result.Instance, &vm) == nil {
			evidence.link(vm.ID)
		}
	}
	return false, ""
}

func catalogFailureReason(text string) string {
	if match := priceOverage.FindStringSubmatch(text); match != nil {
		return fmt.Sprintf("The request exceeded the price policy limit by %s %s. This is the amount over the limit. The service price is unknown. Check for partial resources and resolve the spending limit before submitting another order.", strings.ToUpper(match[1]), match[2])
	}
	if strings.Contains(text, "API request failed with HTTP status 400") {
		return "MTN rejected a workflow request (HTTP 400). Check the submitted settings and Catalog > Inventory for partial resources before retrying."
	}
	return ""
}
