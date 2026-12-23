package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type kubeResource struct{ vmOrderResource }
type kubeModel struct {
	VMOrderModel
	UUID       types.String `tfsdk:"cluster_uuid"`
	Roles      types.Map    `tfsdk:"initial_node_roles"`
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
	return &kubeResource{vmOrderResource{label: "Kubernetes", code: client.KubernetesCode, newModel: func() vmOrderModel {
		return &kubeModel{Roles: types.MapNull(types.StringType), Groups: types.SetNull(types.StringType)}
	}}}
}
func (*kubeResource) Metadata(_ context.Context, q resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_kubernetes_order"
}
func (*kubeResource) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	a := vmOrderAttributes(client.KubernetesCode)
	delete(a, "delete_instance_id")
	a["control_plane_count"] = schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.OneOf(1, 3)}, Description: "One control plane or three with an existing VIP."}
	a["worker_count"] = schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.AtLeast(0)}, Description: "Initial worker count. Zero selects single-node mode."}
	addWorkerSizing(a)
	a["api_virtual_ip"] = schema.StringAttribute{Optional: true, Description: "Reserved virtual IP in this subnet for the three-node control plane."}
	a["cni_provider"] = schema.StringAttribute{Required: true, Description: "Live network plugin choice, such as Flannel or Calico."}
	a["security_groups"] = schema.SetAttribute{Required: true, ElementType: types.StringType, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}, Description: "Project security groups shared by the nodes."}
	a["cluster_id"] = schema.Int64Attribute{Computed: true, Description: "Cluster ID verified through structured execution metadata, if available."}
	a["creation_execution_id"] = schema.Int64Attribute{Computed: true, Description: "First workflow execution observed for this receipt, including on import. A changed link cannot replace it."}
	a["cluster_uuid"] = schema.StringAttribute{Computed: true, Description: "UUID pinned to the workflow-linked cluster. A changed UUID requires investigation."}
	a["initial_node_roles"] = schema.MapAttribute{Computed: true, ElementType: types.StringType, Description: "Original server IDs and roles at first verified placement. Scaling and drift preserve this baseline."}
	for _, key := range []string{"instance_id", "creation_instance_id"} {
		a[key] = schema.Int64Attribute{Computed: true, Description: "Reserved for VM orders. Always null."}
	}
	a["provisioning_status"] = schema.StringAttribute{Computed: true, Description: "Running requires a healthy cluster, verified placement and matching roles. Scaled indicates a worker change consistent with autoscaler bounds. Drifted indicates unexpected topology. Missing evidence leaves delivery unverified. Check workloads separately."}
	o.Schema = schema.Schema{Description: "Submits a billable self-managed Kubernetes order on apply. This preview resource has immutable order inputs. MTN Cloud selects the initial version. Verify delivery before retrying. Apply `allow_forget = true` separately to stop tracking the order. The cluster and its infrastructure remain billable.", Attributes: a}
}
func (*kubeModel) deleteTarget() types.Int64 { return types.Int64Null() }
func (m *kubeModel) request(ctx context.Context, c *client.Client, group, _ string) (client.CatalogOrderRequest, error) {
	in := client.CatalogVMInput{Name: m.Name.ValueString(), Group: group, CloudID: m.Cloud.ValueInt64(), NetworkID: m.Network.ValueInt64(), ResourcePool: m.Pool.ValueString(), Plan: m.Plan.ValueString(), Version: m.CNI.ValueString(), RootVolumeSize: m.Disk.ValueInt64()}
	if m.Groups.ElementsAs(ctx, &in.SecurityGroups, false).HasError() {
		return client.CatalogOrderRequest{}, fmt.Errorf("invalid security groups")
	}
	return c.KubernetesOrder(ctx, client.KubernetesInput{CatalogVMInput: in, Masters: m.Masters.ValueInt64(), Workers: m.Workers.ValueInt64(), WorkerPlan: m.WorkerPlan.ValueString(), WorkerDisk: m.WorkerDisk.ValueInt64(), VIP: m.VIP.ValueString()})
}

func (m *kubeModel) expectation(group string, roles map[string]string) client.KubernetesExpectation {
	return client.KubernetesExpectation{
		KubernetesBinding: client.KubernetesBinding{ExecutionID: m.Receipt.ValueInt64(), ClusterID: m.Cluster.ValueInt64(), UUID: m.UUID.ValueString(), Roles: roles},
		CatalogScope:      client.CatalogScope{Group: firstNonEmpty(m.Group.ValueString(), group), CloudID: m.Cloud.ValueInt64(), ResourcePool: m.Pool.ValueString()},
		ProductID:         m.Product.ValueInt64(), NetworkID: m.Network.ValueInt64(), Masters: m.Masters.ValueInt64(), Workers: m.Workers.ValueInt64(), Name: m.Name.ValueString(),
	}
}

func (m *kubeModel) recordDelivery(ctx context.Context, result client.KubernetesDelivery, d *diag.Diagnostics) {
	m.Provisioning = types.StringValue(result.Status)
	m.Cluster = int64ValueOrNull(result.ClusterID)
	m.UUID = optionalString(result.UUID)
	m.Receipt = int64ValueOrNull(result.ExecutionID)
	if m.Roles.IsNull() && result.Roles != nil {
		roles, diags := types.MapValueFrom(ctx, types.StringType, result.Roles)
		d.Append(diags...)
		if !diags.HasError() {
			m.Roles = roles
		}
	}
}

func addWorkerSizing(a map[string]schema.Attribute) {
	a["worker_plan"] = schema.StringAttribute{Optional: true, Description: "Worker plan. Defaults to the control-plane plan."}
	a["worker_root_volume_size_gb"] = schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Worker root disk GiB. Defaults to the control-plane disk size."}
}
