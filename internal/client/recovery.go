package client

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type BackupJob struct {
	ID, RetentionCount int64
	Name, Code         string
	Schedule           ObjectRef
	Backups            []ObjectRef
}

func (c *Client) BackupJob(ctx context.Context, id int64) (*BackupJob, error) {
	j, e := getByID[BackupJob](c, ctx, fmt.Sprintf("/backups/jobs/%d", id), "job")
	if e != nil {
		return nil, e
	}
	if j.ID != id || j.Name == "" || j.Code == "" || j.RetentionCount < 1 {
		return nil, fmt.Errorf("incomplete backup job %d", id)
	}
	return j, nil
}

func (c *Client) SaveBackupJob(ctx context.Context, j BackupJob) (*BackupJob, error) {
	fields := map[string]any{"name": j.Name, "code": j.Code, "retentionCount": j.RetentionCount, "scheduleId": nil}
	if j.Schedule.ID > 0 {
		fields["scheduleId"] = j.Schedule.ID
	}
	body := map[string]any{"job": fields}
	if j.ID == 0 {
		created, e := createObj[BackupJob](c, ctx, "/backups/jobs", "job", body)
		if e != nil || created.ID <= 0 || created.Code != j.Code {
			return nil, fmt.Errorf("job creation not confirmed, inspect jobs by code before retrying")
		}
		j.ID = created.ID
	} else {
		check := func() error {
			old, e := c.BackupJob(ctx, j.ID)
			if e != nil || old.Code != j.Code {
				return fmt.Errorf("cannot confirm job identity")
			}
			return nil
		}
		if e := c.doWithChecks(ctx, http.MethodPut, fmt.Sprintf("/backups/jobs/%d", j.ID), nil, body, nil, nil, check); e != nil {
			return nil, e
		}
	}
	got, e := c.BackupJob(ctx, j.ID)
	if e != nil || got.Name != j.Name || got.Code != j.Code || got.RetentionCount != j.RetentionCount || got.Schedule.ID != j.Schedule.ID {
		return &j, fmt.Errorf("verify settings for backup job %d before retrying", j.ID)
	}
	return got, nil
}

func (c *Client) RemoveBackupJob(ctx context.Context, id int64, code string) error {
	// A source can be assigned while the first delete is rate limited.
	check := func() error {
		j, e := c.BackupJob(ctx, id)
		if e != nil {
			return e
		}
		if j.Code != code || j.Backups == nil || len(j.Backups) > 0 {
			return fmt.Errorf("verify ownership and remove backup assignments first")
		}
		return nil
	}
	var out map[string]any
	err := c.doChecked(ctx, http.MethodDelete, fmt.Sprintf("/backups/jobs/%d", id), nil, nil, &out, check)
	if err != nil && !IsNotFound(err) {
		return err
	}
	if _, e := c.BackupJob(ctx, id); !IsNotFound(e) {
		return fmt.Errorf("job deletion not confirmed")
	}
	return nil
}

type InstanceSnapshot struct {
	ID                        int64
	Name, Description, Status string
}

func (c *Client) Snapshots(ctx context.Context, vm int64) ([]InstanceSnapshot, error) {
	rows, e := listInventory[InstanceSnapshot](c, ctx, fmt.Sprintf("/instances/%d/snapshots", vm), "snapshots", func(x *InstanceSnapshot) int64 { return x.ID })
	if e != nil {
		return nil, e
	}
	for _, x := range rows {
		if x.Name == "" || x.Status == "" {
			return nil, fmt.Errorf("invalid snapshot inventory")
		}
	}
	return rows, nil
}

// Each VM serializes snapshot and rollback operations independently.
// The lock and submission marker are shared by all copies of a client.
type recoveryGuard struct{ instances sync.Map }

type instanceRecovery struct {
	sync.Mutex
	pending bool
}

func (g *recoveryGuard) instance(vm int64) *instanceRecovery {
	entry, _ := g.instances.LoadOrStore(vm, &instanceRecovery{})
	return entry.(*instanceRecovery)
}

// MTN can acknowledge a rollback before it appears in inventory. Keep the
// VM protected for this client even when the submission result is ambiguous.
func (g *instanceRecovery) idle(ctx context.Context, c *Client, vm int64) error {
	if g.pending {
		return fmt.Errorf("recovery already requested, verify completion in MTN")
	}
	type restore struct {
		ID       int64
		Instance ObjectRef
		Status   string
	}
	rows, e := inventoryPages(c, ctx, "/backups/restores", "restores", func(r *restore) int64 { return r.ID }, map[string]string{"direction": "asc"})
	if e != nil {
		return fmt.Errorf("cannot verify restore inventory")
	}
	for _, r := range rows {
		if r.Instance.ID != vm && r.Instance.ID != 0 {
			continue
		}
		switch strings.ToUpper(r.Status) {
		case "SUCCESS", "SUCCEEDED", "COMPLETE", "COMPLETED", "FAILED", "CANCELLED", "CANCELED":
		default:
			return fmt.Errorf("check outstanding restores before changing snapshots")
		}
	}
	return nil
}

