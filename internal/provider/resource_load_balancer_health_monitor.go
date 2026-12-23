package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type loadBalancerHealthMonitorResource struct{ resourceBase }
type loadBalancerHealthMonitorResourceModel struct {
	NetworkID       types.Int64  `tfsdk:"network_id"`
	LoadBalancerID  types.String `tfsdk:"load_balancer_id"`
	PoolID          types.String `tfsdk:"pool_id"`
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Type            types.String `tfsdk:"type"`
	Delay           types.Int64  `tfsdk:"delay"`
	Timeout         types.Int64  `tfsdk:"timeout"`
	MaxRetries      types.Int64  `tfsdk:"max_retries"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	OperatingStatus types.String `tfsdk:"operating_status"`
	Status          types.String `tfsdk:"provisioning_status"`
}

func NewLoadBalancerHealthMonitorResource() resource.Resource {
	return &loadBalancerHealthMonitorResource{}
}

func (r *loadBalancerHealthMonitorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer_health_monitor"
}

func (r *loadBalancerHealthMonitorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Periodically probes the pool. Each pool can have one monitor. HTTP probes use MTN defaults. Requires access to the lboperate.terraform task.", Attributes: map[string]schema.Attribute{
		"network_id":          lbNetwork(),
		"load_balancer_id":    lbFixed("Parent load balancer ID."),
		"pool_id":             lbFixed("Parent pool ID."),
		"id":                  computedIDAttribute("Cloud identifier."),
		"name":                schema.StringAttribute{Required: true, Description: "Display name.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"type":                lbFixed("Use HTTP, TCP, PING or UDP-CONNECT. UDP-CONNECT requires a UDP pool and relies on ICMP Destination Unreachable replies. A blocked UDP packet or ICMP reply can leave a member ONLINE even when traffic cannot reach the application. PING checks ICMP reachability only. Allow ICMP from the monitor subnet on the backend security group. Use HTTP or TCP to check the application.", "HTTP", "TCP", "PING", "UDP-CONNECT"),
		"delay":               schema.Int64Attribute{Required: true, Description: "Seconds between checks. Must be at least 2.", Validators: []validator.Int64{int64validator.AtLeast(2)}},
		"timeout":             schema.Int64Attribute{Required: true, Description: "Probe timeout in seconds. Must be at least 1 and less than `delay`.", Validators: []validator.Int64{int64validator.AtLeast(1)}},
		"max_retries":         schema.Int64Attribute{Required: true, Description: "Consecutive successful checks to mark a backend up, from 1 to 10.", Validators: []validator.Int64{int64validator.Between(1, 10)}},
		"enabled":             schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Whether to enable health monitoring. Defaults to `true`."},
		"operating_status":    schema.StringAttribute{Computed: true, Description: "Observed operational status."},
		"provisioning_status": schema.StringAttribute{Computed: true, Description: "Provisioning state."},
	}}
}

func (d loadBalancerHealthMonitorResourceModel) ref() client.LBRef {
	return client.LBRef{Kind: "monitor", NetworkID: d.NetworkID.ValueInt64(), LoadBalancerID: d.LoadBalancerID.ValueString(), PoolID: d.PoolID.ValueString(), ID: d.ID.ValueString()}
}

func (d loadBalancerHealthMonitorResourceModel) input() client.LBSpec {
	return client.LBSpec{Name: d.Name.ValueString(), Type: d.Type.ValueString(), Delay: d.Delay.ValueInt64(), Timeout: d.Timeout.ValueInt64(), MaxRetries: d.MaxRetries.ValueInt64(), Enabled: d.Enabled.ValueBool()}
}

func (d *loadBalancerHealthMonitorResourceModel) set(x *client.LBObject) {
	d.ID = types.StringValue(x.ID)
	d.Name = types.StringValue(x.Name)
	d.Type = types.StringValue(x.Type)
	d.Delay = types.Int64Value(x.Delay)
	d.Timeout = types.Int64Value(x.Timeout)
	d.MaxRetries = types.Int64Value(x.MaxRetries)
	d.Enabled = types.BoolValue(x.Enabled)
	d.OperatingStatus = types.StringValue(x.OperatingStatus)
	d.Status = types.StringValue(x.Status)
}

func (r *loadBalancerHealthMonitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var d loadBalancerHealthMonitorResourceModel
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
		opError(&resp.Diagnostics, "Create", "load balancer health monitor", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerHealthMonitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var d loadBalancerHealthMonitorResourceModel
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
		opError(&resp.Diagnostics, "Read", "load balancer health monitor", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerHealthMonitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var d loadBalancerHealthMonitorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.WriteLoadBalancer(ctx, d.ref(), "update", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Update", "load balancer health monitor", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *loadBalancerHealthMonitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var d loadBalancerHealthMonitorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := r.client.WriteLoadBalancer(ctx, d.ref(), "delete", d.input())
	if err != nil {
		opError(&resp.Diagnostics, "Delete", "load balancer health monitor", err)
		return
	}
}

func (r *loadBalancerHealthMonitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importLB(ctx, req, resp, "load_balancer_id", "pool_id", "id")
}

func (r *loadBalancerHealthMonitorResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var d loadBalancerHealthMonitorResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &d)...)
	if !d.Delay.IsUnknown() && !d.Delay.IsNull() && d.Timeout.ValueInt64() >= d.Delay.ValueInt64() {
		resp.Diagnostics.AddError("Invalid monitor timeout", "Set timeout below delay.")
	}
}
