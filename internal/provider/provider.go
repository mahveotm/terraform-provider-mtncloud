package provider

import (
	"context"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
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
	MonthlySpendingLimit        types.Object `tfsdk:"monthly_spending_limit"`
	RequireVerifiedCatalogPrice types.Bool   `tfsdk:"require_verified_catalog_price"`

	CloudID               types.Int64  `tfsdk:"cloud_id"`
	Project               types.String `tfsdk:"project"`
	URL                   types.String `tfsdk:"url"`
	TokenFile             types.String `tfsdk:"token_file"`
	Token                 types.String `tfsdk:"token"`
	Username              types.String `tfsdk:"username"`
	Password              types.String `tfsdk:"password"`
	Timeout               types.Int64  `tfsdk:"timeout"`
	Insecure              types.Bool   `tfsdk:"insecure"`
	ExpectedTenantID      types.Int64  `tfsdk:"expected_tenant_id"`
	AllowedPrincipalIDs   types.List   `tfsdk:"allowed_principal_ids"`
	PlacementPolicyFile   types.String `tfsdk:"placement_policy_file"`
	PlacementPolicySHA256 types.String `tfsdk:"placement_policy_sha256"`
	Group                 types.String `tfsdk:"group"`
	ResourcePool          types.String `tfsdk:"resource_pool"`
	AvailabilityZone      types.String `tfsdk:"availability_zone"`
	DefaultLabels         types.List   `tfsdk:"default_labels"`
	DefaultTags           types.Map    `tfsdk:"default_tags"`
}

// mtnCloudProviderData is shared with every resource and data source. It carries
// the API client plus provider-level defaults that resources inherit when their
// own attribute is unset (resource values always win).
type mtnCloudProviderData struct {
	spending                    *spendingLimit
	RequireVerifiedCatalogPrice bool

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
		Description: "Manage MTN Cloud infrastructure and inspect existing services. " +
			"Configure one authentication method using provider arguments or environment variables.",
		Attributes: map[string]pschema.Attribute{
			"monthly_spending_limit": pschema.SingleNestedAttribute{
				Optional:    true,
				Description: "Block covered creates when account charges for the current UTC month reach the threshold or cannot be verified. Requires `expected_tenant_id` or a placement policy. Estimates can lag and concurrent creates can exceed the limit. See [billing and spending controls](guides/billing.md).",
				Attributes: map[string]pschema.Attribute{
					"currency": pschema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.RegexMatches(limitCurrency, "must be a three-letter uppercase currency code")}, Description: "Three-letter uppercase currency of the account invoice, for example NGN. No conversion is performed."},
					"amount":   pschema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.RegexMatches(limitAmount, "must be a nonnegative decimal string with up to 18 whole and six fractional digits")}, Description: "Nonnegative decimal string with up to 18 whole and six fractional digits. Omit leading zeros. Zero blocks all covered creates."},
				},
			},
			"require_verified_catalog_price": pschema.BoolAttribute{
				Optional:    true,
				Description: "Block new `*_order` resources unless the provider can verify the order price. No supported quote is currently available, so true blocks all such purchases. Defaults to false. Existing receipts, discovery and other resource types are unaffected.",
			},
			"url": pschema.StringAttribute{
				Optional:    true,
				Description: "Final console URL without `/api`. Defaults to `" + client.DefaultURL + "`. Environment variable `MTN_CLOUD_URL`.",
			},
			"token_file": pschema.StringAttribute{Optional: true, Description: "Path to a regular file (at most 64 KiB) containing one token without the `Bearer` prefix. For retryable requests, a 401 triggers one reread. Environment variable `MTN_CLOUD_TOKEN_FILE`."},
			"token": pschema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "API token without the `Bearer` prefix. Environment variable `MTN_CLOUD_TOKEN`.",
			},
			"username": pschema.StringAttribute{
				Optional:    true,
				Description: "Username for password authentication. Requires `password`. Environment variable `MTN_CLOUD_USERNAME`.",
			},
			"password": pschema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Password for `username`. Environment variable `MTN_CLOUD_PASSWORD`.",
			},
			"timeout": pschema.Int64Attribute{
				Optional:    true,
				Description: "Timeout for one HTTP request in seconds (minimum 1, default 30). Environment variable `MTN_CLOUD_TIMEOUT`.",
				Validators:  []validator.Int64{int64validator.AtLeast(1)},
			},
			"insecure": pschema.BoolAttribute{
				Optional:    true,
				Description: "Disable TLS certificate verification. Defaults to false. Setting `MTN_CLOUD_VERIFY_SSL=false` disables verification even when `insecure` is false.",
			},
			"expected_tenant_id": pschema.Int64Attribute{
				Optional:    true,
				Description: "Require this tenant account ID on initial authentication and every token renewal. Must match the placement policy tenant when both are set. Requires verified HTTPS.",
				Validators:  []validator.Int64{int64validator.AtLeast(1)},
			},
			"allowed_principal_ids": pschema.ListAttribute{
				Optional:    true,
				ElementType: types.Int64Type,
				Description: "Allow only these MTN user IDs on initial authentication and every token renewal. Supply a nonempty list of unique positive IDs. Requires verified HTTPS.",
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1), listvalidator.NoNullValues(), listvalidator.UniqueValues(),
					listvalidator.ValueInt64sAre(int64validator.AtLeast(1)),
				},
			},
			"placement_policy_file": pschema.StringAttribute{
				Optional:    true,
				Description: "Path to the approved JSON placement policy on the Terraform runner. Restricts the console, tenant and permitted placements. Requires verified HTTPS and placement_policy_sha256.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1), stringvalidator.AlsoRequires(path.MatchRoot("placement_policy_sha256")),
				},
			},
			"placement_policy_sha256": pschema.StringAttribute{
				Optional:    true,
				Description: "Trusted SHA-256 digest of the exact placement policy file bytes, as 64 hexadecimal characters. Supply this independently of the file.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile("^[0-9a-fA-F]{64}$"), "must be a 64-character hexadecimal SHA-256 digest"),
					stringvalidator.AlsoRequires(path.MatchRoot("placement_policy_file")),
				},
			},
			"group": pschema.StringAttribute{
				Optional:    true,
				Description: "Default group (site) name for resources and lookups that inherit it. Environment variable `MTN_CLOUD_GROUP`.",
			},
			"project":  pschema.StringAttribute{Optional: true, Description: "Alias for `resource_pool`. Configure only one of these arguments."},
			"cloud_id": pschema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Default cloud ID for network lookups, catalog options and supported inventory filters. Does not select the cloud for VM or network creation."},
			"resource_pool": pschema.StringAttribute{
				Optional:    true,
				Description: "Default project name or code for resources and lookups that inherit it. Set `group` as well for security group placement. Environment variable `MTN_CLOUD_RESOURCE_POOL`.",
			},
			"availability_zone": pschema.StringAttribute{
				Optional:    true,
				Description: "Default VM availability zone. Environment variable `MTN_CLOUD_AVAILABILITY_ZONE`.",
			},
			"default_labels": pschema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Labels merged with `labels` on instances, networks, tasks, workflows and jobs. Duplicate labels are removed.",
			},
			"default_tags": pschema.MapAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Default VM tags. Instance `tags` override matching keys.",
			},
		},
	}
}