func (c *Client) Snapshot(ctx context.Context, vm, id int64) (*InstanceSnapshot, error) {
	rows, e := c.Snapshots(ctx, vm)
	if e != nil {
		return nil, e
	}
	for _, x := range rows {
		if x.ID == id {
			return &x, nil
		}
	}
	return nil, nil
}

func (c *Client) CreateSnapshot(ctx context.Context, vm int64, name, marker string) (*InstanceSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	guard := c.recovery.instance(vm)
	guard.Lock()
	defer guard.Unlock()
	if err := guard.idle(ctx, c, vm); err != nil {
		return nil, err
	}
	inst, e := c.GetInstance(ctx, vm)
	if e != nil || inst.ID != vm || len(inst.Containers) != 1 || inst.multipleServers || (inst.Status != "running" && inst.Status != "stopped") {
		return nil, fmt.Errorf("a stable single-workload instance is required")
	}
	before, e := c.Snapshots(ctx, vm)
	if e != nil {
		return nil, e
	}
	known := map[int64]bool{}
	for _, x := range before {
		if strings.EqualFold(x.Name, name) {
			return nil, fmt.Errorf("snapshot name already exists")
		}
		known[x.ID] = true
	}
	var r struct{ Success bool }
	if e = c.withoutWriteRetry().put(ctx, fmt.Sprintf("/instances/%d/snapshot", vm), map[string]any{"snapshot": map[string]any{"name": name, "description": marker}}, &r); e != nil || !r.Success {
		if refusal, ok := e.(*APIError); ok && refusal.StatusCode == 400 && refusal.Body["msg"] == "Instance type does not support snapshots" {
			return nil, fmt.Errorf("MTN does not support snapshots for the instance type of VM %d. Verify a supported backup method before relying on recovery", vm)
		}
		return nil, fmt.Errorf("snapshot request unconfirmed, check instance %d for %s before retrying", vm, marker)
	}
	var saved *InstanceSnapshot
	for {
		rows, e := c.Snapshots(ctx, vm)
		if e != nil {
			return saved, fmt.Errorf("inspect snapshot %s before retrying", marker)
		}
		var found *InstanceSnapshot
		for _, x := range rows {
			if x.Description != marker || known[x.ID] || x.Name != name {
				continue
			}
			if found != nil || saved != nil && saved.ID != x.ID {
				return saved, fmt.Errorf("ambiguous snapshot response")
			}
			found = &x
		}
		if found != nil {
			saved = found
			switch strings.ToLower(saved.Status) {
			case "complete", "available":
				return saved, nil
			case "error", "failed":
				return saved, fmt.Errorf("snapshot failed")
			}
		}
		select {
		case <-ctx.Done():
			return saved, fmt.Errorf("snapshot timeout, inspect %s before retrying", marker)
		case <-time.After(8 * time.Second):
		}
	}
}

func (c *Client) DeleteSnapshot(ctx context.Context, vm int64, want InstanceSnapshot) error {
	guard := c.recovery.instance(vm)
	guard.Lock()
	defer guard.Unlock()
	if err := guard.idle(ctx, c, vm); err != nil {
		return err
	}

	x, e := c.Snapshot(ctx, vm, want.ID)
	if e != nil || x == nil {
		return e
	}
	inst, e := c.GetInstance(ctx, vm)
	if e != nil || (inst.Status != "running" && inst.Status != "stopped") {
		return fmt.Errorf("cannot confirm stable instance before snapshot removal")
	}
	switch strings.ToLower(x.Status) {
	case "complete", "available", "failed", "error":
	default:
		return fmt.Errorf("snapshot not settled")
	}
	if x.Name != want.Name || x.Description != want.Description {
		return fmt.Errorf("snapshot identity changed")
	}
	if e = c.withoutWriteRetry().delete(ctx, fmt.Sprintf("/snapshots/%d", x.ID), nil); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	for {
		x, e = c.Snapshot(ctx, vm, want.ID)
		if e != nil || x == nil {
			return e
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(6 * time.Second):
		}
	}
}

func (c *Client) RevertSnapshot(ctx context.Context, vm, id int64, name string) error {
	if c.PlacementEnforced() {
		return fmt.Errorf("placement policy blocks snapshot restore because the destination cannot be verified")
	}
	guard := c.recovery.instance(vm)
	guard.Lock()
	defer guard.Unlock()
	if err := guard.idle(ctx, c, vm); err != nil {
		return err
	}

	inst, e := c.GetInstance(ctx, vm)
	if e != nil || inst.ID != vm || inst.Status != "stopped" || inst.multipleServers || len(inst.Containers) != 1 {
		return fmt.Errorf("stop the single-workload instance before recovery")
	}
	x, e := c.Snapshot(ctx, vm, id)
	if e != nil || x == nil || x.Name != name || (!strings.EqualFold(x.Status, "complete") && !strings.EqualFold(x.Status, "available")) {
		return fmt.Errorf("completed snapshot identity not confirmed on this instance")
	}
	var r struct{ Success bool }
	guard.pending = true
	if e = c.withoutWriteRetry().put(ctx, fmt.Sprintf("/instances/%d/revert-snapshot/%d", vm, id), nil, &r); e != nil || !r.Success {
		return fmt.Errorf("restore submission unconfirmed, inspect MTN activity before retrying")
	}
	return nil
}
