package client

import (
	"context"
	"fmt"
	"strings"
)

// CheckInstanceRecovery is a preflight for the VM identified by prior state.
// A successful plan never substitutes for checking again at the write.
func (c *Client) CheckInstanceRecovery(ctx context.Context, p RecoveryReadinessPolicy, pool string) error {
	return c.requireRecovery(ctx, p, pool, nil)
}

func (c *Client) requireRecovery(ctx context.Context, p RecoveryReadinessPolicy, pool string, held *instanceRecovery) error {
	project := projectNumber(pool)
	if project <= 0 {
		return fmt.Errorf("cannot verify the protected instance's saved project")
	}
	if !recoveryReviewID.MatchString(p.ReviewID) {
		return fmt.Errorf("set MTN_CLOUD_RECOVERY_REVIEW_ID to the independent 16–128 character review challenge")
	}
	review, err := c.reviewRecoveryReadiness(ctx, p, project, held)
	if err != nil {
		return fmt.Errorf("recovery protection blocked the operation: %w", err)
	}
	if !review.Ready {
		return fmt.Errorf("recovery protection blocked the operation: %s", strings.Join(append(review.Violations, review.Unresolved...), ", "))
	}
	return nil
}

// DeleteProtectedInstanceAndWait pins the same tenant and principal for
// inventory, recovery review, DELETE and confirmation, including retries.
func (c *Client) DeleteProtectedInstanceAndWait(ctx context.Context, p RecoveryReadinessPolicy, pool string) error {
	scoped, err := c.reviewSession(ctx, c.expectedTenantID)
	if err != nil {
		return err
	}
	// A missing VM or an already pending removal needs observation only.
	// Acquire the rollback lock on the first actual attempt and keep it until
	// confirmation so a local rollback cannot race an accepted deletion.
	var held *instanceRecovery
	defer func() {
		if held != nil {
			held.Unlock()
		}
	}()
	return scoped.deleteInstanceAndWait(ctx, p.InstanceID, func() error {
		if held == nil {
			guard := scoped.recovery.instance(p.InstanceID)
			if !guard.TryLock() {
				return fmt.Errorf("recovery protection blocked deletion: recovery_in_progress")
			}
			held = guard
		}
		return scoped.requireRecovery(ctx, p, pool, held)
	})
}