// Guarded configurations must never fall back to environment credentials or
// placement defaults because Terraform has not resolved a value yet.
func (m providerModel) configureGuards(ctx context.Context, cfg *client.Config) diag.Diagnostics {
	var diags diag.Diagnostics
	if m.ExpectedTenantID.IsUnknown() || m.AllowedPrincipalIDs.IsUnknown() ||
		m.PlacementPolicyFile.IsUnknown() || m.PlacementPolicySHA256.IsUnknown() ||
		m.URL.IsUnknown() || m.Insecure.IsUnknown() || m.TokenFile.IsUnknown() ||
		m.Token.IsUnknown() || m.Username.IsUnknown() || m.Password.IsUnknown() ||
		m.Project.IsUnknown() || m.CloudID.IsUnknown() || m.Group.IsUnknown() || m.ResourcePool.IsUnknown() || m.AvailabilityZone.IsUnknown() {
		diags.AddError("Unknown MTN Cloud Guard Configuration", "Resolve authentication, console, placement defaults and policy inputs before configuring a guarded provider.")
		return diags
	}
	if !m.ExpectedTenantID.IsNull() {
		cfg.ExpectedTenantID = m.ExpectedTenantID.ValueInt64()
		if cfg.ExpectedTenantID <= 0 {
			diags.AddAttributeError(path.Root("expected_tenant_id"), "Invalid Tenant ID", "Provide a positive tenant ID.")
		}
	}
	if !m.AllowedPrincipalIDs.IsNull() {
		diags.Append(m.AllowedPrincipalIDs.ElementsAs(ctx, &cfg.AllowedPrincipalIDs, false)...)
		if !diags.HasError() && len(cfg.AllowedPrincipalIDs) == 0 {
			diags.AddAttributeError(path.Root("allowed_principal_ids"), "Empty Principal List", "Specify at least one permitted MTN user ID.")
		}
	}
	if !diags.HasError() && (!m.PlacementPolicyFile.IsNull() || !m.PlacementPolicySHA256.IsNull()) {
		file, digest := m.PlacementPolicyFile.ValueString(), m.PlacementPolicySHA256.ValueString()
		if file == "" || digest == "" {
			diags.AddError("Incomplete Placement Policy", "Provide both placement_policy_file and placement_policy_sha256.")
			return diags
		}
		policy, err := client.LoadPlacementPolicy(file, digest)
		if err != nil {
			diags.AddError("Invalid Placement Policy", err.Error())
			return diags
		}
		cfg.PlacementPolicy = policy
	}
	return diags
}

