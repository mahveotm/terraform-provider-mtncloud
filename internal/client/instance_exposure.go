package client

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
)

// This is a read of the visible console configuration. The catalog rule
// lookup submits an order and must never run as part of an exposure review.
type ExposureObservation struct {
	GroupID, RuleID int64
	ExposurePermit
	Result string
}
type InstanceExposure struct {
	GroupIDs               []int64
	DefaultGroupID         int64
	FirewallEnabled        *Flag
	HasPublicIP            bool
	Rules                  []ExposureObservation
	Violations, Unresolved []string
}

type exposureMembership struct {
	FirewallEnabled *Flag
	SecurityGroups  []struct{ ID, AccountID int64 }
	Meta            struct{ Offset, Size, Total *int }
}
type exposureGroup struct {
	ID, AccountID   int64
	Active, Enabled *Flag
	ExternalID      string
	Zone            idRef
	Locations       []struct {
		ExternalID, Status string
		Zone, ZonePool     idRef
	}
	Rules []exposureRule
}

func (e *InstanceExposure) gap(code string) { e.Unresolved = append(e.Unresolved, code) }

func (e *InstanceExposure) addresses(vm *InstanceDetail) {
	if vm.incompleteInterfaces || vm.multipleServers || len(vm.Containers) > 1 || vm.NetworkID <= 0 || len(vm.server.Interfaces) == 0 {
		e.gap("interfaces_unverified")
	}
	inspect := func(value string, public bool) {
		if value == "" {
			return
		}
		addr, err := netip.ParseAddr(value)
		if err != nil || addr.Zone() != "" || !addr.Unmap().IsGlobalUnicast() {
			e.gap("address_unverified")
			return
		}
		if public || !addr.Unmap().IsPrivate() {
			e.HasPublicIP = true
		}
	}
	inspect(vm.IPAddress, false)
	inspect(vm.ExternalIP, false)
	for _, conn := range vm.ConnectionInfo {
		inspect(conn.IP, false)
	}
	// The top-level interface summary can omit address fields entirely.
	// On the server, require an explicit value or null for all four fields.
	checkNIC := func(nic instanceInterface, server bool) {
		assigned := false
		for i, raw := range []json.RawMessage{nic.IPAddress, nic.IPv6Address, nic.PublicIPAddress, nic.PublicIPv6Address} {
			if !server && len(raw) == 0 {
				continue
			}
			var address string
			if json.Unmarshal(raw, &address) != nil {
				e.gap("address_unverified")
				continue
			}
			assigned = assigned || address != ""
			inspect(address, i >= 2)
		}
		if server && !assigned {
			e.gap("address_unverified")
		}
	}
	for _, nic := range vm.Interfaces {
		checkNIC(nic, false)
	}
	for _, container := range vm.ContainerDetails {
		inspect(container.InternalIP, false)
		inspect(container.Server.InternalIP, false)
		inspect(container.Server.ExternalIP, false)
		for _, nic := range container.Server.Interfaces {
			checkNIC(nic, true)
		}
	}
}

