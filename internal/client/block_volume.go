package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const GiB int64 = 1 << 30

type BlockVolume struct {
	ID, MaxStorage                                                int64
	UUID, Name, Status                                            string
	Type, StorageServer, StorageGroup                             ObjectRef
	RootVolume, IsMultiAttach, Removable, Resizeable, IsEncrypted *bool
	RefID, ControllerID, Controller                               json.RawMessage
	RefType                                                       string
}

// A detail endpoint can hide an object. Only a complete inventory can
// corroborate absence before Terraform forgets an attachment or volume.
func (c *Client) confirmDiskAbsence(ctx context.Context, err error, route, key string, id int64) error {
	if !IsNotFound(err) {
		return err
	}
	rows, e := inventoryPages(c, ctx, route, key, func(r *ObjectRef) int64 { return r.ID }, map[string]string{"direction": "asc"})
	if e != nil {
		return fmt.Errorf("cannot confirm absence from %s", key)
	}
	for _, r := range rows {
		if r.ID == id {
			return fmt.Errorf("detail unavailable for visible %s entry %d", key, id)
		}
	}
	return err
}

func (c *Client) Volume(ctx context.Context, id int64) (*BlockVolume, error) {
	if id < 1 {
		return nil, fmt.Errorf("invalid volume ID")
	}
	v, e := getByID[BlockVolume](c, ctx, fmt.Sprintf("/storage-volumes/%d", id), "storageVolume")
	if e != nil {
		return nil, c.confirmDiskAbsence(ctx, e, "/storage-volumes", "storageVolumes", id)
	}
	if v.ID != id || v.UUID == "" || v.Name == "" || v.Type.Code == "" || v.MaxStorage <= 0 || v.Status == "" {
		return nil, fmt.Errorf("incomplete volume identity or size")
	}
	return v, nil
}

func (v *BlockVolume) Independent() bool {
	return v.RootVolume != nil && !*v.RootVolume && v.IsMultiAttach != nil && !*v.IsMultiAttach && v.StorageServer.ID > 0
}

func (v *BlockVolume) ready() bool { return v.Status == "provisioned" || v.Status == "available" }

func (v *BlockVolume) detached() bool {
	return v.Independent() && v.ready() && v.RefType == "" && string(v.RefID) == "null" && string(v.ControllerID) == "null" && string(v.Controller) == "null"
}

func (v *BlockVolume) check(want BlockVolume) error {
	if !v.Independent() || v.ID != want.ID || v.UUID != want.UUID || v.Name != want.Name || v.StorageServer.ID != want.StorageServer.ID || v.StorageGroup.ID != want.StorageGroup.ID || v.Type.Code != want.Type.Code {
		return fmt.Errorf("cannot confirm independent volume identity")
	}
	return nil
}

func (c *Client) CanCreateVolume(ctx context.Context, server int64, code string) error {
	var result struct{ Data []ObjectRef }
	if e := c.get(ctx, "/options/storageServers", map[string]string{"createType": "block"}, &result); e != nil {
		return fmt.Errorf("cannot discover eligible block storage servers")
	}
	if len(result.Data) == 0 {
		return fmt.Errorf("MTN returned no eligible storage servers for independent block volumes in this tenant. Check storage placement and permissions or use instance data_volumes for VM disks")
	}
	allowed := false
	for _, x := range result.Data {
		if x.ID == server && server > 0 {
			allowed = true
		}
	}
	if !allowed {
		return fmt.Errorf("storage server %d is unavailable for independent block volumes in this tenant", server)
	}
	type volumeType struct {
		ID             int64
		Code, Category string
		Enabled        bool
	}
	rows, e := listInventory[volumeType](c, ctx, "/storage-volume-types", "storageVolumeTypes", func(x *volumeType) int64 { return x.ID })
	if e != nil {
		return e
	}
	for _, x := range rows {
		if x.Code == code && x.Enabled && x.Category == "volume" {
			return nil
		}
	}
	return fmt.Errorf("choose an enabled storage volume type code")
}

func (c *Client) CreateVolume(ctx context.Context, want BlockVolume) (*BlockVolume, error) {
	if e := c.CanCreateVolume(ctx, want.StorageServer.ID, want.Type.Code); e != nil {
		return nil, e
	}
	fields := map[string]any{"name": want.Name, "type": want.Type.Code, "maxStorage": want.MaxStorage, "storageServer": map[string]int64{"id": want.StorageServer.ID}}
	if want.StorageGroup.ID > 0 {
		fields["storageGroup"] = map[string]int64{"id": want.StorageGroup.ID}
	}
	v, e := createObj[BlockVolume](c, ctx, "/storage-volumes", "storageVolume", map[string]any{"storageVolume": fields})
	if e != nil || v.ID < 1 || v.UUID == "" || v.Name != want.Name {
		return nil, fmt.Errorf("creation unconfirmed, inspect storage volumes and import any matching volume before retrying")
	}
	want.ID, want.UUID = v.ID, v.UUID
	return c.waitVolume(ctx, want, false)
}