func (p *mtnCloudProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if config.RequireVerifiedCatalogPrice.IsUnknown() {
		resp.Diagnostics.AddError("Unknown catalog price requirement", "Resolve require_verified_catalog_price before configuring the provider.")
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
			"Use only one of token, token_file or username with password. Clear credentials for other methods from both the provider block and the MTN_CLOUD_* environment variables.",
		)
	}
	if token == "" && tokenFile == "" && (username == "" || password == "") {
		resp.Diagnostics.AddError(
			"Missing Authentication Configuration",
			"Set MTN_CLOUD_TOKEN_FILE, MTN_CLOUD_TOKEN or both MTN_CLOUD_USERNAME and MTN_CLOUD_PASSWORD. You can also set the corresponding provider arguments.",
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	if !config.Project.IsNull() && !config.ResourcePool.IsNull() {
		resp.Diagnostics.AddError("Conflicting project defaults", "Set only one of project and resource_pool. Both select the default project.")
		return
	}
	cfg := client.Config{
		URL:       url,
		Token:     token,
		TokenFile: tokenFile,
		Username:  username,
		Password:  password,
		Timeout:   time.Duration(timeoutSeconds) * time.Second,
		Insecure:  insecure,
	}
	guarded := !config.ExpectedTenantID.IsNull() || !config.AllowedPrincipalIDs.IsNull() ||
		!config.PlacementPolicyFile.IsNull() || !config.PlacementPolicySHA256.IsNull()
	if guarded {
		resp.Diagnostics.Append(config.configureGuards(ctx, &cfg)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	tenant := cfg.ExpectedTenantID
	if cfg.PlacementPolicy != nil {
		tenant = cfg.PlacementPolicy.TenantID
	}
	spending, err := parseSpendingLimit(config.MonthlySpendingLimit, tenant)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("monthly_spending_limit"), "Invalid monthly spending limit", err.Error())
		return
	}
	apiClient, err := client.New(cfg)
	if err != nil {
		resp.Diagnostics.AddError("MTN Cloud Client Configuration Failed", err.Error())
		return
	}
	if guarded {
		if err := apiClient.VerifyIdentity(ctx); err != nil {
			resp.Diagnostics.AddError("MTN Cloud Identity Verification Failed", err.Error())
			return
		}
	}

	data := &mtnCloudProviderData{
		spending:                    spending,
		RequireVerifiedCatalogPrice: config.RequireVerifiedCatalogPrice.ValueBool(),

		CloudID:          config.CloudID.ValueInt64(),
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
	resp.EphemeralResourceData = data
}

func (p *mtnCloudProvider) EphemeralResources(_ context.Context) []func() ephemeral.EphemeralResource {
	return []func() ephemeral.EphemeralResource{NewCypherSecretEphemeralResource, func() ephemeral.EphemeralResource { return &kubeConfig{} }}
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
		NewRabbitMQOrderResource,
		NewKafkaOrderResource,
		NewPostgreSQLOrderResource,
		NewMariaDBOrderResource,
		NewSecurityGroupResource,
		NewSecurityGroupRuleResource,
		NewStorageBucketResource,
		NewMOSBucketResource,
		NewMOSObjectResource,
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
		NewKubeResource,
		NewContainerEngineOrderResource,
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
		newClusterSource,
		reference("kubernetes_clusters"),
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
		NewDatabaseServiceDataSource,
		NewAppDataSource,
		NewProjectDataSource,
		NewProjectsDataSource,
		NewPlacementReviewDataSource,
		NewInstanceExposureDataSource,
		NewRecoveryReadinessDataSource,
		NewAccessReviewDataSource,
		NewPrivilegedActivityDataSource,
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
		NewMOSAccessDataSource,
		NewEnvironmentDataSource,
		NewWikiPageDataSource,
		NewCredentialDataSource,
		NewNetworkDomainDataSource,
		NewIPPoolDataSource,
		NewScaleThresholdDataSource,
		NewBillingSummaryDataSource,
		NewInvoicesDataSource,
		NewResourceCostsDataSource,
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
