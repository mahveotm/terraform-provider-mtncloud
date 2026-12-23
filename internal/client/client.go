package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const DefaultURL = "https://console.cloud.mtn.ng"

// DefaultMaxRetries is the number of additional attempts made for retryable
// failures when Config.MaxRetries is not set.
const DefaultMaxRetries = 3

type Config struct {
	URL                 string
	Token               string
	TokenFile           string
	Username            string
	Password            string
	Timeout             time.Duration
	Insecure            bool
	ExpectedTenantID    int64
	AllowedPrincipalIDs []int64
	PlacementPolicy     *PlacementPolicy
	// MaxRetries is the number of retries for transient failures (429/5xx,
	// network errors). When zero, DefaultMaxRetries is used; use a negative
	// value to disable retries.
	MaxRetries int
}

type Client struct {
	clusterChanges      *sync.Map
	singleAttempt       bool
	mos                 *mosCache
	recovery            *recoveryGuard
	powerGate           chan struct{}
	lbTaskID            *atomic.Int64
	lbWrites            chan struct{}
	baseURL             string
	apiURL              string
	session             *authSession
	tokenFile           string
	expectedTenantID    int64
	allowedPrincipalIDs []int64
	placementPolicy     *PlacementPolicy
	username            string
	password            string
	httpClient          *http.Client
	maxRetries          int
}

func New(config Config) (*Client, error) {
	baseURL := strings.TrimRight(config.URL, "/")
	if baseURL == "" {
		baseURL = DefaultURL
	}
	if err := config.validateIdentity(baseURL); err != nil {
		return nil, err
	}
	timeout := config.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	maxRetries := config.MaxRetries
	switch {
	case maxRetries == 0:
		maxRetries = DefaultMaxRetries
	case maxRetries < 0:
		maxRetries = 0
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	if config.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
	}

	return &Client{
		clusterChanges:      new(sync.Map),
		mos:                 &mosCache{gate: make(chan struct{}, 1)},
		recovery:            &recoveryGuard{},
		powerGate:           make(chan struct{}, 1),
		lbTaskID:            new(atomic.Int64),
		lbWrites:            make(chan struct{}, 1),
		baseURL:             baseURL,
		apiURL:              baseURL + "/api",
		session:             &authSession{gate: make(chan struct{}, 1), token: config.Token},
		tokenFile:           config.TokenFile,
		expectedTenantID:    config.ExpectedTenantID,
		allowedPrincipalIDs: slices.Clone(config.AllowedPrincipalIDs),
		placementPolicy:     config.PlacementPolicy,
		username:            config.Username,
		password:            config.Password,
		httpClient: &http.Client{
			// Never replay a write after a redirected response or forward credentials.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Timeout:       timeout,
			Transport:     transport,
		},
		maxRetries: maxRetries,
	}, nil
}

// Catalog submissions copy Client to override the retry budget. Keep mutable
// credentials and verification state behind the same gate across all copies.
type authSession struct {
	gate     chan struct{}
	token    string
	verified bool
	tenantID int64
	// Only a private review session pins the first verified principal.
	reviewPrincipal *int64
}

// Concurrent requests share one login. Refresh only the rejected credential,
// so a late 401 cannot discard a newer token. Waiters can cancel independently.
func (c *Client) accessToken(ctx context.Context, rejected string) (string, error) {
	s := c.session
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if rejected != "" && s.token == rejected {
		s.token = ""
		s.verified = false
	}
	if s.verified {
		return s.token, nil
	}
	if c.placementPolicy != nil {
		if err := c.placementPolicy.validate(c.baseURL); err != nil {
			return "", err
		}
	}
	if s.token == "" && c.tokenFile != "" {
		const limit = 64 << 10
		info, err := os.Stat(c.tokenFile)
		if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
			return "", fmt.Errorf("expected a readable regular MTN Cloud token file of at most 64 KiB")
		}
		file, err := os.Open(c.tokenFile)
		if err != nil {
			return "", fmt.Errorf("cannot open MTN Cloud token file")
		}
		defer file.Close()
		raw, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil || len(raw) > limit {
			return "", fmt.Errorf("cannot read MTN Cloud token file")
		}
		value := strings.TrimSpace(string(raw))
		if value == "" || strings.ContainsAny(value, " \t\r\n") {
			return "", fmt.Errorf("expected one nonempty token in MTN Cloud token file")
		}
		s.token = value
	}
	if err := c.login(ctx); err != nil {
		return "", err
	}
	if c.guarded() {
		if err := c.checkIdentity(ctx); err != nil {
			// Pick up a corrected file or reauthenticate on the next request.
			if c.tokenFile != "" || c.username != "" {
				s.token = ""
			}
			return "", err
		}
	}
	s.verified = true
	return s.token, nil
}

