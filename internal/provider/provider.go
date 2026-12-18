package provider

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	pschema "github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var _ provider.Provider = &mtnCloudProvider{}

type mtnCloudProvider struct {
	version string
}

type providerModel struct {
	CloudID          types.Int64  `tfsdk:"cloud_id"`
	Project          types.String `tfsdk:"project"`
	URL              types.String `tfsdk:"url"`
	TokenFile        types.String `tfsdk:"token_file"`
	Token            types.String `tfsdk:"token"`
	Username         types.String `tfsdk:"username"`
	Password         types.String `tfsdk:"password"`
	Timeout          types.Int64  `tfsdk:"timeout"`
	Insecure         types.Bool   `tfsdk:"insecure"`
	Group            types.String `tfsdk:"group"`
	ResourcePool     types.String `tfsdk:"resource_pool"`
	AvailabilityZone types.String `tfsdk:"availability_zone"`
	DefaultLabels    types.List   `tfsdk:"default_labels"`
	DefaultTags      types.Map    `tfsdk:"default_tags"`
}

// mtnCloudProviderData is shared with every resource and data source. It carries
// the API client plus provider-level defaults that resources inherit when their
// own attribute is unset (resource values always win).
type mtnCloudProviderData struct {
	CloudID          int64
	Client           *client.Client
	Group            string
	ResourcePool     string
	AvailabilityZone string
	DefaultLabels    []string
	DefaultTags      map[string]string
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &mtnCloudProvider{version: version}
	}
}

func (p *mtnCloudProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "mtncloud"
	resp.Version = p.version
}

func (p *mtnCloudProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = pschema.Schema{
		Description: "The MTN Cloud provider manages MTN Cloud (Morpheus-based) infrastructure: " +
			"compute instances, networks, security groups, and storage/archive buckets. " +
			"Configure it with an API token, token file or username/password, and optionally set a " +
			"default group, resource pool, and tags/labels that resources inherit.",
		Attributes: map[string]pschema.Attribute{
			"url": pschema.StringAttribute{
				Optional:    true,
				Description: "MTN Cloud console URL. May also be set with MTN_CLOUD_URL.",
			},
			"token_file": pschema.StringAttribute{Optional: true, Description: "Path to a file containing one bearer token. Re-read once on HTTP 401. May also be set with MTN_CLOUD_TOKEN_FILE."},
			"token": pschema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "MTN Cloud API token. May also be set with MTN_CLOUD_TOKEN.",
			},
			"username": pschema.StringAttribute{
				Optional:    true,
				Description: "MTN Cloud username for password authentication. May also be set with MTN_CLOUD_USERNAME.",
			},
			"password": pschema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "MTN Cloud password for password authentication. May also be set with MTN_CLOUD_PASSWORD.",
			},
			"timeout": pschema.Int64Attribute{
				Optional:    true,
				Description: "HTTP request timeout in seconds. May also be set with MTN_CLOUD_TIMEOUT.",
				Validators:  []validator.Int64{int64validator.AtLeast(1)},
			},
			"insecure": pschema.BoolAttribute{
				Optional:    true,
				Description: "Disable TLS certificate verification. MTN_CLOUD_VERIFY_SSL=false also enables this.",
			},
			"group": pschema.StringAttribute{
				Optional:    true,
				Description: "Default group/site name used by resources that omit `group`. May also be set with MTN_CLOUD_GROUP.",
			},
			"project":  pschema.StringAttribute{Optional: true, Description: "Alias for resource_pool. Configure only one."},
			"cloud_id": pschema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Default cloud ID for network lookup, catalog options and group-scoped discovery."},
			"resource_pool": pschema.StringAttribute{
				Optional:    true,
				Description: "Default resource pool name/code used by instances that omit `resource_pool`. May also be set with MTN_CLOUD_RESOURCE_POOL.",
			},
			"availability_zone": pschema.StringAttribute{
				Optional:    true,
				Description: "Default availability zone used by instances that omit `availability_zone`. May also be set with MTN_CLOUD_AVAILABILITY_ZONE.",
			},
			"default_labels": pschema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Labels added to every resource that supports labels. Merged (union) with resource-level `labels`.",
			},
			"default_tags": pschema.MapAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Tags applied to every resource that supports tags. Resource-level `tags` override these per key.",
			},
		},
	}
}

