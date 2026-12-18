package provider

import (
	"context"
	"net/netip"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type loadBalancerMemberResource struct{ resourceBase }
type loadBalancerMemberResourceModel struct {
	NetworkID       types.Int64  `tfsdk:"network_id"`
	LoadBalancerID  types.String `tfsdk:"load_balancer_id"`
	PoolID          types.String `tfsdk:"pool_id"`
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Address         types.String `tfsdk:"address"`
	Port            types.Int64  `tfsdk:"port"`
	Weight          types.Int64  `tfsdk:"weight"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	OperatingStatus types.String `tfsdk:"operating_status"`
	Status          types.String `tfsdk:"provisioning_status"`
}

func NewLoadBalancerMemberResource() resource.Resource { return &loadBalancerMemberResource{} }

func (r *loadBalancerMemberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer_member"
}

func (r *loadBalancerMemberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Routes connections to a backend on the load balancer subnet. Requires access to the lboperate.terraform task.", Attributes: map[string]schema.Attribute{
		"network_id":          lbNetwork(),
		"load_balancer_id":    lbFixed("Parent load balancer ID."),
		"pool_id":             lbFixed("Parent pool ID."),
		"id":                  computedIDAttribute("Cloud identifier."),
		"name":                schema.StringAttribute{Required: true, Description: "Display name.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"address":             lbFixed("Backend unicast IPv4 address."),
		"port":                lbPort(),
		"weight":              schema.Int64Attribute{Required: true, Description: "Relative backend weight (0–256).", Validators: []validator.Int64{int64validator.Between(0, 256)}},
		"enabled":             schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Allow traffic. Defaults to true."},
		"operating_status":    schema.StringAttribute{Computed: true, Description: "Observed operational status."},
		"provisioning_status": schema.StringAttribute{Computed: true, Description: "Provisioning state."},
	}}
}

func (d loadBalancerMemberResourceModel) ref() client.LBRef {
	return client.LBRef{Kind: "member", NetworkID: d.NetworkID.ValueInt64(), LoadBalancerID: d.LoadBalancerID.ValueString(), PoolID: d.PoolID.ValueString(), ID: d.ID.ValueString()}
}

func (d loadBalancerMemberResourceModel) input() client.LBSpec {
	return client.LBSpec{Name: d.Name.ValueString(), Address: d.Address.ValueString(), Port: d.Port.ValueInt64(), Weight: d.Weight.ValueInt64(), Enabled: d.Enabled.ValueBool()}
}

func (d *loadBalancerMemberResourceModel) set(x *client.LBObject) {
	d.ID = types.StringValue(x.ID)
	d.Name = types.StringValue(x.Name)
	d.Address = types.StringValue(x.Address)
	d.Port = types.Int64Value(x.Port)
	d.Weight = types.Int64Value(x.Weight)
	d.Enabled = types.BoolValue(x.Enabled)
	d.OperatingStatus = types.StringValue(x.OperatingStatus)
	d.Status = types.StringValue(x.Status)
}

func (r *loadBalancerMemberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var d loadBalancerMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.WriteLoadBalancer(ctx, d.ref(), "create", d.input())
	if err != nil {
		if x != nil {
			d.ID = types.StringValue(x.ID)
			d.Status = types.StringNull()
			d.OperatingStatus = types.StringNull()
			resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
		}
		opError(&resp.Diagnostics, "Create", "load balancer member", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerMemberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var d loadBalancerMemberResourceModel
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
		opError(&resp.Diagnostics, "Read", "load balancer member", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerMemberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var d loadBalancerMemberResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.WriteLoadBalancer(ctx, d.ref(), "update", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Update", "load balancer member", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerMemberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var d loadBalancerMemberResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.WriteLoadBalancer(ctx, d.ref(), "delete", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Delete", "load balancer member", err)
		return
	}
}

func (r *loadBalancerMemberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importLB(ctx, req, resp, "load_balancer_id", "pool_id", "id")
}

func (r *loadBalancerMemberResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var d loadBalancerMemberResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &d)...)
	if d.Address.IsUnknown() || d.Address.IsNull() {
		return
	}
	ip, err := netip.ParseAddr(d.Address.ValueString())
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() {
		resp.Diagnostics.AddAttributeError(path.Root("address"), "Invalid backend address", "Specify the unicast IPv4 address of the backend on the load balancer subnet.")
	}
}