// ReviewInstanceExposure keeps default group IDs that the managed instance
// deliberately filters from state. Validate each group against the VM's
// project and cloud, including provider-owned defaults.
func (c *Client) ReviewInstanceExposure(ctx context.Context, id, project int64, forbidPublic bool, permits []ExposurePermit) (*InstanceExposure, error) {
	if id <= 0 || project <= 0 {
		return nil, fmt.Errorf("instance_id and project_id must be positive")
	}
	var allowed []exposureRange
	for i, p := range permits {
		a, err := p.parse()
		if err != nil {
			return nil, fmt.Errorf("invalid permit %d: %w", i+1, err)
		}
		allowed = append(allowed, a)
	}
	c, err := c.reviewSession(ctx, c.expectedTenantID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/instances/%d", id)
	type detail struct {
		InstanceDetail
		AccountID int64
		Tenant    idRef
	}
	d, err := getByID[detail](c, ctx, path, "instance")
	if err != nil {
		return nil, fmt.Errorf("cannot read the selected instance (%s)", optionalReadIssue(err))
	}
	vm, err := d.checkedInstance(id, true)
	if err != nil || projectNumber(vm.Config.ResourcePoolID) != project || vm.Cloud.ID <= 0 || d.AccountID <= 0 || d.Tenant.ID != 0 && d.Tenant.ID != d.AccountID ||
		c.expectedTenantID != d.AccountID {
		return nil, fmt.Errorf("cannot verify the requested VM, tenant, cloud and project")
	}
	if c.PlacementEnforced() {
		if _, err = c.confirmInstance(ctx, vm); err != nil {
			return nil, fmt.Errorf("instance placement could not be confirmed")
		}
	}
	result := &InstanceExposure{}
	if vm.PowerState() == "" {
		// MTN can expose a NIC and default rules while still provisioning.
		result.gap("instance_unsettled")
	}
	result.addresses(&d.InstanceDetail)
	if result.HasPublicIP && forbidPublic {
		result.Violations = append(result.Violations, "public_ip")
	}
	var membership exposureMembership
	if err = c.get(ctx, path+"/security-groups", nil, &membership); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		result.gap("membership_unverified")
	}
	result.FirewallEnabled = membership.FirewallEnabled
	if membership.FirewallEnabled == nil {
		result.gap("firewall_unverified")
	} else if !*membership.FirewallEnabled {
		result.Violations = append(result.Violations, "firewall_disabled")
		result.gap("firewall_disabled")
	}
	m, count := membership.Meta, len(membership.SecurityGroups)
	if count == 0 || m.Offset != nil && *m.Offset != 0 || m.Size != nil && *m.Size != count || m.Total != nil && *m.Total != count {
		result.gap("membership_unverified")
	}
	defaultIDs, err := c.ResolveInstanceGroups(ctx, vm.Cloud.ID, strconv.FormatInt(project, 10), nil)
	if err != nil || len(defaultIDs) != 1 {
		result.gap("default_group_unverified")
	} else {
		result.DefaultGroupID = defaultIDs[0]
	}
	accounts := map[int64]int64{}
	for _, ref := range membership.SecurityGroups {
		if _, dup := accounts[ref.ID]; dup || ref.ID <= 0 {
			result.gap("invalid_membership")
			continue
		}
		accounts[ref.ID] = ref.AccountID
		result.GroupIDs = append(result.GroupIDs, ref.ID)
	}
	slices.Sort(result.GroupIDs)
	if result.DefaultGroupID > 0 && !slices.Contains(result.GroupIDs, result.DefaultGroupID) {
		result.gap("missing_default_group")
	}
	for _, gid := range result.GroupIDs {
		g, err := getByID[exposureGroup](c, ctx, fmt.Sprintf("/security-groups/%d", gid), "securityGroup")
		if err != nil || g.ID != gid {
			result.gap(fmt.Sprintf("group:%d:unreadable", gid))
			continue
		}
		// The default can be owned by a different account on MTN.
		if accounts[gid] <= 0 || g.AccountID != accounts[gid] || gid != result.DefaultGroupID && g.AccountID != d.AccountID ||
			len(g.Locations) != 1 || g.Locations[0].ZonePool.ID != project || g.Locations[0].Zone.ID != vm.Cloud.ID || g.Zone.ID != 0 && g.Zone.ID != vm.Cloud.ID {
			result.gap(fmt.Sprintf("group:%d:scope_unverified", gid))
			continue
		}
		result.reviewGroup(g, allowed)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	slices.Sort(result.Unresolved)
	result.Unresolved = slices.Compact(result.Unresolved)
	return result, nil
}

func (e *InstanceExposure) reviewGroup(g *exposureGroup, allowed []exposureRange) {
	loc := g.Locations[0]
	if loc.Status != "available" || !cloudUUID.MatchString(loc.ExternalID) || g.ExternalID != "" && g.ExternalID != loc.ExternalID ||
		g.Active == nil || !bool(*g.Active) || g.Enabled != nil && !bool(*g.Enabled) {
		e.gap(fmt.Sprintf("group:%d:status_unverified", g.ID))
	}
	// An empty native list can coexist with already-active cloud rules.
	hasActiveRule := false
	slices.SortFunc(g.Rules, func(a, b exposureRule) int { return cmp.Compare(a.ID, b.ID) })
	var prev int64
	for _, r := range g.Rules {
		if r.ID <= 0 || r.ID == prev {
			e.gap(fmt.Sprintf("group:%d:invalid_rule_id", g.ID))
			continue
		}
		prev = r.ID
		ref := fmt.Sprintf("group:%d:rule:%d:", g.ID, r.ID)
		o := ExposureObservation{GroupID: g.ID, RuleID: r.ID}
		if r.Enabled != nil && !*r.Enabled {
			o.Result = "disabled"
			if cloudUUID.MatchString(r.ExternalID) {
				e.gap(ref + "status_unverified")
			}
		} else {
			hasActiveRule = true
			if !cloudUUID.MatchString(r.ExternalID) {
				e.gap(ref + "sync_unverified")
			}
			observed, reason := r.permit()
			switch {
			case reason != "":
				o.Result = "unresolved"
				e.gap(ref + reason)
			case observed.coveredBy(allowed):
				o.ExposurePermit = observed.ExposurePermit
				o.Result = "permitted"
			default:
				o.ExposurePermit = observed.ExposurePermit
				o.Result = "unexpected"
				e.Violations = append(e.Violations, ref+"unexpected_permit")
			}
		}
		e.Rules = append(e.Rules, o)
	}
	if !hasActiveRule {
		e.gap(fmt.Sprintf("group:%d:rules_unverified", g.ID))
	}
}
