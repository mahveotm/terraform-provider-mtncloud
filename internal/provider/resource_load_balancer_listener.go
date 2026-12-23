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

type loadBalancerListenerResource struct{ resourceBase }
type loadBalancerListenerResourceModel struct {
	TLSRef          types.String `tfsdk:"tls_certificate_ref"`
	NetworkID       types.Int64  `tfsdk:"network_id"`
	LoadBalancerID  types.String `tfsdk:"load_balancer_id"`
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Protocol        types.String `tfsdk:"protocol"`
	Port            types.Int64  `tfsdk:"port"`
	DefaultPoolID   types.String `tfsdk:"default_pool_id"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	OperatingStatus types.String `tfsdk:"operating_status"`
	Status          types.String `tfsdk:"provisioning_status"`
}

func NewLoadBalancerListenerResource() resource.Resource { return &loadBalancerListenerResource{} }

func (r *loadBalancerListenerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer_listener"
}

func (r *loadBalancerListenerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Forwards traffic to an existing pool on this load balancer. Requires access to the lboperate.terraform task.", Attributes: map[string]schema.Attribute{
		"network_id":          lbNetwork(),
		"load_balancer_id":    lbFixed("Parent load balancer ID."),
		"id":                  computedIDAttribute("Cloud identifier."),
		"name":                schema.StringAttribute{Required: true, Description: "Display name.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"protocol":            lbFixed("HTTP, TCP, UDP, HTTPS passthrough or TERMINATED_HTTPS. A UDP listener requires a UDP pool.", "HTTP", "TCP", "HTTPS", "TERMINATED_HTTPS", "UDP"),
		"tls_certificate_ref": schema.StringAttribute{Optional: true, Description: "Console TLS container reference required only for TERMINATED_HTTPS. Rotate by changing the reference. A numeric certificate inventory ID is not a TLS container reference.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"port":                lbPort(),
		"default_pool_id":     schema.StringAttribute{Required: true, Description: "Destination pool ID.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"enabled":             schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Allow traffic. Defaults to true."},
		"operating_status":    schema.StringAttribute{Computed: true, Description: "Observed operational status."},
		"provisioning_status": schema.StringAttribute{Computed: true, Description: "Provisioning state."},
	}}
}

func (d loadBalancerListenerResourceModel) ref() client.LBRef {
	return client.LBRef{Kind: "listener", NetworkID: d.NetworkID.ValueInt64(), LoadBalancerID: d.LoadBalancerID.ValueString(), ID: d.ID.ValueString()}
}

func (d loadBalancerListenerResourceModel) input() client.LBSpec {
	return client.LBSpec{TLSRef: d.TLSRef.ValueString(), Name: d.Name.ValueString(), Protocol: d.Protocol.ValueString(), Port: d.Port.ValueInt64(), DefaultPoolID: d.DefaultPoolID.ValueString(), Enabled: d.Enabled.ValueBool()}
}

func (d *loadBalancerListenerResourceModel) set(x *client.LBObject) {
	d.ID = types.StringValue(x.ID)
	d.TLSRef = optionalString(x.TLSRef)
	d.Name = types.StringValue(x.Name)
	d.Protocol = types.StringValue(x.Protocol)
	d.Port = types.Int64Value(x.Port)
	d.DefaultPoolID = types.StringValue(x.DefaultPoolID)
	d.Enabled = types.BoolValue(x.Enabled)
	d.OperatingStatus = types.StringValue(x.OperatingStatus)
	d.Status = types.StringValue(x.Status)
}

func (r *loadBalancerListenerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var d loadBalancerListenerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.WriteLoadBalancer(ctx, d.ref(), "create", d.input())
	if err != nil {
		if x != nil {
			d.ID = types.StringValue(x.ID)
			d.TLSRef = optionalString(x.TLSRef)
			d.Status = types.StringNull()
			d.OperatingStatus = types.StringNull()
			resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
		}
		opError(&resp.Diagnostics, "Create", "load balancer listener", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerListenerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var d loadBalancerListenerResourceModel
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
		opError(&resp.Diagnostics, "Read", "load balancer listener", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerListenerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var d loadBalancerListenerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.WriteLoadBalancer(ctx, d.ref(), "update", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Update", "load balancer listener", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerListenerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var d loadBalancerListenerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.WriteLoadBalancer(ctx, d.ref(), "delete", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Delete", "load balancer listener", err)
		return
	}
}

func (r *loadBalancerListenerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importLB(ctx, req, resp, "load_balancer_id", "id")
}

func (r *loadBalancerListenerResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var d loadBalancerListenerResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &d)...)
	if d.Protocol.IsUnknown() || d.TLSRef.IsUnknown() {
		return
	}
	if (d.Protocol.ValueString() == "TERMINATED_HTTPS") != !d.TLSRef.IsNull() {
		resp.Diagnostics.AddError("Invalid TLS configuration", "Supply tls_certificate_ref for TERMINATED_HTTPS. Omit it for other listener protocols.")
	}
}
