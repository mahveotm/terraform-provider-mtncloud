package client

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type InstanceVolume struct {
	Name   string
	SizeGB int64
}

// Poll only the read endpoint after an accepted mutation. A rate limit
// during confirmation must not cause a second power or address request.
func (c *Client) pollInstance(ctx context.Context, id int64) (*Instance, error) {
	for {
		// MTN can omit NICs while provisioning. Only the status is useful
		// then. Verify placement before returning any settled VM.
		vm, err := c.getInstance(ctx, id)
		if err == nil && c.PlacementEnforced() && !strings.EqualFold(vm.Status, "provisioning") {
			return c.confirmInstance(ctx, vm)
		}
		if api, ok := err.(*APIError); !ok || api.StatusCode != http.StatusTooManyRequests {
			return vm, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("MTN rate limited status checks for instance %d: %w", id, ctx.Err())
		case <-time.After(time.Minute):
		}
	}
}

func (vm *Instance) PowerState() string {
	switch state := strings.ToLower(vm.Status); state {
	case "warning":
		return "running"
	case "running", "stopped", "suspended":
		return state
	}
	return ""
}

func (c *Client) SetInstancePower(ctx context.Context, vm *Instance, target string) (*Instance, error) {
	// A previous apply may have timed out while MTN was still suspending.
	if target == "suspended" && strings.EqualFold(vm.Status, "suspending") {
		return c.WaitForInstanceStatus(ctx, vm.ID, target, 5*time.Second)
	}
	if vm.PowerState() == "" {
		return nil, fmt.Errorf("instance %d has no stable power state (%s)", vm.ID, vm.Status)
	}
	if vm.PowerState() == target {
		return vm, nil
	}
	action := map[string]string{"running": "start", "stopped": "stop", "suspended": "suspend"}[target]
	if action == "" {
		return nil, fmt.Errorf("invalid power state %q", target)
	}
	query := map[string]string{"server": "true"}
	if action == "suspend" {
		query = nil
	}
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/instances/%d/%s", vm.ID, action), query, nil, nil); err != nil {
		return nil, err
	}
	return c.WaitForInstanceStatus(ctx, vm.ID, target, 5*time.Second)
}

func (c *Client) RestartInstance(ctx context.Context, vm *Instance, accepted func() error) error {
	id := vm.ID
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/instances/%d/restart", id), map[string]string{"server": "true"}, nil, nil); err != nil {
		return err
	}
	if err := accepted(); err != nil {
		return err
	}
	changed := false
	for {
		now, err := c.pollInstance(ctx, id)
		if err != nil {
			return err
		}
		if failedStatus(now.Status) {
			return fmt.Errorf("instance failed after restart request")
		}
		if strings.EqualFold(now.Status, "restarting") || strings.EqualFold(now.Status, "rebooting") {
			changed = true
		}
		if now.PowerState() == "running" && (changed || (vm.StatusDate != "" && now.StatusDate != "" && vm.StatusDate != now.StatusDate)) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("restart accepted but no status transition confirmed. Inspect before retrying: %w", ctx.Err())
		case <-time.After(3 * time.Second):
		}
	}
}