func (c *Client) login(ctx context.Context) error {
	if c.session.token != "" {
		return nil
	}
	if c.username == "" || c.password == "" {
		return &APIError{Message: "provide either token or username/password"}
	}

	form := url.Values{}
	form.Set("username", c.username)
	form.Set("password", c.password)

	u, err := url.Parse(c.baseURL + "/oauth/token")
	if err != nil {
		return err
	}
	q := u.Query()
	q.Set("grant_type", "password")
	q.Set("scope", "write")
	q.Set("client_id", "morph-cli")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if c.guarded() {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("MTN Cloud login request failed")
		}
		return err
	}
	defer resp.Body.Close()

	var body struct {
		AccessToken string `json:"access_token"`
	}
	if err := decodeResponse(resp, &body); err != nil {
		if c.guarded() {
			return fmt.Errorf("MTN Cloud login failed (HTTP %d)", resp.StatusCode)
		}
		return err
	}
	if body.AccessToken == "" {
		return &APIError{StatusCode: resp.StatusCode, Message: "authentication response did not include access_token"}
	}
	c.session.token = body.AccessToken
	return nil
}

// Use for a single submission whose preconditions cannot safely be
// assumed after throttling or session renewal. Poll with the original client.
func (c *Client) withoutWriteRetry() *Client {
	once := *c
	once.singleAttempt = true
	return &once
}

func (c *Client) get(ctx context.Context, path string, query map[string]string, out any) error {
	return c.do(ctx, http.MethodGet, path, query, nil, out)
}

func (c *Client) post(ctx context.Context, path string, payload any, out any) error {
	return c.do(ctx, http.MethodPost, path, nil, payload, out)
}

func (c *Client) put(ctx context.Context, path string, payload any, out any) error {
	return c.do(ctx, http.MethodPut, path, nil, payload, out)
}

func (c *Client) delete(ctx context.Context, path string, query map[string]string) error {
	var out map[string]any
	return c.do(ctx, http.MethodDelete, path, query, nil, &out)
}

func (c *Client) do(ctx context.Context, method, path string, query map[string]string, payload any, out any) error {
	return c.doChecked(ctx, method, path, query, payload, out, nil)
}

// Run destination and deletion checks inside the retry loop. Deletion
// protection is independent of placement and runs after placement reads.
func (c *Client) doChecked(ctx context.Context, method, path string, query map[string]string, payload, out any, check func() error) error {
	if method == http.MethodDelete {
		return c.doWithChecks(ctx, method, path, query, payload, out, nil, check)
	}
	return c.doWithChecks(ctx, method, path, query, payload, out, check, nil)
}

// Binding checks run on every attempt, even when placement policy is disabled.
func (c *Client) doWithChecks(ctx context.Context, method, path string, query map[string]string, payload, out any, check, beforeWrite func() error) error {
	token, err := c.accessToken(ctx, "")
	if err != nil {
		// A 404 from the token endpoint cannot confirm a missing resource.
		return fmt.Errorf("authenticate MTN Cloud request: %w", err)
	}

	u, err := url.Parse(c.apiURL + "/" + strings.TrimLeft(path, "/"))
	if err != nil {
		return err
	}
	q := u.Query()
	for key, value := range query {
		if value != "" {
			q.Set(key, value)
		}
	}
	u.RawQuery = q.Encode()

	var payloadBytes []byte
	if payload != nil {
		payloadBytes, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}

	renewed := false
	var retryAfter time.Duration
	for attempt := 0; ; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoffDelay(attempt, retryAfter)):
			}
		}

		// A target can change during a rate-limit delay or token refresh.
		// Refresh the evidence on every attempt, including DELETE retries.
		if c.placementPolicy != nil && method != http.MethodGet {
			if err := c.checkPlacementWrite(ctx, method, path, check); err != nil {
				return err
			}
		}
		if beforeWrite != nil {
			if err := beforeWrite(); err != nil {
				return err
			}
		}
		if beforeWrite != nil || c.placementPolicy != nil && method != http.MethodGet {
			token, err = c.accessToken(ctx, "")
			if err != nil {
				return fmt.Errorf("verify MTN Cloud session: %w", err)
			}
		}
		var body io.Reader
		if payloadBytes != nil {
			body = bytes.NewReader(payloadBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "terraform-provider-mtncloud")
		req.Header.Set("Authorization", "Bearer "+token)
		if payloadBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		if c.placementPolicy != nil {
			if err := c.placementPolicy.validate(c.baseURL); err != nil {
				return err
			}
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			// Network/transport error: retry only idempotent reads.
			if attempt < c.maxRetries && method == http.MethodGet {
				continue
			}
			return err
		}

		if !c.singleAttempt && resp.StatusCode == http.StatusUnauthorized && !renewed && (c.username != "" || c.tokenFile != "") {
			renewed = true
			_ = resp.Body.Close()
			previous := token
			token, err = c.accessToken(ctx, previous)
			if err != nil {
				return fmt.Errorf("renew MTN Cloud authentication: %w", err)
			}
			if token == previous {
				return &APIError{StatusCode: 401, Message: "token refused and unchanged after renewal"}
			}
			attempt--
			retryAfter = 0
			continue
		}
		if !c.singleAttempt && attempt < c.maxRetries && shouldRetry(method, resp.StatusCode) {
			retryAfter = c.retryDelayHint(resp)
			_ = resp.Body.Close()
			continue
		}

		defer resp.Body.Close()
		return decodeResponse(resp, out)
	}
}