func (c *Client) waitVolume(ctx context.Context, want BlockVolume, deleted bool) (*BlockVolume, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	for {
		v, e := c.Volume(ctx, want.ID)
		if deleted && IsNotFound(e) {
			return nil, nil
		}
		if e != nil && !IsNotFound(e) {
			return &want, e
		}
		if e == nil {
			if e = v.check(want); e != nil {
				return &want, e
			}
			if !deleted && v.ready() && v.MaxStorage == want.MaxStorage {
				return v, nil
			}
			if strings.EqualFold(v.Status, "failed") || strings.EqualFold(v.Status, "error") {
				return &want, fmt.Errorf("storage volume %d failed", want.ID)
			}
		}
		select {
		case <-ctx.Done():
			return &want, fmt.Errorf("verify volume %d before retrying", want.ID)
		case <-time.After(5 * time.Second):
		}
	}
}

func (c *Client) GrowVolume(ctx context.Context, want BlockVolume) (*BlockVolume, error) {
	v, e := c.Volume(ctx, want.ID)
	if e != nil {
		return nil, e
	}
	if e = v.check(want); e != nil {
		return nil, e
	}
	if !v.detached() || v.Resizeable == nil || !*v.Resizeable || want.MaxStorage <= v.MaxStorage {
		return nil, fmt.Errorf("growth requires a detached resizeable volume and a larger size")
	}
	if e = c.withoutWriteRetry().put(ctx, fmt.Sprintf("/storage-volumes/%d/resize", want.ID), map[string]int64{"maxStorage": want.MaxStorage}, nil); e != nil {
		return nil, e
	}
	return c.waitVolume(ctx, want, false)
}

func (c *Client) RemoveVolume(ctx context.Context, want BlockVolume) error {
	// A volume may have been attached between two delete attempts.
	check := func() error {
		v, e := c.Volume(ctx, want.ID)
		if e != nil {
			return e
		}
		if e = v.check(want); e != nil {
			return e
		}
		if !v.detached() || v.Removable == nil || !*v.Removable || v.MaxStorage != want.MaxStorage {
			return fmt.Errorf("cannot prove detached, removable volume with unchanged size")
		}
		return nil
	}
	var out map[string]any
	err := c.doChecked(ctx, http.MethodDelete, fmt.Sprintf("/storage-volumes/%d", want.ID), nil, nil, &out, check)
	if err != nil && !IsNotFound(err) {
		return err
	}
	_, err = c.waitVolume(ctx, want, true)
	return err
}

type VolumeLink struct {
	Server, Volume int64
	UUID           string
}

func (c *Client) Attached(ctx context.Context, l VolumeLink, requireStopped bool) (bool, error) {
	type server struct {
		ID                int64
		PowerState        string
		ComputeServerType ObjectRef
		Volumes           []BlockVolume
	}
	s, e := getByID[server](c, ctx, fmt.Sprintf("/servers/%d", l.Server), "server")
	if e != nil {
		return false, c.confirmDiskAbsence(ctx, e, "/servers", "servers", l.Server)
	}
	if s.ID != l.Server || s.Volumes == nil || s.ComputeServerType.Code != "morpheusVm" {
		return false, fmt.Errorf("a verified HVM server and complete disk inventory are required")
	}
	if requireStopped && s.PowerState != "off" {
		return false, fmt.Errorf("stop the server before attaching or detaching data volumes")
	}
	found, root := false, false
	for _, v := range s.Volumes {
		if v.ID < 1 || v.UUID == "" || v.RootVolume == nil {
			return false, fmt.Errorf("incomplete server disk identity")
		}
		if *v.RootVolume {
			root = true
		}
		if v.ID == l.Volume || v.UUID == l.UUID {
			if found || v.ID != l.Volume || v.UUID != l.UUID || *v.RootVolume {
				return false, fmt.Errorf("ambiguous volume identity or root disk")
			}
			found = true
		}
	}
	if !root {
		return false, fmt.Errorf("cannot verify server root disk")
	}
	return found, nil
}

func (c *Client) ChangeVolumeLink(ctx context.Context, l VolumeLink, attach bool) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	v, e := c.Volume(ctx, l.Volume)
	if !attach && IsNotFound(e) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if !v.Independent() || v.UUID != l.UUID || !v.ready() {
		return false, fmt.Errorf("verify non-root, single-attach data volume")
	}
	present, e := c.Attached(ctx, l, true)
	if !attach && IsNotFound(e) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if present == attach {
		if attach {
			return false, fmt.Errorf("volume already attached, import the attachment first")
		}
		return false, nil
	}
	verb := "detach"
	var body any
	if attach {
		if !v.detached() {
			return false, fmt.Errorf("cannot confirm detached volume")
		}
		verb = "attach"
		body = map[string]any{"rootVolume": false}
	}
	var reply struct{ Success bool }
	if e = c.withoutWriteRetry().put(ctx, fmt.Sprintf("/servers/%d/volumes/%d/%s", l.Server, l.Volume, verb), body, &reply); e != nil || !reply.Success {
		return false, fmt.Errorf("submission unconfirmed, inspect the server before retrying")
	}
	for {
		present, e = c.Attached(ctx, l, false)
		if e != nil {
			return true, e
		}
		if present == attach {
			return true, nil
		}
		select {
		case <-ctx.Done():
			return true, fmt.Errorf("check server volume membership before retrying")
		case <-time.After(5 * time.Second):
		}
	}
}
