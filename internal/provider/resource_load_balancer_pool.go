package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type loadBalancerPoolResource struct{ resourceBase }
type loadBalancerPoolResourceModel struct {
	NetworkID       types.Int64  `tfsdk:"network_id"`
	LoadBalancerID  types.String `tfsdk:"load_balancer_id"`
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Protocol        types.String `tfsdk:"protocol"`
	Algorithm       types.String `tfsdk:"algorithm"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	OperatingStatus types.String `tfsdk:"operating_status"`
	Status          types.String `tfsdk:"provisioning_status"`
}

func NewLoadBalancerPoolResource() resource.Resource { return &loadBalancerPoolResource{} }

func (r *loadBalancerPoolResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer_pool"
}

func (r *loadBalancerPoolResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	algorithms := []string{"ROUND_ROBIN", "LEAST_CONNECTIONS", "SOURCE_IP"}
	resp.Schema = schema.Schema{Description: "Distributes connections between pool members. Remove members and monitors before deleting. Requires access to the lboperate.terraform task.", Attributes: map[string]schema.Attribute{
		"network_id":          lbNetwork(),
		"load_balancer_id":    lbFixed("Parent load balancer ID."),
		"id":                  computedIDAttribute("Cloud identifier."),
		"name":                schema.StringAttribute{Required: true, Description: "Display name.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"protocol":            lbFixed("HTTP, HTTPS, TCP or UDP. Use a UDP listener for a UDP pool.", "HTTP", "HTTPS", "TCP", "UDP"),
		"algorithm":           schema.StringAttribute{Required: true, Description: "Choose a distribution algorithm from " + joinQuoted(algorithms) + ".", Validators: []validator.String{stringvalidator.OneOf(algorithms...)}},
		"enabled":             schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Allow traffic. Defaults to true."},
		"operating_status":    schema.StringAttribute{Computed: true, Description: "Observed operational status."},
		"provisioning_status": schema.StringAttribute{Computed: true, Description: "Provisioning state."},
	}}
}

func (d loadBalancerPoolResourceModel) ref() client.LBRef {
	return client.LBRef{Kind: "pool", NetworkID: d.NetworkID.ValueInt64(), LoadBalancerID: d.LoadBalancerID.ValueString(), ID: d.ID.ValueString()}
}

func (d loadBalancerPoolResourceModel) input() client.LBSpec {
	return client.LBSpec{Name: d.Name.ValueString(), Protocol: d.Protocol.ValueString(), Algorithm: d.Algorithm.ValueString(), Enabled: d.Enabled.ValueBool()}
}

func (d *loadBalancerPoolResourceModel) set(x *client.LBObject) {
	d.ID = types.StringValue(x.ID)
	d.Name = types.StringValue(x.Name)
	d.Protocol = types.StringValue(x.Protocol)
	d.Algorithm = types.StringValue(x.Algorithm)
	d.Enabled = types.BoolValue(x.Enabled)
	d.OperatingStatus = types.StringValue(x.OperatingStatus)
	d.Status = types.StringValue(x.Status)
}

func (r *loadBalancerPoolResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var d loadBalancerPoolResourceModel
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
		opError(&resp.Diagnostics, "Create", "load balancer pool", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerPoolResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var d loadBalancerPoolResourceModel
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
		opError(&resp.Diagnostics, "Read", "load balancer pool", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerPoolResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var d loadBalancerPoolResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.WriteLoadBalancer(ctx, d.ref(), "update", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Update", "load balancer pool", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerPoolResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var d loadBalancerPoolResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.WriteLoadBalancer(ctx, d.ref(), "delete", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Delete", "load balancer pool", err)
		return
	}
}

func (r *loadBalancerPoolResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importLB(ctx, req, resp, "load_balancer_id", "id")
}
