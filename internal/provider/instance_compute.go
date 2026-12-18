package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// Existing and imported VMs may predate explicit network selection.
func (r *instanceResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || !req.State.Raw.IsNull() {
		return
	}
	var config instanceResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if !resp.Diagnostics.HasError() && config.NetworkID.IsNull() {
		resp.Diagnostics.AddError("Missing network_id", "Select an active network in the target project for this new instance.")
	}
}
