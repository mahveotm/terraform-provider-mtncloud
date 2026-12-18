package provider

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/action"
	as "github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	ds "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	es "github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type clusterSource struct{ dataSourceBase }

func newClusterSource() datasource.DataSource { return &clusterSource{} }
func (*clusterSource) Metadata(_ context.Context, q datasource.MetadataRequest, o *datasource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_kubernetes_cluster"
}

type clusterModel struct {
	ID       types.Int64  `tfsdk:"id"`
	UUID     types.String `tfsdk:"uuid"`
	Name     types.String `tfsdk:"name"`
	Version  types.String `tfsdk:"version"`
	Status   types.String `tfsdk:"status"`
	Nodes    types.Map    `tfsdk:"node_roles"`
	Upgrades types.Map    `tfsdk:"available_updates"`
	Include  types.Bool   `tfsdk:"include_updates"`
}

func (*clusterSource) Schema(_ context.Context, _ datasource.SchemaRequest, o *datasource.SchemaResponse) {
	o.Schema = ds.Schema{Description: "Inspect Kubernetes identity and server roles without storing access credentials.", Attributes: map[string]ds.Attribute{
		"id": ds.Int64Attribute{Required: true, Description: "Cluster ID."}, "uuid": ds.StringAttribute{Computed: true, Description: "Cloud UUID."}, "name": ds.StringAttribute{Computed: true, Description: "Cluster name."}, "version": ds.StringAttribute{Computed: true, Description: "Reported service version."}, "status": ds.StringAttribute{Computed: true, Description: "Cluster status."},
		"node_roles":        ds.MapAttribute{Computed: true, ElementType: types.StringType, Description: "Compute server ID to node role."},
		"include_updates":   ds.BoolAttribute{Optional: true, Description: "Request available upgrade definitions."},
		"available_updates": ds.MapAttribute{Computed: true, ElementType: types.StringType, Description: "Offered update ID to target version when requested."},
	}}
}
func (r *clusterSource) Read(ctx context.Context, q datasource.ReadRequest, o *datasource.ReadResponse) {
	var m clusterModel
	d := &o.Diagnostics
	d.Append(q.Config.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	k, e := r.client.Cluster(ctx, m.ID.ValueInt64())
	if e != nil {
		opError(d, "Read", "cluster", e)
		return
	}
	m.Name = types.StringValue(k.Name)
	m.UUID = types.StringValue(k.UUID)
	m.Version = optionalString(k.ServiceVersion)
	m.Status = optionalString(k.Status)
	nodes := map[string]string{}
	for _, v := range k.Servers {
		key := strconv.FormatInt(v.ID, 10)
		if v.ID < 1 || v.ComputeServerType.NodeType == "" || nodes[key] != "" {
			d.AddError("Invalid node inventory", "Verify server identifiers and node types.")
			return
		}
		nodes[key] = v.ComputeServerType.NodeType
	}
	m.Nodes = types.MapNull(types.StringType)
	if k.Servers != nil {
		a, di := types.MapValueFrom(ctx, types.StringType, nodes)
		d.Append(di...)
		m.Nodes = a
	}
	m.Upgrades = types.MapNull(types.StringType)
	if m.Include.ValueBool() {
		rows, e := r.client.ClusterUpdates(ctx, k.ID)
		if e != nil {
			opError(d, "Read", "updates", e)
			return
		}
		updates := map[string]string{}
		for _, v := range rows {
			updates[strconv.FormatInt(v.ID, 10)] = v.UpdateVersion
		}
		a, di := types.MapValueFrom(ctx, types.StringType, updates)
		d.Append(di...)
		m.Upgrades = a
	}
	d.Append(o.State.Set(ctx, &m)...)
}

type kubeConfig struct{ c *client.Client }

func (*kubeConfig) Metadata(_ context.Context, q ephemeral.MetadataRequest, o *ephemeral.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_kubeconfig"
}
func (*kubeConfig) Schema(_ context.Context, _ ephemeral.SchemaRequest, o *ephemeral.SchemaResponse) {
	o.Schema = es.Schema{Description: "Read ephemeral kubeconfig material from MTN for a verified cluster.", Attributes: map[string]es.Attribute{
		"cluster_id": es.Int64Attribute{Required: true, Description: "Numeric cluster ID."}, "cluster_uuid": es.StringAttribute{Required: true, Description: "Expected cloud UUID."}, "config": es.StringAttribute{Computed: true, Sensitive: true, Description: "Kubeconfig as returned by MTN. Use only in ephemeral contexts."},
	}}
}
func (r *kubeConfig) Configure(_ context.Context, q ephemeral.ConfigureRequest, o *ephemeral.ConfigureResponse) {
	if q.ProviderData == nil {
		return
	}
	d, ok := q.ProviderData.(*mtnCloudProviderData)
	if !ok {
		o.Diagnostics.AddError("Missing MTN configuration", "Configure the provider.")
		return
	}
	r.c = d.Client
}
func (r *kubeConfig) Open(ctx context.Context, q ephemeral.OpenRequest, o *ephemeral.OpenResponse) {
	var m struct {
		ID     types.Int64  `tfsdk:"cluster_id"`
		UUID   types.String `tfsdk:"cluster_uuid"`
		Config types.String `tfsdk:"config"`
	}
	o.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	if r.c == nil {
		o.Diagnostics.AddError("Missing client", "Configure MTN.")
		return
	}
	config, e := r.c.ClusterConfig(ctx, m.ID.ValueInt64(), m.UUID.ValueString())
	if e != nil {
		opError(&o.Diagnostics, "Read", "kubeconfig", e)
		return
	}
	m.Config = types.StringValue(config)
	o.Diagnostics.Append(o.Result.Set(ctx, &m)...)
}

type kubeChange struct{ c *client.Client }

func (*kubeChange) Metadata(_ context.Context, q action.MetadataRequest, o *action.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_kubernetes_change"
}
func (*kubeChange) Schema(_ context.Context, _ action.SchemaRequest, o *action.SchemaResponse) {
	o.Schema = as.Schema{Description: "Submit a version upgrade or configure one worker autoscaler group. Review costs, workload disruption and backup readiness first.", Attributes: map[string]as.Attribute{
		"cluster_id": as.Int64Attribute{Required: true, Description: "Cluster ID."}, "cluster_uuid": as.StringAttribute{Required: true, Description: "Expected UUID."}, "current_version": as.StringAttribute{Required: true, Description: "Expected service version."},
		"update_id": as.Int64Attribute{Optional: true, Description: "Offered upgrade ID."}, "target_version": as.StringAttribute{Optional: true, Description: "Exact version for that upgrade."},
		"worker_group": as.StringAttribute{Optional: true, Description: "Single autoscaler group."}, "min_workers": as.Int64Attribute{Optional: true, Description: "Positive minimum."}, "max_workers": as.Int64Attribute{Optional: true, Description: "Maximum worker count."},
		"confirm": as.StringAttribute{Required: true, Description: "UPGRADE id/version or SCALE id/min/max."},
	}}
}
func (r *kubeChange) Configure(_ context.Context, q action.ConfigureRequest, o *action.ConfigureResponse) {
	if q.ProviderData == nil {
		return
	}
	d, ok := q.ProviderData.(*mtnCloudProviderData)
	if !ok {
		o.Diagnostics.AddError("Invalid provider configuration", "Configure MTN.")
		return
	}
	r.c = d.Client
}
func (r *kubeChange) Invoke(ctx context.Context, q action.InvokeRequest, o *action.InvokeResponse) {
	var m struct {
		ID      types.Int64  `tfsdk:"cluster_id"`
		UUID    types.String `tfsdk:"cluster_uuid"`
		Current types.String `tfsdk:"current_version"`
		Update  types.Int64  `tfsdk:"update_id"`
		Version types.String `tfsdk:"target_version"`
		Group   types.String `tfsdk:"worker_group"`
		Min     types.Int64  `tfsdk:"min_workers"`
		Max     types.Int64  `tfsdk:"max_workers"`
		Confirm types.String `tfsdk:"confirm"`
	}
	o.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	in := client.ClusterChange{ID: m.ID.ValueInt64(), UUID: m.UUID.ValueString(), Current: m.Current.ValueString(), UpdateID: m.Update.ValueInt64(), Target: m.Version.ValueString(), Group: m.Group.ValueString(), Min: m.Min.ValueInt64(), Max: m.Max.ValueInt64()}
	upgrade := in.UpdateID > 0 && m.Group.IsNull() && m.Min.IsNull() && m.Max.IsNull() && m.Confirm.ValueString() == fmt.Sprintf("UPGRADE %d/%s", in.ID, in.Target)
	scale := m.Update.IsNull() && m.Version.IsNull() && m.Confirm.ValueString() == fmt.Sprintf("SCALE %d/%d/%d", in.ID, in.Min, in.Max)
	if r.c == nil || (!upgrade && !scale) {
		o.Diagnostics.AddError("Change refused", "Specify exactly one operation and its matching confirmation.")
		return
	}
	if e := r.c.ChangeCluster(ctx, in); e != nil {
		opError(&o.Diagnostics, "Change", "cluster", e)
		return
	}
	o.Diagnostics.AddWarning("Request acknowledged", "Check cluster activity and workload health in MTN before proceeding.")
}
