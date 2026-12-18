package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type kubeResource struct{ vmOrderResource }
type kubeModel struct {
	VMOrderModel
	Cluster    types.Int64  `tfsdk:"cluster_id"`
	Masters    types.Int64  `tfsdk:"control_plane_count"`
	Workers    types.Int64  `tfsdk:"worker_count"`
	WorkerPlan types.String `tfsdk:"worker_plan"`
	WorkerDisk types.Int64  `tfsdk:"worker_root_volume_size_gb"`
	VIP        types.String `tfsdk:"api_virtual_ip"`
	CNI        types.String `tfsdk:"cni_provider"`
	Groups     types.Set    `tfsdk:"security_groups"`
}

func NewKubeResource() resource.Resource {
	return &kubeResource{vmOrderResource{label: "Kubernetes", code: client.KubernetesCode, newModel: func() vmOrderModel { return &kubeModel{Groups: types.SetNull(types.StringType)} }}}
}
func (*kubeResource) Metadata(_ context.Context, q resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_kubernetes_order"
}
func (*kubeResource) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	a := vmOrderAttributes(client.KubernetesCode)
	delete(a, "delete_instance_id")
	a["control_plane_count"] = schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.OneOf(1, 3)}, Description: "One control plane or three with an existing VIP."}
	a["worker_count"] = schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.AtLeast(0)}, Description: "Initial worker count. Zero selects single-node mode."}
	a["worker_plan"] = schema.StringAttribute{Optional: true, Description: "Worker plan. Defaults to the control-plane plan."}
	a["worker_root_volume_size_gb"] = schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Worker root disk GiB. Defaults to the control-plane disk size."}
	a["api_virtual_ip"] = schema.StringAttribute{Optional: true, Description: "Reserved virtual IP in this subnet for the three-node control plane."}
	a["cni_provider"] = schema.StringAttribute{Required: true, Description: "Live network plugin choice, such as Flannel or Calico."}
	a["security_groups"] = schema.SetAttribute{Required: true, ElementType: types.StringType, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}, Description: "Project security groups shared by the nodes."}
	a["cluster_id"] = schema.Int64Attribute{Computed: true, Description: "Cluster ID verified through structured execution metadata, if available."}
	for _, key := range []string{"instance_id", "creation_instance_id", "creation_execution_id"} {
		a[key] = schema.Int64Attribute{Computed: true, Description: "Reserved for VM orders. Always null."}
	}
	a["provisioning_status"] = schema.StringAttribute{Computed: true, Description: "Running requires a verified cluster link and matching node count. Check workload readiness separately."}
	o.Schema = schema.Schema{Description: "Preview a billable self-managed Kubernetes order. Inputs are immutable. MTN selects the initial version. Verify delivery before retrying. Apply allow_forget separately to release tracking. This leaves the cluster and its infrastructure billable.", Attributes: a}
}
func (*kubeModel) deleteTarget() types.Int64 { return types.Int64Null() }
func (m *kubeModel) request(ctx context.Context, c *client.Client, group, _ string) (client.CatalogOrderRequest, error) {
	in := client.CatalogVMInput{Name: m.Name.ValueString(), Group: group, CloudID: m.Cloud.ValueInt64(), NetworkID: m.Network.ValueInt64(), ResourcePool: m.Pool.ValueString(), Plan: m.Plan.ValueString(), Version: m.CNI.ValueString(), RootVolumeSize: m.Disk.ValueInt64()}
	if m.Groups.ElementsAs(ctx, &in.SecurityGroups, false).HasError() {
		return client.CatalogOrderRequest{}, fmt.Errorf("invalid security groups")
	}
	return c.KubernetesOrder(ctx, client.KubernetesInput{CatalogVMInput: in, Masters: m.Masters.ValueInt64(), Workers: m.Workers.ValueInt64(), WorkerPlan: m.WorkerPlan.ValueString(), WorkerDisk: m.WorkerDisk.ValueInt64(), VIP: m.VIP.ValueString()})
}