// The MTN console can throttle the whole tenant, including /whoami, for
// longer than our short backoff. A guarded operation makes several reads
// to verify one write. Wait a rate-limit window when no hint is provided,
// just as the instance and deletion pollers do. Keep legacy retries intact.
func (c *Client) retryDelayHint(resp *http.Response) time.Duration {
	hint := resp.Header.Get("Retry-After")
	if resp.StatusCode == http.StatusTooManyRequests && c.guarded() && hint == "" {
		return time.Minute
	}
	return parseRetryAfter(hint)
}

// shouldRetry reports whether a response status warrants a retry. 429 is always
// retried (the request was not processed); 5xx and transport errors are retried
// only for idempotent GETs to avoid duplicate writes.
func shouldRetry(method string, statusCode int) bool {
	if statusCode == http.StatusTooManyRequests {
		return true
	}
	if statusCode >= 500 && statusCode <= 599 && method == http.MethodGet {
		return true
	}
	return false
}

// backoffDelay returns an exponential backoff with jitter, honoring a server
// Retry-After hint when present. Capped at 5s.
func backoffDelay(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}
	const base = 300 * time.Millisecond
	const max = 5 * time.Second
	delay := base << (attempt - 1) // attempt starts at 1 for the first retry
	if delay > max || delay <= 0 {
		delay = max
	}
	// Full jitter in [delay/2, delay].
	jitter := delay/2 + time.Duration(rand.Int63n(int64(delay/2)+1))
	return jitter
}

func parseRetryAfter(header string) time.Duration {
	if header == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	return 0
}

func decodeResponse(resp *http.Response, out any) error {
	if resp.StatusCode == http.StatusForbidden {
		return forbiddenError(resp)
	}
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	// MTN can return a gateway loading page during maintenance. It neither
	// confirms a mutation nor proves deletion, even with HTTP 200 or 404.
	// Keep reflected request data out of diagnostics.
	trimmed := bytes.TrimSpace(bodyBytes)
	if bytes.HasPrefix(trimmed, []byte("<")) {
		// The gateway also throttles with HTML. Preserve the status for
		// read pollers without retaining the potentially sensitive page.
		if resp.StatusCode == http.StatusTooManyRequests {
			return &APIError{StatusCode: resp.StatusCode, Message: "MTN Cloud gateway rate limit reached"}
		}
		if resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout {
			return &APIError{StatusCode: resp.StatusCode, Message: "received markup instead of an API response, refresh before retrying"}
		}
		return fmt.Errorf("cannot confirm MTN Cloud response (HTTP %d): received markup instead of an API response; refresh before retrying", resp.StatusCode)
	}

	// A mutation can fail even on HTTP 200 and even when the caller
	// expects no result. HTTP errors take priority over malformed flags.
	failed := resp.StatusCode < 200 || resp.StatusCode >= 300
	if !failed && bytes.HasPrefix(trimmed, []byte("{")) {
		var envelope struct {
			Success json.RawMessage `json:"success"`
		}
		if err := json.Unmarshal(bodyBytes, &envelope); err != nil {
			return fmt.Errorf("cannot confirm MTN Cloud response (HTTP %d): malformed JSON object", resp.StatusCode)
		}
		if envelope.Success != nil {
			var success Flag
			if err := json.Unmarshal(envelope.Success, &success); err != nil {
				return fmt.Errorf("cannot confirm MTN Cloud response (HTTP %d): invalid success flag", resp.StatusCode)
			}
			failed = !bool(success)
		}
	}
	if failed {
		var body map[string]any
		if len(bodyBytes) > 0 {
			if err := json.Unmarshal(bodyBytes, &body); err != nil {
				body = map[string]any{"raw": string(bodyBytes)}
			}
		}
		return &APIError{StatusCode: resp.StatusCode, Message: extractMessage(body), Body: body}
	}

	if out == nil {
		return nil
	}
	if len(bodyBytes) == 0 {
		return nil
	}
	return json.Unmarshal(bodyBytes, out)
}

func extractMessage(body map[string]any) string {
	fields, _ := body["errors"].(map[string]any)
	if message := policyRefusal(fields); message != "" {
		return message
	}
	for _, key := range []string{"message", "msg", "error", "error_description"} {
		if value, ok := body[key].(string); ok && value != "" {
			if len(fields) > 0 {
				return fmt.Sprintf("%s (%v)", value, fields)
			}
			return value
		}
	}
	if errorsValue, ok := body["errors"]; ok {
		return fmt.Sprint(errorsValue)
	}
	if _, hasSuccess := body["success"]; len(body) > 0 && !hasSuccess {
		return fmt.Sprint(body)
	}
	return "unknown error"
}

// Status checks run after the transport's retries. Only retry GET polling
// within a bounded operation. A failed write must be reconciled separately.
func statusReadDelay(ctx context.Context, err error) time.Duration {
	api, ok := err.(*APIError)
	if !ok {
		return 0
	}
	switch api.StatusCode {
	case http.StatusTooManyRequests:
		return time.Minute
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		if _, bounded := ctx.Deadline(); bounded {
			return 15 * time.Second
		}
	}
	return 0
}
