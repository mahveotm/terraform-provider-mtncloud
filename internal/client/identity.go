package client

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"
)

func (cfg *Config) validateIdentity(baseURL string) error {
	if cfg.PlacementPolicy != nil {
		if err := cfg.PlacementPolicy.validate(baseURL); err != nil {
			return err
		}
		tenant := cfg.PlacementPolicy.TenantID
		if tenant <= 0 || cfg.ExpectedTenantID != 0 && cfg.ExpectedTenantID != tenant {
			return fmt.Errorf("placement policy tenant must match expected_tenant_id")
		}
		cfg.ExpectedTenantID = tenant
	}
	if cfg.ExpectedTenantID == 0 && cfg.AllowedPrincipalIDs == nil {
		return nil
	}
	if cfg.ExpectedTenantID < 0 {
		return fmt.Errorf("expected_tenant_id must be positive")
	}
	if cfg.AllowedPrincipalIDs != nil && len(cfg.AllowedPrincipalIDs) == 0 {
		return fmt.Errorf("allowed_principal_ids must contain at least one user ID")
	}
	seen := make(map[int64]bool)
	for _, id := range cfg.AllowedPrincipalIDs {
		if id <= 0 || seen[id] {
			return fmt.Errorf("allowed_principal_ids must be distinct positive user IDs")
		}
		seen[id] = true
	}
	if _, err := placementOrigin(baseURL); err != nil || cfg.Insecure {
		return fmt.Errorf("identity checks require an HTTPS console origin with TLS certificate verification")
	}
	return nil
}

func (c *Client) guarded() bool {
	return c.expectedTenantID != 0 || c.allowedPrincipalIDs != nil || c.session.reviewPrincipal != nil
}

// VerifyIdentity checks the initial credential during provider configuration.
// Unrestricted configurations keep their existing lazy authentication.
func (c *Client) VerifyIdentity(ctx context.Context) error {
	if !c.guarded() {
		return nil
	}
	_, err := c.accessToken(ctx, "")
	return err
}

// checkIdentity runs under the session gate. Calling get here would recurse
// into accessToken. The MTN /api/whoami response nests tenant ID under
// user.account and may contain OS credentials. Keep only the two IDs and
// never expose a response body or treat a whoami 404 as resource absence.
func (c *Client) checkIdentity(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiURL+"/whoami", nil)
	if err != nil {
		return fmt.Errorf("cannot construct MTN Cloud identity request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "terraform-provider-mtncloud")
	req.Header.Set("Authorization", "Bearer "+c.session.token)
	// Retry only the identity GET. The session remains locked and
	// unverified throughout the delay, including when a token was renewed.
	var resp *http.Response
	for attempt := 0; ; attempt++ {
		resp, err = c.httpClient.Do(req)
		if err == nil && !shouldRetry(http.MethodGet, resp.StatusCode) {
			break
		}
		if ctx.Err() != nil {
			if resp != nil {
				_ = resp.Body.Close()
			}
			return ctx.Err()
		}
		if attempt >= c.maxRetries {
			if err != nil {
				return fmt.Errorf("cannot verify MTN Cloud identity via GET /api/whoami")
			}
			break
		}
		var hint time.Duration
		if resp != nil {
			hint = c.retryDelayHint(resp)
			_ = resp.Body.Close()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoffDelay(attempt+1, hint)):
		}
		if c.placementPolicy != nil {
			if err := c.placementPolicy.validate(c.baseURL); err != nil {
				return err
			}
		}
	}
	defer resp.Body.Close()
	var result struct {
		User struct {
			ID      int64
			Account struct{ ID int64 }
		}
	}
	if resp.StatusCode != http.StatusOK || decodeResponse(resp, &result) != nil ||
		result.User.ID <= 0 || result.User.Account.ID <= 0 {
		return fmt.Errorf("cannot verify tenant and principal from GET /api/whoami (HTTP %d)", resp.StatusCode)
	}
	tenantID := result.User.Account.ID
	if c.expectedTenantID != 0 && tenantID != c.expectedTenantID {
		return fmt.Errorf("MTN Cloud tenant does not match expected_tenant_id")
	}
	if c.allowedPrincipalIDs != nil && !slices.Contains(c.allowedPrincipalIDs, result.User.ID) {
		return fmt.Errorf("MTN Cloud user is outside allowed_principal_ids")
	}
	// Even a principal-only restriction cannot switch tenants mid-session.
	if c.session.tenantID != 0 && tenantID != c.session.tenantID {
		return fmt.Errorf("MTN Cloud tenant changed during authentication renewal")
	}
	if principal := c.session.reviewPrincipal; principal != nil {
		if *principal != 0 && *principal != result.User.ID {
			return fmt.Errorf("MTN Cloud principal changed during review")
		}
		*principal = result.User.ID
	}
	c.session.tenantID = tenantID
	return nil
}

// Limit a review to one tenant without changing the provider's shared
// authentication policy. A renewed token must pass the same check on every page.
func (c *Client) reviewTenant(ctx context.Context, tenantID int64) (*Client, error) {
	if tenantID <= 0 || c.expectedTenantID != 0 && tenantID != c.expectedTenantID {
		return nil, fmt.Errorf("review tenant conflicts with the provider tenant")
	}
	return c.reviewSession(ctx, tenantID)
}

// Exposure can use the caller's own tenant when no tenant was specified.
func (c *Client) reviewSession(ctx context.Context, tenantID int64) (*Client, error) {
	transport, ok := c.httpClient.Transport.(*http.Transport)
	if _, err := placementOrigin(c.baseURL); err != nil || !ok || transport.TLSClientConfig != nil && transport.TLSClientConfig.InsecureSkipVerify {
		return nil, fmt.Errorf("tenant reviews require a verified HTTPS console")
	}
	token, err := c.accessToken(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("cannot authenticate tenant review")
	}
	scoped := *c
	scoped.expectedTenantID = tenantID
	scoped.session = &authSession{gate: make(chan struct{}, 1), token: token, reviewPrincipal: new(int64)}
	if err := scoped.VerifyIdentity(ctx); err != nil {
		return nil, err
	}
	scoped.expectedTenantID = scoped.session.tenantID
	return &scoped, nil
}
