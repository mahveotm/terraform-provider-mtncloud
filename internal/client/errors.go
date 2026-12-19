package client

import (
	"fmt"
	"regexp"
	"strings"
)

// Direct VM refusals and failed catalog jobs can echo the request. Only
// expose a recognized currency and the amount over the limit.
var priceOverage = regexp.MustCompile(`(?i)\bexceed(?:s|ed)?\s+price\s+policy\s+limits?\s+by\s+(NGN|USD)\s*((?:[0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)\.[0-9]{2})\b`)

func pricePolicyMessage(text string) string {
	if match := priceOverage.FindStringSubmatch(text); match != nil {
		return fmt.Sprintf("MTN reports %s %s over the limit set by the price policy. The service price is unknown. Check for partial resources and resolve the spending limit before retrying.", strings.ToUpper(match[1]), match[2])
	}
	return ""
}

// Read only the policy field. MTN can echo credential-bearing order
// inputs in sibling error fields.
func policyRefusal(fields map[string]any) string {
	policy, _ := fields["policyErrorMessage"].(string)
	if message := pricePolicyMessage(policy); message != "" {
		return message
	}
	if strings.Contains(strings.ToLower(policy), "price policy") {
		return "MTN rejected the request under a price policy. Check for partial resources and review the spending limit before retrying."
	}
	return ""
}

type APIError struct {
	StatusCode int
	Message    string
	Body       map[string]any
	Forbidden  ForbiddenKind
	Operation  string
	Reference  string
}

func (e *APIError) Error() string {
	if e.StatusCode == 0 {
		return e.Message
	}
	if e.StatusCode >= 200 && e.StatusCode < 300 {
		return "MTN Cloud refused the request: " + e.Message
	}
	message := fmt.Sprintf("mtn cloud api error %d", e.StatusCode)
	if e.Operation != "" {
		message += " (" + e.Operation + ")"
	}
	message += ": " + e.Message
	if e.Reference != "" {
		message += " Support reference: " + e.Reference
	}
	return message
}

func IsNotFound(err error) bool {
	apiErr, ok := err.(*APIError)
	return ok && apiErr.StatusCode == 404
}
