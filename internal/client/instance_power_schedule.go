package client

import (
	"context"
	"encoding/json"
	"fmt"
)

// A missing field must never be confused with an explicit null. Otherwise a
// partial response could authorize replacing someone else's schedule.
func (c *Client) InstancePowerSchedule(ctx context.Context, vm int64) (int64, error) {
	// In guarded mode use the schedule from the same response as the verified NICs.
	if c.PlacementEnforced() {
		instance, err := c.GetInstance(ctx, vm)
		if err != nil {
			return 0, err
		}
		return powerScheduleID(vm, instance.PowerSchedule)
	}
	var response struct {
		Instance struct {
			ID            int64
			PowerSchedule json.RawMessage
		}
	}
	if err := c.get(ctx, fmt.Sprintf("/instances/%d", vm), nil, &response); err != nil {
		return 0, err
	}
	if response.Instance.ID != vm || vm <= 0 {
		return 0, fmt.Errorf("cannot verify instance %d", vm)
	}
	return powerScheduleID(vm, response.Instance.PowerSchedule)
}

func powerScheduleID(vm int64, raw json.RawMessage) (int64, error) {
	if string(raw) == "null" {
		return 0, nil
	}
	var schedule struct{ Type ObjectRef }
	if err := json.Unmarshal(raw, &schedule); err != nil || schedule.Type.ID <= 0 {
		return 0, fmt.Errorf("cannot verify the current power schedule on instance %d", vm)
	}
	return schedule.Type.ID, nil
}

// Serialize local read/check/write sequences. MTN does not offer a conditional PUT.
// The result indicates that the write was accepted even if readback failed.
func (c *Client) ChangeInstancePowerSchedule(ctx context.Context, vm, previous, next int64) (bool, error) {
	if vm <= 0 || previous < 0 || next < 0 || previous == next {
		return false, fmt.Errorf("invalid power schedule transition")
	}
	select {
	case c.powerGate <- struct{}{}:
		defer func() { <-c.powerGate }()
	case <-ctx.Done():
		return false, ctx.Err()
	}
	if next != 0 {
		if _, err := c.GetPowerSchedule(ctx, next); err != nil {
			return false, err
		}
	}
	current, err := c.InstancePowerSchedule(ctx, vm)
	if next == 0 && (IsNotFound(err) || err == nil && current == 0) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if current != previous {
		return false, fmt.Errorf("instance %d is on schedule %d, expected %d. Review the live assignment and import it before managing it", vm, current, previous)
	}
	var value any
	if next != 0 {
		value = next
	}
	body := map[string]any{"instance": map[string]any{"powerScheduleType": value}}
	if err := c.put(ctx, fmt.Sprintf("/instances/%d", vm), body, nil); err != nil {
		return false, err
	}
	current, err = c.InstancePowerSchedule(ctx, vm)
	if err != nil {
		return true, err
	}
	if current != next {
		return true, fmt.Errorf("instance %d reports power schedule %d after requesting %d", vm, current, next)
	}
	return true, nil
}
