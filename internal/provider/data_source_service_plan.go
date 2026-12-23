package provider

import (
	"context"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var _ datasource.DataSource = &servicePlanDataSource{}
var _ datasource.DataSourceWithConfigure = &servicePlanDataSource{}

type servicePlanDataSource struct {
	dataSourceBase
}

type servicePlanDataSourceModel struct {
	ResourcePool types.String `tfsdk:"resource_pool"`
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Group        types.String `tfsdk:"group"`
	Type         types.String `tfsdk:"type"`
	Code         types.String `tfsdk:"code"`
	MaxCPU       types.Int64  `tfsdk:"max_cpu"`
	MaxMemory    types.Int64  `tfsdk:"max_memory"`
	MaxStorage   types.Int64  `tfsdk:"max_storage"`
}

func NewServicePlanDataSource() datasource.DataSource {
	return &servicePlanDataSource{}
}

func (d *servicePlanDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_plan"
}

func (d *servicePlanDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		Description: "Looks up a service plan in the first cloud of the selected group using the instance type’s default layout.",
		Attributes: map[string]dschema.Attribute{
			"resource_pool": dschema.StringAttribute{Optional: true, Description: "Project name or pool code. Defaults to the provider project. Supply a project for OpenStack plans because plan IDs can differ by project."},
			"id":            dschema.StringAttribute{Computed: true, Description: "Numeric identifier of the service plan."},
			"name":          dschema.StringAttribute{Required: true, Description: "Service plan name, code or numeric ID supplied as a string."},
			"group":         dschema.StringAttribute{Required: true, Description: "Name of the group the plan is available in."},
			"type":          dschema.StringAttribute{Required: true, Description: "Instance type code the plan applies to (e.g. `MTN-CS10`)."},
			"code":          dschema.StringAttribute{Computed: true, Description: "Code of the service plan."},
			"max_cpu":       dschema.Int64Attribute{Computed: true, Description: "Maximum number of vCPUs the plan provides."},
			"max_memory":    dschema.Int64Attribute{Computed: true, Description: "Maximum memory the plan provides, in bytes."},
			"max_storage":   dschema.Int64Attribute{Computed: true, Description: "Maximum storage the plan provides, in bytes."},
		},
	}
}

func (d *servicePlanDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data servicePlanDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	group, instanceType, err := resolveGroupAndInstanceType(ctx, d.client, data.Group.ValueString(), data.Type.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Resolve MTN Cloud Plan Context Failed", err.Error())
		return
	}
	if len(group.CloudIDs) == 0 || instanceType.DefaultLayoutID == nil {
		resp.Diagnostics.AddError("Invalid MTN Cloud Plan Context", "Group must have a cloud ID and instance type must have a default layout ID.")
		return
	}

	var poolCode string
	if name := firstNonEmpty(data.ResourcePool.ValueString(), d.defaults.ResourcePool); name != "" {
		pool, err := d.client.GetResourcePool(ctx, name, group)
		if err != nil {
			resp.Diagnostics.AddError("Resolve MTN Cloud Resource Pool Failed", err.Error())
			return
		}
		poolCode = pool.ProvisioningCode()
	}
	plan, err := d.client.GetServicePlan(ctx, data.Name.ValueString(), group.CloudIDs[0], *instanceType.DefaultLayoutID, group.ID, poolCode)
	if err != nil {
		resp.Diagnostics.AddError("Read MTN Cloud Service Plan Failed", err.Error())
		return
	}

	// Keep the configured name selector when the lookup used a code or numeric ID.
	data.ID = types.StringValue(strconv.FormatInt(plan.ID, 10))
	data.Code = types.StringValue(plan.Code)
	data.MaxCPU = maybeInt64(plan.MaxCPU)
	data.MaxMemory = maybeInt64(plan.MaxMemory)
	data.MaxStorage = maybeInt64(plan.MaxStorage)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func resolveGroupAndInstanceType(ctx context.Context, apiClient *client.Client, groupName, typeCode string) (*client.Group, *client.InstanceType, error) {
	group, err := apiClient.GetGroupByName(ctx, groupName)
	if err != nil {
		return nil, nil, err
	}
	instanceType, err := apiClient.GetInstanceTypeByCode(ctx, typeCode)
	if err != nil {
		return nil, nil, err
	}
	return group, instanceType, nil
}
