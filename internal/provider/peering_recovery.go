package provider

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

// recoverPeering handles pending orders before a normal refresh can interpret
// stale or missing labels as drift. False means read current membership.
func (r *networkPeeringResource) recoverPeering(ctx context.Context, m peeringModel, resp *resource.ReadResponse) bool {
	p := readPeering(ctx, resp.Private, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return true
	}
	if p == nil {
		return false
	}
	if p.Group != m.ID.ValueString() {
		resp.Diagnostics.AddError("Peering receipt mismatch", "Check the group and inventory item before reconciling state.")
		return true
	}
	done, err := r.client.CheckPeeringOrder(ctx, *p)
	if !done {
		opError(&resp.Diagnostics, "Recover", "Network Peering", err)
		return true
	}
	if err == nil {
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, peeringKey, nil)...)
		if p.Action == "delete" {
			resp.State.RemoveResource(ctx)
			return true
		}
		m.setMembers(ctx, p.Members, &resp.State, &resp.Diagnostics)
		return true
	}
	// Failed creates cannot establish ownership of a same-name group.
	if p.Action == "create" {
		_, nets, readErr := r.client.GetPeering(ctx, p.Group)
		if readErr != nil {
			opError(&resp.Diagnostics, "Read", "Network Peering", readErr)
			return true
		}
		if len(nets) > 0 {
			resp.Diagnostics.AddError("Unverified peering group", err.Error()+". Check ownership and import explicitly before managing this group.")
			return true
		}
		resp.Diagnostics.AddWarning("Peering creation failed", err.Error()+". No group is visible. Review the plan before retrying.")
		resp.State.RemoveResource(ctx)
		return true
	}
	resp.Diagnostics.AddWarning("Peering workflow failed", err.Error()+". Review the refreshed membership before retrying.")
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, peeringKey, nil)...)
	return resp.Diagnostics.HasError()
}

// The framework exposes private state through these methods. It is persisted
// with the resource when Terraform saves an interrupted apply response.
type peeringPrivate interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
	SetKey(context.Context, string, []byte) diag.Diagnostics
}

const peeringKey = "pending_peering"

func savePeering(ctx context.Context, private peeringPrivate, p *client.PendingPeering, d *diag.Diagnostics) {
	data, err := json.Marshal(p)
	if err != nil {
		opError(d, "Save", "Peering Receipt", err)
		return
	}
	d.Append(private.SetKey(context.WithoutCancel(ctx), peeringKey, data)...)
}

func readPeering(ctx context.Context, private peeringPrivate, d *diag.Diagnostics) *client.PendingPeering {
	raw, diags := private.GetKey(ctx, peeringKey)
	d.Append(diags...)
	if len(raw) == 0 {
		return nil
	}
	var p client.PendingPeering
	if json.Unmarshal(raw, &p) != nil || p.Group == "" || p.ItemID < 0 || !slices.Contains([]string{"create", "add", "remove", "delete"}, p.Action) {
		d.AddError("Invalid peering receipt", "Verify the group and order in Catalog > Inventory before reconciling state.")
		return nil
	}
	return &p
}

// Also guard writes made with refresh disabled.
func blockPendingPeering(ctx context.Context, private peeringPrivate, d *diag.Diagnostics) bool {
	p := readPeering(ctx, private, d)
	if p != nil {
		d.AddError("Peering order unresolved", "Refresh the resource and check Catalog > Inventory before submitting another order.")
	}
	return d.HasError()
}
