package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var _ ephemeral.EphemeralResourceWithConfigure = &cypherSecretEphemeralResource{}
var _ ephemeral.EphemeralResourceWithValidateConfig = &cypherSecretEphemeralResource{}

type cypherSecretEphemeralResource struct {
	client *client.Client
}

func NewCypherSecretEphemeralResource() ephemeral.EphemeralResource {
	return &cypherSecretEphemeralResource{}
}

func (r *cypherSecretEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cypher_secret"
}

func (r *cypherSecretEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads an existing nonempty string from the Cypher `secret/` mount for this operation only. Terraform 1.10+ omits ephemeral results from plans and state. Use Terraform 1.11+ to pass the value to a write-only argument.",
		Attributes: map[string]schema.Attribute{
			"key":   schema.StringAttribute{Required: true, Description: "Relative key below `secret/`, without the mount prefix, escapes or traversal segments. Use a non-secret key name."},
			"value": schema.StringAttribute{Computed: true, Sensitive: true, Description: "Decrypted string for use in an ephemeral context."},
		},
	}
}

func (r *cypherSecretEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	var ok bool
	r.client, ok = configuredClient(req.ProviderData)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Provider Data", "Expected a configured MTN Cloud client.")
	}
}

func (r *cypherSecretEphemeralResource) ValidateConfig(ctx context.Context, req ephemeral.ValidateConfigRequest, resp *ephemeral.ValidateConfigResponse) {
	var key types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("key"), &key)...)
	if resp.Diagnostics.HasError() || key.IsUnknown() {
		return
	}
	if err := client.ValidateSecretKey(key.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("key"), "Invalid Cypher secret key", err.Error())
	}
}

func (r *cypherSecretEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var key string
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("key"), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := client.ValidateSecretKey(key); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("key"), "Invalid Cypher secret key", err.Error())
		return
	}
	result, err := r.client.GetCypher(ctx, key)
	// Errors can carry URLs or the decrypted response. Never include either
	// in diagnostics, and never accept material returned for a different key.
	if err != nil || result.Cypher.ID <= 0 || result.Cypher.ItemKey != "secret/"+key || result.Value == "" {
		resp.Diagnostics.AddError("Cannot open Cypher secret", "Check the provider identity, key and read permission. The response must identify the requested secret and contain a nonempty string.")
		return
	}
	resp.Diagnostics.Append(resp.Result.SetAttribute(ctx, path.Root("value"), types.StringValue(result.Value))...)
}
