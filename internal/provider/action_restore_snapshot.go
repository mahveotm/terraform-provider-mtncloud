package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type restoreSnapshot struct{ c *client.Client }

func (*mtnCloudProvider) Actions(context.Context) []func() action.Action {
	return []func() action.Action{func() action.Action { return &restoreSnapshot{} }, func() action.Action { return &kubeChange{} }}
}
func (*restoreSnapshot) Metadata(_ context.Context, q action.MetadataRequest, o *action.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_restore_snapshot"
}
func (*restoreSnapshot) Schema(_ context.Context, _ action.SchemaRequest, o *action.SchemaResponse) {
	o.Schema = schema.Schema{Description: "Submit an in-place disk rollback on a stopped VM. Changes since the snapshot are lost. Invoke explicitly once and check MTN activity before restarting.", Attributes: map[string]schema.Attribute{
		"instance_id":   schema.Int64Attribute{Required: true, Description: "Stopped VM ID."},
		"snapshot_id":   schema.Int64Attribute{Required: true, Description: "Completed snapshot on the VM."},
		"snapshot_name": schema.StringAttribute{Required: true, Description: "Exact snapshot name."},
		"confirm":       schema.StringAttribute{Required: true, Description: "Explicit acknowledgement RESTORE instance_id/snapshot_id."},
	}}
}
func (r *restoreSnapshot) Configure(_ context.Context, q action.ConfigureRequest, o *action.ConfigureResponse) {
	if q.ProviderData == nil {
		return
	}
	d, ok := q.ProviderData.(*mtnCloudProviderData)
	if !ok {
		o.Diagnostics.AddError("Invalid provider configuration", "Configure the MTN client.")
		return
	}
	r.c = d.Client
}
func (r *restoreSnapshot) Invoke(ctx context.Context, q action.InvokeRequest, o *action.InvokeResponse) {
	var m struct {
		VM      types.Int64  `tfsdk:"instance_id"`
		ID      types.Int64  `tfsdk:"snapshot_id"`
		Name    types.String `tfsdk:"snapshot_name"`
		Confirm types.String `tfsdk:"confirm"`
	}
	o.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	vm, id := m.VM.ValueInt64(), m.ID.ValueInt64()
	if r.c == nil || vm < 1 || id < 1 || m.Name.ValueString() == "" || m.Confirm.ValueString() != fmt.Sprintf("RESTORE %d/%d", vm, id) {
		o.Diagnostics.AddError("Restore refused", "Provide a configured client, positive IDs, snapshot name and exact RESTORE instance_id/snapshot_id confirmation.")
		return
	}
	if e := r.c.RevertSnapshot(ctx, vm, id, m.Name.ValueString()); e != nil {
		opError(&o.Diagnostics, "Restore", "snapshot", e)
		return
	}
	o.Diagnostics.AddWarning("Restore submitted", "Verify completion in MTN and check application data before resuming service. Do not repeat the action while recovery is pending.")
}