func (p *mtnCloudProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	url := valueOrEnv(config.URL, "MTN_CLOUD_URL", client.DefaultURL)
	tokenFile := valueOrEnv(config.TokenFile, "MTN_CLOUD_TOKEN_FILE", "")
	token := valueOrEnv(config.Token, "MTN_CLOUD_TOKEN", "")
	username := valueOrEnv(config.Username, "MTN_CLOUD_USERNAME", "")
	password := valueOrEnv(config.Password, "MTN_CLOUD_PASSWORD", "")
	timeoutSeconds := int64OrEnv(config.Timeout, "MTN_CLOUD_TIMEOUT", 30)
	insecure := boolValue(config.Insecure, false)
	if strings.EqualFold(os.Getenv("MTN_CLOUD_VERIFY_SSL"), "false") {
		insecure = true
	}

	if token != "" && tokenFile != "" || (token != "" || tokenFile != "") && (username != "" || password != "") {
		resp.Diagnostics.AddAttributeError(
			path.Root("token"),
			"Conflicting Authentication Configuration",
			"Choose one authentication method from token, token_file or username/password.",
		)
	}
	if token == "" && tokenFile == "" && (username == "" || password == "") {
		resp.Diagnostics.AddError(
			"Missing Authentication Configuration",
			"Provide token, token_file or username/password, either in the provider block or via MTN_CLOUD_* environment variables.",
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	apiClient, err := client.New(client.Config{
		URL:       url,
		Token:     token,
		TokenFile: tokenFile,
		Username:  username,
		Password:  password,
		Timeout:   time.Duration(timeoutSeconds) * time.Second,
		Insecure:  insecure,
	})
	if err != nil {
		resp.Diagnostics.AddError("MTN Cloud Client Configuration Failed", err.Error())
		return
	}

	if !config.Project.IsNull() && !config.ResourcePool.IsNull() {
		resp.Diagnostics.AddError("Conflicting project defaults", "Use project or resource_pool.")
		return
	}
	data := &mtnCloudProviderData{CloudID: config.CloudID.ValueInt64(),
		Client:           apiClient,
		Group:            valueOrEnv(config.Group, "MTN_CLOUD_GROUP", ""),
		ResourcePool:     firstNonEmpty(config.Project.ValueString(), valueOrEnv(config.ResourcePool, "MTN_CLOUD_RESOURCE_POOL", "")),
		AvailabilityZone: valueOrEnv(config.AvailabilityZone, "MTN_CLOUD_AVAILABILITY_ZONE", ""),
		DefaultLabels:    stringList(ctx, config.DefaultLabels),
		DefaultTags:      stringMap(ctx, config.DefaultTags),
	}
	resp.DataSourceData = data
	resp.ResourceData = data
	resp.ActionData = data
}

func (p *mtnCloudProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource { return &sslCertificate{} },
		func() resource.Resource { return &publicBinding{} },
		NewInstanceResource,
		NewInstanceSettingsResource,
		NewNetworkResource,
		NewLoadBalancerResource,
		NewLoadBalancerPoolResource,
		NewLoadBalancerListenerResource,
		NewLoadBalancerMemberResource,
		NewLBPolicy,
		NewLBGroup,
		NewLoadBalancerHealthMonitorResource,
		NewRouterResource,
		NewNetworkPeeringResource,
		NewBoostCacheOrderResource,
		NewMySQLOrderResource,
		NewMongoOrderResource,
		NewManagedDatabaseOrderResource,
		NewPostgreSQLOrderResource,
		NewMariaDBOrderResource,
		NewSecurityGroupResource,
		NewSecurityGroupRuleResource,
		NewStorageBucketResource,
		NewArchiveBucketResource,
		NewKeyPairResource,
		NewCypherSecretResource,
		NewEnvironmentResource,
		NewWikiPageResource,
		NewCredentialResource,
		NewNetworkDomainResource,
		NewIPPoolResource,
		NewScaleThresholdResource,
		NewBudgetResource,
		NewTaskResource,
		NewWorkflowResource,
		NewExecuteScheduleResource,
		NewPowerScheduleResource,
		NewBackupJobResource,
		NewSnapshotResource,
		NewVolumeResource,
		NewAttachmentResource,
		NewInstancePowerScheduleResource,
		NewJobResource,
		NewRoleResource,
		NewUserResource,
		NewUserGroupResource,
		NewContactResource,
		NewMonitoringCheckResource,
		NewMonitoringGroupResource,
		NewMonitoringAlertResource,
	}
}

func (p *mtnCloudProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		func() datasource.DataSource { return &publicPools{} },
		reference("ssl_certificate"),
		reference("ssl_certificates"),
		NewGroupDataSource,
		reference("groups"),
		reference("security_groups"),
		reference("network_subnet"),
		reference("network_subnets"),
		reference("floating_ips"),
		reference("virtual_images"),
		reference("datastores"),
		reference("storage_volumes"),
		reference("storage_volume"),
		reference("storage_servers"),
		reference("backup_jobs"),
		reference("backups"),
		reference("backup_types"),
		reference("backup_results"),
		reference("backup_restores"),
		reference("instance_snapshots"),
		reference("storage_volume_type"),
		reference("storage_volume_types"),
		reference("load_balancers"),
		reference("load_balancer"),
		reference("key_pairs"),
		reference("users"),
		reference("workflows"),
		reference("tasks"),
		NewCatalogItemsDataSource,
		NewCatalogItemDataSource,
		NewCatalogOptionsDataSource,
		NewCatalogOrdersDataSource,
		NewCatalogOrderDataSource,
		NewAppsDataSource,
		NewAppDataSource,
		NewProjectDataSource,
		NewProjectsDataSource,
		NewPlansDataSource,
		NewInstanceDataSource,
		NewInstancesDataSource,
		NewNetworksDataSource,
		NewRoutersDataSource,
		NewInstanceTypeDataSource,
		NewNetworkDataSource,
		NewNetworkPeeringDataSource,
		NewExternalNetworkDataSource,
		NewExternalNetworksDataSource,
		NewResourcePoolDataSource,
		NewSecurityGroupDataSource,
		NewServicePlanDataSource,
		NewVirtualImageDataSource,
		NewKeyPairDataSource,
		NewCypherSecretDataSource,
		NewEnvironmentDataSource,
		NewWikiPageDataSource,
		NewCredentialDataSource,
		NewNetworkDomainDataSource,
		NewIPPoolDataSource,
		NewScaleThresholdDataSource,
		NewBudgetDataSource,
		NewTaskDataSource,
		NewWorkflowDataSource,
		NewExecuteScheduleDataSource,
		NewJobDataSource,
		NewRoleDataSource,
		NewUserDataSource,
		NewUserGroupDataSource,
		NewContactDataSource,
		NewMonitoringCheckDataSource,
		NewMonitoringGroupDataSource,
		NewMonitoringAlertDataSource,
	}
}

// Provider configuration helpers (configuredProvider, valueOrEnv, …), the
// resource/data-source Configure mixins, the framework<->Go conversion helpers,
// and the standardized diagnostics live in configure.go, conversions.go, and
// diagnostics.go respectively.
