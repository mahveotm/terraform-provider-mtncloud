package client

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// RemovalPending means MTN still exposes the object, even if its attachments
// have already disappeared. A retry must observe this operation, not restart it.
func RemovalPending(status string) bool {
	switch strings.ToLower(status) {
	case "pendingremoval", "deleting", "removing", "pendingdelete":
		return true
	}
	return false
}

type deletionCheck struct {
	status string
	// Fetch optional diagnostics only after observing a new failure.
	failureDetail func() string
}

func (c *Client) DeleteInstanceAndWait(ctx context.Context, id int64) error {
	return c.deleteInstanceAndWait(ctx, id, nil)
}

func (c *Client) deleteInstanceAndWait(ctx context.Context, id int64, beforeDelete func() error) error {
	return deleteAndWait(ctx, "instance", id, func() error {
		return c.deleteInstance(ctx, id, beforeDelete)
	}, func() (deletionCheck, error) {
		// Removal may already have detached the network or cleared scope.
		// checkPlacementWrite re-reads and verifies the target before DELETE.
		vm, err := c.getInstance(ctx, id)
		if err != nil {
			return deletionCheck{}, err
		}
		return deletionCheck{status: vm.Status, failureDetail: func() string {
			return c.InstanceFailure(ctx, vm)
		}}, nil
	})
}

func (c *Client) DeleteNetworkAndWait(ctx context.Context, id int64) error {
	return deleteAndWait(ctx, "network", id, func() error {
		return c.DeleteNetwork(ctx, id)
	}, func() (deletionCheck, error) {
		// Removal may already have detached the network or cleared scope.
		// checkPlacementWrite re-reads and verifies the target before DELETE.
		network, err := c.getNetwork(ctx, id)
		if err != nil {
			return deletionCheck{}, err
		}
		return deletionCheck{status: network.Status}, nil
	})
}

// MTN uses this generic refusal for a state conflict. Only a provisioning
// instance and an explicit rejection make it safe to retry the write.
func provisioningDeleteRefused(kind, status string, err error) bool {
	const refusal = "Unable to remove instance while in its current state. Please wait and try again later."
	// Authentication failures wrap their API error and are not DELETE responses.
	api, ok := err.(*APIError)
	return kind == "instance" && strings.EqualFold(status, "provisioning") &&
		ok && api.StatusCode == http.StatusBadRequest &&
		strings.EqualFold(strings.TrimSpace(api.Message), refusal)
}

func readyForDeleteRetry(status string) bool {
	switch strings.ToLower(status) {
	case "running", "stopped", "suspended", "warning", "failed", "error":
		return true
	}
	return false
}

// Only a resource GET can confirm disappearance. Use the same Terraform
// deadline for the initial check, delete request and all subsequent reads.
func deleteAndWait(ctx context.Context, kind string, id int64, remove func() error, read func() (deletionCheck, error)) error {
	if id <= 0 {
		return fmt.Errorf("invalid %s ID %d", kind, id)
	}
	last := "unknown"
	started := false
	waitingForProvisioning := false
	unconfirmed := func(err error) error {
		hint := "Check MTN Cloud before retrying."
		if waitingForProvisioning && !started {
			hint = "MTN refused deletion during provisioning. Keep the Terraform state. Check provisioning activity and agent connectivity, then retry destroy once the VM reaches a stable or failed state."
		}
		return fmt.Errorf("could not confirm deletion of %s %d (last status %q). %s %w", kind, id, last, hint, err)
	}
	wasFailed := false
	for {
		if err := ctx.Err(); err != nil {
			return unconfirmed(err)
		}
		check, err := read()
		if IsNotFound(err) {
			return nil
		}
		delay := 2 * time.Second
		if err != nil {
			delay = statusReadDelay(ctx, err)
			if delay == 0 {
				return unconfirmed(err)
			}
		} else {
			if status := diagnosticText(check.status); status != "" {
				last = status
			}
			failed := failedStatus(check.status)
			switch {
			case started:
				if failed && !wasFailed {
					if check.failureDetail != nil {
						return fmt.Errorf("deletion failed: %s", check.failureDetail())
					}
					return fmt.Errorf("deletion failed: %s %d entered %s state", kind, id, last)
				}
			case RemovalPending(check.status):
				// Another request already started removal while we waited.
				started = true
			case !waitingForProvisioning || readyForDeleteRetry(check.status):
				if err := ctx.Err(); err != nil {
					return unconfirmed(err)
				}
				err := remove()
				switch {
				case err == nil || IsNotFound(err):
					started = true
					// A failed build may retain its old status during removal.
					wasFailed = failed
					continue
				case !waitingForProvisioning && provisioningDeleteRefused(kind, check.status, err):
					waitingForProvisioning = true
				default:
					return fmt.Errorf("delete %s %d: %w", kind, id, err)
				}
			}
			wasFailed = failed
		}
		select {
		case <-ctx.Done():
			return unconfirmed(ctx.Err())
		case <-time.After(delay):
		}
	}
}
