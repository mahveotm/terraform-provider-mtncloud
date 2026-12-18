package client

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// MTN can return ORDERED for a failed workflow. Execution events may contain
// credentials and entire request bodies. Only extract allowlisted facts.
var priceOverage = regexp.MustCompile(`(?i)\bexceed(?:s|ed)?\s+price\s+policy\s+limits?\s+by\s+(NGN|USD)\s*((?:[0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)\.[0-9]{2})\b`)

func (c *Client) CatalogOrderFailure(ctx context.Context, item *CatalogOrder) error {
	status := item.Status
	if !catalogFailure(status) {
		if item.Execution == nil || !catalogFailure(item.Execution.Status) {
			return nil
		}
		status = item.Execution.Status
	}
	summary := fmt.Sprintf("Catalog item %d", item.ID)
	var detail string
	if e := item.Execution; e != nil && e.ID != nil && *e.ID > 0 {
		summary += fmt.Sprintf(", execution %d", *e.ID)
		if catalogFailure(e.Status) {
			detail = c.executionFailureDetail(ctx, *e.ID)
		}
	}
	if detail == "" {
		detail = "Review the workflow in Catalog > Inventory and check for partial resources before retrying."
	}
	return fmt.Errorf("%s ended with status %q. %s", summary, strings.ToLower(status), detail)
}

func (c *Client) executionFailureDetail(ctx context.Context, id int64) string {
	ctx, cancel := context.WithTimeout(ctx, optionalReadTimeout)
	defer cancel()
	var response struct {
		JobExecution struct {
			ID      int64
			Process struct {
				Events []struct{ Status, Error, Output string }
			}
		}
	}
	if err := c.get(ctx, fmt.Sprintf("/job-executions/%d", id), nil, &response); err != nil || response.JobExecution.ID != id {
		return "Execution details are unavailable. Check Catalog > Inventory and verify whether any resources were created before retrying."
	}
	var requestFailed bool
	for _, event := range response.JobExecution.Process.Events {
		if !catalogFailure(event.Status) {
			continue
		}
		for _, text := range []string{event.Error, event.Output} {
			if match := priceOverage.FindStringSubmatch(text); match != nil {
				return fmt.Sprintf("The request exceeded the price policy limit by %s %s. This is the amount over the limit. The service price is unknown. Check for partial resources and resolve the spending limit before submitting another order.", strings.ToUpper(match[1]), match[2])
			}
			if strings.Contains(text, "API request failed with HTTP status 400") {
				requestFailed = true
			}
		}
	}
	if requestFailed {
		return "MTN rejected a workflow request (HTTP 400). Check the submitted settings and Catalog > Inventory for partial resources before retrying."
	}
	return ""
}
