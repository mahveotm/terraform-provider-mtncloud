package client

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// ForbiddenKind describes the evidence in a denial, not the user's actual role.
type ForbiddenKind string

const (
	ForbiddenAPI      ForbiddenKind = "api"
	ForbiddenFirewall ForbiddenKind = "firewall"
	ForbiddenUnknown  ForbiddenKind = "unknown"
)

var (
	referencePattern = regexp.MustCompile(`(?i)\breference(?:\s*(?:id|number))?(?:\s*[:#]\s*|\s+)([a-z0-9][a-z0-9._-]{5,95})(?:\s|$)`)
	requestIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{5,95}$`)
)

// Do not retain or echo denial bodies. Proxies can reflect credentials, the
// original URL or an entire login page. Only report a bounded support ID.
func forbiddenError(resp *http.Response) *APIError {
	e := &APIError{StatusCode: http.StatusForbidden, Forbidden: ForbiddenUnknown}
	if req := resp.Request; req != nil && req.URL != nil {
		e.Operation = req.Method + " " + req.URL.EscapedPath()
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err == nil {
		e.Forbidden, e.Reference = classifyForbidden(data)
	}
	for _, header := range []string{"X-Request-ID", "X-Correlation-ID"} {
		if id := resp.Header.Get(header); e.Reference == "" && requestIDPattern.MatchString(id) {
			e.Reference = id
		}
	}
	switch e.Forbidden {
	case ForbiddenAPI:
		e.Message = "MTN Cloud denied this API operation. Check the account role, token scope and access to the selected project."
	case ForbiddenFirewall:
		e.Message = "The request appears to have been blocked by a web firewall. Ask MTN Cloud support to review the block."
	default:
		e.Message = "Access denied. The response does not identify the cause. Check the network, proxy and IP access policies with MTN Cloud support."
	}
	return e
}

// Explicit firewall markers take precedence over the response format.
// Some gateways return a JSON error even when MTN never saw the request.
func classifyForbidden(data []byte) (ForbiddenKind, string) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(data, &obj) == nil {
		kind := ForbiddenUnknown
		for _, key := range []string{"success", "error", "errors", "message", "msg", "error_description"} {
			raw, ok := obj[key]
			if !ok {
				continue
			}
			kind = ForbiddenAPI
			var message string
			if json.Unmarshal(raw, &message) == nil && strings.Contains(strings.ToLower(message), "blocked by waf") {
				return ForbiddenFirewall, supportReference(message)
			}
		}
		return kind, ""
	}
	page := visibleText(data)
	lower := strings.ToLower(page)
	if strings.Contains(lower, "access restricted") || strings.Contains(lower, "blocked by waf") {
		return ForbiddenFirewall, supportReference(page)
	}
	return ForbiddenUnknown, ""
}

func supportReference(text string) string {
	if m := referencePattern.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

func visibleText(data []byte) string {
	z := html.NewTokenizer(bytes.NewReader(data))
	var text strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(text.String()), " ")
		case html.StartTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style":
				z.Next()
			}
		case html.TextToken:
			text.Write(z.Text())
			text.WriteByte(' ')
		}
	}
}
