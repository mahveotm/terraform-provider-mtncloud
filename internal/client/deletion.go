package client

import (
	"context"
	"errors"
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
	return deleteAndWait(ctx, "instance", id, func() error {
		return c.DeleteInstance(ctx, id)
	}, func() (deletionCheck, error) {
		vm, err := c.GetInstance(ctx, id)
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
		network, err := c.GetNetwork(ctx, id)
		if err != nil {
			return deletionCheck{}, err
		}
		return deletionCheck{status: network.Status}, nil
	})
}

// Only a resource GET can confirm disappearance. Use the same Terraform
// deadline for the initial check, delete request and all subsequent reads.
func deleteAndWait(ctx context.Context, kind string, id int64, remove func() error, read func() (deletionCheck, error)) error {
	if id <= 0 {
		return fmt.Errorf("invalid %s ID %d", kind, id)
	}
	last := "unknown"
	unconfirmed := func(err error) error {
		return fmt.Errorf("could not confirm deletion of %s %d (last status %q). Check MTN Cloud before retrying: %w", kind, id, last, err)
	}
	started := false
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
			var api *APIError
			if !errors.As(err, &api) || api.StatusCode != http.StatusTooManyRequests {
				return unconfirmed(err)
			}
			// The HTTP client already exhausted its short retries. Only
			// repeat the read, even when the write has been accepted.
			delay = time.Minute
		} else {
			if status := diagnosticText(check.status); status != "" {
				last = status
			}
			failed := failedStatus(check.status)
			if !started {
				started = true
				// A failed build can still report its old status while
				// removal starts. Do not attribute that failure to DELETE.
				wasFailed = failed
				if !RemovalPending(check.status) {
					if err := remove(); err != nil && !IsNotFound(err) {
						return fmt.Errorf("delete %s %d: %w", kind, id, err)
					}
					continue
				}
			}
			if failed && !wasFailed {
				if check.failureDetail != nil {
					return fmt.Errorf("deletion failed: %s", check.failureDetail())
				}
				return fmt.Errorf("deletion failed: %s %d entered %s state", kind, id, last)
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
