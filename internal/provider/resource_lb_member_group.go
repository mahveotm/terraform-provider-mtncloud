package provider

import (
	"context"
	"regexp"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type LBGroup struct{ resourceBase }
type LBGroupModel struct {
	NetworkID      types.Int64  `tfsdk:"network_id"`
	LoadBalancerID types.String `tfsdk:"load_balancer_id"`
	PoolID         types.String `tfsdk:"pool_id"`
	ID             types.String `tfsdk:"id"`
	Target         types.String `tfsdk:"target"`
	Port           types.Int64  `tfsdk:"port"`
	Weight         types.Int64  `tfsdk:"weight"`
	MemberIDs      types.Set    `tfsdk:"member_ids"`
}

func NewLBGroup() resource.Resource { return &LBGroup{} }

func (r *LBGroup) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer_member_group"
}

func (r *LBGroup) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	target := lbFixed("Use instance:ID or cluster:ID:ROLE, for example cluster:42:kube-worker.")
	target.Validators = []validator.String{stringvalidator.RegexMatches(regexp.MustCompile("^(instance:[1-9][0-9]*|cluster:[1-9][0-9]*:[a-z][a-z0-9-]*)$"), "Use instance:ID or cluster:ID:ROLE.")}
	resp.Schema = schema.Schema{Description: "Manage a single instance or cluster role as a pool group. Changing any input replaces the group. Review membership changes before destroy. Refresh stops if all previously tracked member IDs have changed. If creation times out without recording member IDs, inspect the pool and request in MTN. Remove only confirmed remnants before clearing stale state and applying again. Requires access to the lboperate.terraform task.", Attributes: map[string]schema.Attribute{
		"network_id":       lbNetwork(),
		"load_balancer_id": lbFixed("Parent load balancer ID."),
		"pool_id":          lbFixed("Parent pool ID."),
		"id":               computedIDAttribute("Cloud identifier."),
		"target":           target,
		"port":             lbPort(),
		"weight":           schema.Int64Attribute{Required: true, Description: "Relative weight per member, from 0 to 256. Changing the weight replaces the group.", Validators: []validator.Int64{int64validator.Between(0, 256)}, PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}},
		"member_ids":       schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Observed cloud member IDs."}}}
}

func (d LBGroupModel) ref() client.LBRef {
	return client.LBRef{Kind: "group", NetworkID: d.NetworkID.ValueInt64(), LoadBalancerID: d.LoadBalancerID.ValueString(), PoolID: d.PoolID.ValueString(), ID: d.Target.ValueString()}
}

func (d LBGroupModel) input() client.LBSpec {
	in := client.LBSpec{Port: d.Port.ValueInt64(), Weight: d.Weight.ValueInt64()}
	for _, v := range d.MemberIDs.Elements() {
		in.MemberIDs = append(in.MemberIDs, v.(types.String).ValueString())
	}
	slices.Sort(in.MemberIDs)
	return in
}

func (d *LBGroupModel) set(x *client.LBObject) {
	d.ID = types.StringValue(x.ID)
	d.Port = types.Int64Value(x.Port)
	d.Weight = types.Int64Value(x.Weight)
	ids := []attr.Value{}
	for _, v := range x.Members {
		ids = append(ids, types.StringValue(v.ID))
	}
	d.MemberIDs = types.SetValueMust(types.StringType, ids)
}

func (r *LBGroup) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var d LBGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.WriteLoadBalancer(ctx, d.ref(), "create", d.input())
	if err != nil {
		if x != nil {
			d.ID = types.StringValue(x.ID)
			d.MemberIDs = types.SetNull(types.StringType)
			resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
		}
		opError(&resp.Diagnostics, "Create", "load balancer member group", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *LBGroup) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var d LBGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.GetLoadBalancerObject(ctx, d.ref())
	if err == nil && x == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		opError(&resp.Diagnostics, "Read", "load balancer member group", err)
		return
	}
	// The selector can be reused after an out-of-band group replacement.
	prior := d.input().MemberIDs
	overlap := false
	for _, member := range x.Members {
		if slices.Contains(prior, member.ID) {
			overlap = true
			break
		}
	}
	if !overlap {
		resp.Diagnostics.AddError("Cannot verify backend group ownership", "No previously tracked member remains. Inspect the pool before removing stale state. Terraform will not adopt a replacement group automatically.")
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *LBGroup) Update(_ context.Context, _ resource.UpdateRequest, o *resource.UpdateResponse) {
	o.Diagnostics.AddError("Replacement required", "Replace this object to change its settings.")
}

func (r *LBGroup) Delete(ctx context.Context, q resource.DeleteRequest, o *resource.DeleteResponse) {
	var d LBGroupModel
	o.Diagnostics.Append(q.State.Get(ctx, &d)...)
	if o.Diagnostics.HasError() {
		return
	}
	if _, e := r.client.WriteLoadBalancer(ctx, d.ref(), "delete", d.input()); e != nil {
		opError(&o.Diagnostics, "Delete", "load balancer member group", e)
	}
}
