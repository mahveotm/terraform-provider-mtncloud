package provider

import (
	"context"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type LBPolicy struct{ resourceBase }
type LBPolicyModel struct {
	NetworkID      types.Int64  `tfsdk:"network_id"`
	LoadBalancerID types.String `tfsdk:"load_balancer_id"`
	ListenerID     types.String `tfsdk:"listener_id"`
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Position       types.Int64  `tfsdk:"position"`
	Host           types.String `tfsdk:"host"`
	PathPrefix     types.String `tfsdk:"path_prefix"`
	Action         types.String `tfsdk:"action"`
	RedirectURL    types.String `tfsdk:"redirect_url"`
	RedirectPoolID types.String `tfsdk:"redirect_pool_id"`
}

func NewLBPolicy() resource.Resource { return &LBPolicy{} }

func (r *LBPolicy) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_load_balancer_l7_policy"
}

func (r *LBPolicy) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	optional := func(desc string) schema.StringAttribute {
		a := lbFixed(desc)
		a.Required = false
		a.Optional = true

		return a
	}
	actions := []string{"REJECT", "REDIRECT_TO_POOL", "REDIRECT_TO_URL"}
	resp.Schema = schema.Schema{Description: "Appends an enabled HTTP policy. Supply `host`, `path_prefix` or both. When supplied together, both conditions must match. Chain policies in position order using `depends_on`. Changing a policy replaces it and can interrupt traffic. Remove later policies before replacing earlier ones. Requires access to the lboperate.terraform task.", Attributes: map[string]schema.Attribute{
		"network_id":       lbNetwork(),
		"load_balancer_id": lbFixed("Parent load balancer ID."),
		"listener_id":      lbFixed("Parent HTTP listener ID."),
		"id":               computedIDAttribute("Cloud identifier."),
		"name":             lbFixed("Policy name."),
		"position":         schema.Int64Attribute{Required: true, Description: "One-based append position.", Validators: []validator.Int64{int64validator.AtLeast(1)}, PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}},
		"action":           lbFixed("Action on a matching request. Choose from "+joinQuoted(actions)+".", actions...),
		"host":             optional("Exact request hostname."),
		"path_prefix":      optional("Request path starting with /."),
		"redirect_url":     optional("Absolute HTTP or HTTPS URL without credentials. Set only for `REDIRECT_TO_URL`."),
		"redirect_pool_id": optional("HTTP pool ID. Set only for `REDIRECT_TO_POOL`.")}}
}

func (d LBPolicyModel) ref() client.LBRef {
	return client.LBRef{Kind: "l7policy", NetworkID: d.NetworkID.ValueInt64(), LoadBalancerID: d.LoadBalancerID.ValueString(), ListenerID: d.ListenerID.ValueString(), ID: d.ID.ValueString()}
}

func (d LBPolicyModel) input() client.LBSpec {
	route := client.LBRoute{Position: d.Position.ValueInt64(), Action: d.Action.ValueString(), URL: d.RedirectURL.ValueString(), Destination: d.RedirectPoolID.ValueString()}
	if !d.Host.IsNull() {
		route.Rules = append(route.Rules, client.LBCondition{Type: "HOST_NAME", Compare: "EQUAL_TO", Value: d.Host.ValueString(), Enabled: true})
	}
	if !d.PathPrefix.IsNull() {
		route.Rules = append(route.Rules, client.LBCondition{Type: "PATH", Compare: "STARTS_WITH", Value: d.PathPrefix.ValueString(), Enabled: true})
	}
	return client.LBSpec{Name: d.Name.ValueString(), LBRoute: route}
}

func (d *LBPolicyModel) set(x *client.LBObject) {
	d.ID = types.StringValue(x.ID)
	d.Name = types.StringValue(x.Name)
	d.Position = types.Int64Value(x.Position)
	d.Action = types.StringValue(x.Action)
	d.RedirectURL, d.RedirectPoolID, d.Host, d.PathPrefix = types.StringNull(), types.StringNull(), types.StringNull(), types.StringNull()
	if x.URL != "" {
		d.RedirectURL = types.StringValue(x.URL)
	}
	if x.Destination != "" {
		d.RedirectPoolID = types.StringValue(x.Destination)
	}
	for _, v := range x.Rules {
		if v.Type == "PATH" {
			d.PathPrefix = types.StringValue(v.Value)
		} else {
			d.Host = types.StringValue(v.Value)
		}
	}
}

func (r *LBPolicy) ValidateConfig(ctx context.Context, q resource.ValidateConfigRequest, o *resource.ValidateConfigResponse) {
	var d LBPolicyModel
	o.Diagnostics.Append(q.Config.Get(ctx, &d)...)
	if d.Host.IsNull() && d.PathPrefix.IsNull() {
		o.Diagnostics.AddError("Missing condition", "Set host or path_prefix.")
	}
	if !d.PathPrefix.IsUnknown() && !d.PathPrefix.IsNull() && !strings.HasPrefix(d.PathPrefix.ValueString(), "/") {
		o.Diagnostics.AddError("Invalid path", "Start path_prefix with /.")
	}
	if !d.RedirectURL.IsUnknown() && !d.RedirectURL.IsNull() {
		u, e := url.Parse(d.RedirectURL.ValueString())
		if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
			o.Diagnostics.AddError("Invalid URL", "Use an absolute HTTP or HTTPS URL without credentials.")
		}
	}
	if !d.Action.IsUnknown() && !d.RedirectPoolID.IsUnknown() && !d.RedirectURL.IsUnknown() && ((d.Action.ValueString() == "REDIRECT_TO_POOL") != (!d.RedirectPoolID.IsNull()) || (d.Action.ValueString() == "REDIRECT_TO_URL") != (!d.RedirectURL.IsNull())) {
		o.Diagnostics.AddError("Invalid redirect", "For REDIRECT_TO_POOL supply redirect_pool_id. For REDIRECT_TO_URL supply redirect_url. For REJECT omit both.")
	}
}

func (r *LBPolicy) ImportState(ctx context.Context, q resource.ImportStateRequest, o *resource.ImportStateResponse) {
	importLB(ctx, q, o, "load_balancer_id", "listener_id", "id")
}

func (r *LBPolicy) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var d LBPolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &d)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.WriteLoadBalancer(ctx, d.ref(), "create", d.input())
	if err != nil {
		if x != nil {
			d.ID = types.StringValue(x.ID)

			resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
		}
		opError(&resp.Diagnostics, "Create", "load balancer l7 policy", err)
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *LBPolicy) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var d LBPolicyModel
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
		opError(&resp.Diagnostics, "Read", "load balancer l7 policy", err)
		return
	}
	if !x.Enabled || !x.ValidRules() || x.Position < 1 || x.Name == "" {
		resp.Diagnostics.AddError("Cannot represent policy", "Verify enabled policy settings and expanded host or path rules before continuing.")
		return
	}
	d.set(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &d)...)
}

func (r *LBPolicy) Update(_ context.Context, _ resource.UpdateRequest, o *resource.UpdateResponse) {
	o.Diagnostics.AddError("Replacement required", "Replace this object to change its settings.")
}

func (r *LBPolicy) Delete(ctx context.Context, q resource.DeleteRequest, o *resource.DeleteResponse) {
	var d LBPolicyModel
	o.Diagnostics.Append(q.State.Get(ctx, &d)...)
	if o.Diagnostics.HasError() {
		return
	}
	if _, e := r.client.WriteLoadBalancer(ctx, d.ref(), "delete", d.input()); e != nil {
		opError(&o.Diagnostics, "Delete", "load balancer l7 policy", e)
	}
}
