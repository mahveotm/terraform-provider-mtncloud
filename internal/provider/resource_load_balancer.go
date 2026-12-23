package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type loadBalancerResource struct{ provisioningBase }
type loadBalancerResourceModel struct {
	NetworkID       types.Int64  `tfsdk:"network_id"`
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	VIPAddress      types.String `tfsdk:"vip_address"`
	VIPSubnetID     types.String `tfsdk:"vip_subnet_id"`
	OperatingStatus types.String `tfsdk:"operating_status"`
	Status          types.String `tfsdk:"provisioning_status"`
}

func NewLoadBalancerResource() resource.Resource { return &loadBalancerResource{} }

func (r *loadBalancerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer"
}

func (r *loadBalancerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Creates a private virtual IP on a network with one subnet. Remove listeners and pools before deleting. Requires access to the lboperate.terraform task.", Attributes: map[string]schema.Attribute{
		"network_id":          lbNetwork(),
		"id":                  computedIDAttribute("Cloud identifier."),
		"name":                schema.StringAttribute{Required: true, Description: "Display name.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"vip_address":         schema.StringAttribute{Computed: true, Description: "Allocated private IP address."},
		"vip_subnet_id":       schema.StringAttribute{Computed: true, Description: "External subnet ID."},
		"operating_status":    schema.StringAttribute{Computed: true, Description: "Observed operational status."},
		"provisioning_status": schema.StringAttribute{Computed: true, Description: "Provisioning state."},
	}}
}

func (d loadBalancerResourceModel) ref() client.LBRef {
	return client.LBRef{Kind: "loadbalancer", NetworkID: d.NetworkID.ValueInt64(), ID: d.ID.ValueString(), LoadBalancerID: d.ID.ValueString()}
}

func (d loadBalancerResourceModel) input() client.LBSpec {
	return client.LBSpec{Name: d.Name.ValueString()}
}

func (d *loadBalancerResourceModel) set(x *client.LBObject) {
	d.ID = types.StringValue(x.ID)
	d.Name = types.StringValue(x.Name)
	d.VIPAddress = types.StringValue(x.VIPAddress)
	d.VIPSubnetID = types.StringValue(x.VIPSubnetID)
	d.OperatingStatus = types.StringValue(x.OperatingStatus)
	d.Status = types.StringValue(x.Status)
}

func (r *loadBalancerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &resp.Diagnostics) {
		return
	}
	var d loadBalancerResourceModel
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
			d.VIPAddress = types.StringNull()
			d.VIPSubnetID = types.StringNull()
			resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
		}
		opError(&resp.Diagnostics, "Create", "load balancer", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var d loadBalancerResourceModel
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
		opError(&resp.Diagnostics, "Read", "load balancer", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var d loadBalancerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.WriteLoadBalancer(ctx, d.ref(), "update", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Update", "load balancer", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var d loadBalancerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.WriteLoadBalancer(ctx, d.ref(), "delete", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Delete", "load balancer", err)
		return
	}
}

func (r *loadBalancerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importLB(ctx, req, resp, "id")
}
