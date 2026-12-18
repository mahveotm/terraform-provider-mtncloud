package client

import (
	"context"
	"fmt"
	"slices"
	"time"
)

type PlacementReview struct {
	TenantID     int64
	Digest       string
	ExpiresAt    time.Time
	Complete     bool
	Observations []PlacementObservation
	Exceptions   []string
}

// Only approved storage origins and manifest references are safe to report.
// Raw storage configuration can contain credentials.
type PlacementObservation struct {
	Kind, Status, Reason            string
	ID, ProjectID, GroupID, CloudID int64
	NetworkIDs                      []int64
	StorageOrigin                   string
	EvidenceRef, ApprovalID, Owner  string
}

func (r *PlacementReview) record(o PlacementObservation, pl *Placement) {
	if pl != nil {
		o.EvidenceRef, o.ApprovalID, o.Owner = pl.EvidenceRef, pl.ApprovalID, pl.Owner
	}
	if o.Reason == "" {
		o.Status = "covered"
	} else {
		if o.Status == "unverified" {
			r.Complete = false
		}
		r.Exceptions = append(r.Exceptions, fmt.Sprintf("%s:%d:%s", o.Kind, o.ID, o.Reason))
	}
	r.Observations = append(r.Observations, o)
}

// List rows can omit project or interface data. Require complete inventories,
// then read each object by ID without prematurely rejecting policy violations.
func (c *Client) placementIDs(ctx context.Context, path, key string) ([]int64, error) {
	rows, err := inventoryPages(c, ctx, path, key, func(ref *idRef) int64 { return ref.ID }, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot verify complete %s inventory (%s)", key, optionalReadIssue(err))
	}
	ids := refIDs(rows)
	slices.Sort(ids)
	return ids, nil
}

func (c *Client) ReviewPlacements(ctx context.Context, projectIDs []int64) (*PlacementReview, error) {
	p := c.placementPolicy
	if p == nil {
		return nil, fmt.Errorf("configure placement_policy_file and placement_policy_sha256 on the provider")
	}
	if len(projectIDs) == 0 {
		return nil, fmt.Errorf("select at least one project")
	}
	r := &PlacementReview{TenantID: p.TenantID, Digest: p.Digest, ExpiresAt: p.ExpiresAt, Complete: true, Exceptions: []string{}}
	selected := make(map[int64]bool)
	verified := make(map[int64]bool)
	for _, id := range slices.Sorted(slices.Values(projectIDs)) {
		if id <= 0 || selected[id] {
			return nil, fmt.Errorf("project_ids must contain distinct positive IDs")
		}
		selected[id] = true
		o := PlacementObservation{Kind: "project", ID: id, ProjectID: id}
		pl := p.project(id)
		switch {
		case pl == nil:
			o.Status, o.Reason = "unverified", "project_not_in_policy"
		case c.verifyProject(ctx, pl) != nil:
			o.Status, o.Reason = "unverified", "project_not_verified"
		default:
			verified[id] = true
			o.GroupID, o.CloudID = pl.GroupID, pl.CloudID
		}
		r.record(o, pl)
	}

	ids, err := c.placementIDs(ctx, "/networks", "networks")
	if err != nil {
		return nil, err
	}
	networks := make(map[int64]PlacementObservation)
	for _, id := range ids {
		n, err := c.getNetwork(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("cannot verify network %d (%s)", id, optionalReadIssue(err))
		}
		o := PlacementObservation{Kind: "network", ID: id, ProjectID: n.ZonePool.ID, GroupID: n.Group.ID, CloudID: n.Zone.ID}
		pl, err := p.network(n)
		switch {
		case o.ProjectID <= 0 || o.GroupID <= 0 || o.CloudID <= 0:
			o.Status, o.Reason = "unverified", "missing_scope"
		case n.Site.ID != 0 && n.Site.ID != n.Group.ID:
			o.Status, o.Reason = "unverified", "conflicting_scope"
		case selected[o.ProjectID] && !verified[o.ProjectID]:
			o.Status, o.Reason = "unverified", "project_not_verified"
		case err != nil:
			o.Status, o.Reason = "unapproved", "network_outside_policy"
		}
		networks[id] = o
		// A pinned network remains in the original project's review even if it moved.
		if o.ProjectID <= 0 || selected[o.ProjectID] || selected[p.networkProject[id]] {
			r.record(o, pl)
		}
	}

	ids, err = c.placementIDs(ctx, "/instances", "instances")
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		vm, err := c.getInstance(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("cannot verify instance %d (%s)", id, optionalReadIssue(err))
		}
		project := projectNumber(vm.Config.ResourcePoolID)
		if project > 0 && !selected[project] {
			continue
		}
		o := PlacementObservation{Kind: "instance", ID: id, ProjectID: project, GroupID: vm.Group.ID, CloudID: vm.Cloud.ID}
		if vm.NetworkID > 0 {
			o.NetworkIDs = append(o.NetworkIDs, vm.NetworkID)
		}
		o.NetworkIDs = append(o.NetworkIDs, vm.AdditionalNetworkIDs...)
		slices.Sort(o.NetworkIDs)
		pl, err := p.instance(vm)
		switch {
		case project <= 0 || o.GroupID <= 0 || o.CloudID <= 0:
			o.Status, o.Reason = "unverified", "missing_scope"
		case vm.Site.ID != 0 && vm.Site.ID != vm.Group.ID:
			o.Status, o.Reason = "unverified", "conflicting_scope"
		case !verified[project]:
			o.Status, o.Reason = "unverified", "project_not_verified"
		case vm.incompleteInterfaces || vm.NetworkID <= 0 || vm.multipleServers:
			o.Status, o.Reason = "unverified", "incomplete_interfaces"
		case err != nil:
			o.Status, o.Reason = "unapproved", "instance_outside_policy"
		}
		for _, networkID := range o.NetworkIDs {
			n, ok := networks[networkID]
			if !ok || n.Status == "unverified" {
				o.Status, o.Reason = "unverified", "network_not_verified"
				break
			}
			if o.Reason == "" && (n.Reason != "" || n.ProjectID != project || n.CloudID != o.CloudID || n.GroupID != o.GroupID) {
				o.Status, o.Reason = "unapproved", "network_outside_placement"
			}
		}
		r.record(o, pl)
	}

	// Storage registrations need an explicit origin-to-project mapping.
	// If the origin is unknown, this registration cannot be scoped away.
	ids, err = c.placementIDs(ctx, "/storage-buckets", "storageBuckets")
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		bucket, err := c.getStorageBucket(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("cannot verify storage bucket %d (%s)", id, optionalReadIssue(err))
		}
		if bucket.ID != id {
			return nil, fmt.Errorf("unexpected storage bucket ID when reading %d", id)
		}
		o := PlacementObservation{Kind: "storage_bucket", ID: id}
		endpoint, _ := bucket.Config["endpoint"].(string)
		pl, err := p.storage(endpoint)
		switch {
		case bucket.StorageServer != nil:
			pl = nil
			o.Status, o.Reason = "unverified", "storage_server_override"
		case err != nil:
			o.Status, o.Reason = "unverified", "unmapped_storage_origin"
		case !selected[pl.ProjectID]:
			continue
		default:
			o.ProjectID = pl.ProjectID
			o.StorageOrigin, _ = placementOrigin(endpoint)
			if !verified[pl.ProjectID] {
				o.Status, o.Reason = "unverified", "project_not_verified"
			}
		}
		r.record(o, pl)
	}
	if err := p.validate(c.baseURL); err != nil {
		return nil, err
	}
	return r, nil
}
