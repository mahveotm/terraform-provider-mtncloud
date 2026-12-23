package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type containerEngineResource struct{ vmOrderResource }
type containerEngineModel struct {
	ReceiptOrderModel
	Layout       types.String `tfsdk:"cluster_layout"`
	Version      types.String `tfsdk:"kubernetes_version"`
	PodCIDR      types.String `tfsdk:"pod_cidr"`
	ServiceCIDR  types.String `tfsdk:"service_cidr"`
	Workers      types.Int64  `tfsdk:"worker_count"`
	WorkerPlan   types.String `tfsdk:"worker_plan"`
	WorkerDisk   types.Int64  `tfsdk:"worker_root_volume_size_gb"`
	Groups       types.Set    `tfsdk:"security_groups"`
	WorkerGroups types.Set    `tfsdk:"worker_security_groups"`
	Autoscaler   types.Bool   `tfsdk:"enable_autoscaler"`
	MinNodes     types.Int64  `tfsdk:"autoscaler_min_nodes"`
	MaxNodes     types.Int64  `tfsdk:"autoscaler_max_nodes"`
}

func NewContainerEngineOrderResource() resource.Resource {
	return &containerEngineResource{vmOrderResource{label: "MTN Container Engine", code: client.ContainerEngineCode, newModel: func() vmOrderModel {
		return &containerEngineModel{Groups: types.SetNull(types.StringType), WorkerGroups: types.SetNull(types.StringType)}
	}}}
}

func (*containerEngineResource) Metadata(_ context.Context, q resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_container_engine_order"
}

func (*containerEngineResource) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	a := receiptOrderAttributes(client.ContainerEngineCode)
	addWorkerSizing(a)
	positive := []validator.Int64{int64validator.AtLeast(1)}
	groups := []validator.Set{setvalidator.SizeAtLeast(1)}
	a["security_groups"] = schema.SetAttribute{Required: true, ElementType: types.StringType, Validators: groups, Description: "Project security groups for the control plane."}
	a["worker_security_groups"] = schema.SetAttribute{Optional: true, ElementType: types.StringType, Validators: groups, Description: "Project security groups for workers. Defaults to the control-plane groups."}
	a["cluster_layout"] = schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("single", "ha3", "ha5")}, Description: "Control-plane layout. Choose single, ha3 or ha5 for one, three or five control-plane nodes."}
	a["kubernetes_version"] = schema.StringAttribute{Required: true, Description: "Exact label or value from the k8s_version catalog options."}
	a["worker_count"] = schema.Int64Attribute{Required: true, Validators: positive, Description: "Initial worker count. All layouts require at least one worker."}
	a["pod_cidr"] = schema.StringAttribute{Required: true, Description: "IPv4 network for pods, separate from services and the selected subnet."}
	a["service_cidr"] = schema.StringAttribute{Required: true, Description: "IPv4 network for services, separate from pods and the selected subnet."}
	a["enable_autoscaler"] = schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Request worker autoscaling at creation. Defaults to false."}
	a["autoscaler_min_nodes"] = schema.Int64Attribute{Optional: true, Validators: positive, Description: "Minimum workers. Required only when autoscaling is enabled. Omit otherwise."}
	a["autoscaler_max_nodes"] = schema.Int64Attribute{Optional: true, Validators: positive, Description: "Maximum workers, at least the minimum. Required only when autoscaling is enabled. Omit otherwise."}
	o.Schema = schema.Schema{Attributes: a, Description: "Submits a billable MTN Container Engine order on apply. This preview resource tracks only the catalog receipt. Order inputs are immutable. Terraform cannot verify cluster readiness or delete the cluster."}
}

func (m *containerEngineModel) request(ctx context.Context, c *client.Client, group, _ string) (client.CatalogOrderRequest, error) {
	in := client.ContainerEngineInput{
		CatalogVMInput: client.CatalogVMInput{Name: m.Name.ValueString(), Group: group, CloudID: m.Cloud.ValueInt64(), NetworkID: m.Network.ValueInt64(), ResourcePool: m.Pool.ValueString(), Plan: m.Plan.ValueString(), RootVolumeSize: m.Disk.ValueInt64(), Version: m.Version.ValueString()},
		Layout:         m.Layout.ValueString(), PodCIDR: m.PodCIDR.ValueString(), ServiceCIDR: m.ServiceCIDR.ValueString(),
		Workers: m.Workers.ValueInt64(), WorkerPlan: m.WorkerPlan.ValueString(), WorkerDisk: m.WorkerDisk.ValueInt64(),
		Autoscaler: m.Autoscaler.ValueBool(), MinNodes: m.MinNodes.ValueInt64(), MaxNodes: m.MaxNodes.ValueInt64(),
	}
	if m.Groups.ElementsAs(ctx, &in.SecurityGroups, false).HasError() || (!m.WorkerGroups.IsNull() && m.WorkerGroups.ElementsAs(ctx, &in.WorkerGroups, false).HasError()) {
		return client.CatalogOrderRequest{}, fmt.Errorf("invalid Container Engine security groups")
	}
	return c.ContainerEngineOrder(ctx, in)
}
