package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// An optional lookup may be unavailable to a customer role. Never use this
// policy for a managed resource, a mutation or its confirmation.
func optionalReadUnavailable(err error) bool {
	var api *APIError
	return errors.As(err, &api) && (api.StatusCode == http.StatusNotFound ||
		(api.StatusCode == http.StatusForbidden && api.Forbidden == ForbiddenAPI))
}

// Only include the safe 403 diagnostic. Other error bodies can contain
// credentials or script output.
func optionalReadIssue(err error) string {
	var api *APIError
	if errors.As(err, &api) {
		if api.StatusCode == http.StatusForbidden && api.Forbidden != "" {
			return api.Error()
		}
		if api.StatusCode > 0 {
			return fmt.Sprintf("HTTP %d", api.StatusCode)
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "lookup timed out"
	}
	return "unreadable response"
}

const optionalReadTimeout = 5 * time.Second
