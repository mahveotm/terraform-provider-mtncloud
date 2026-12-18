package client

import "fmt"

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
