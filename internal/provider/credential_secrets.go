package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func writeOnlySecret(name string) rschema.StringAttribute {
	return rschema.StringAttribute{
		Optional: true, Sensitive: true, WriteOnly: true,
		Description: "Write-only alternative to `" + name + "` for the same credential types. Requires `" + name + "_wo_version`. Omit all legacy secrets.",
	}
}

func secretVersion(name string) rschema.Int64Attribute {
	return rschema.Int64Attribute{
		Optional: true, Description: "Positive, non-secret version for `" + name + "_wo`. Increase to send a new value to the credential store.",
	}
}

func (m credentialResourceModel) hasLegacySecret() bool {
	return !m.Password.IsNull() || !m.APIKey.IsNull() || !m.ClientSecret.IsNull() || !m.SecretKey.IsNull()
}

func (m credentialResourceModel) secretVersion() types.Int64 {
	for _, v := range []types.Int64{m.PasswordWOVersion, m.APIKeyWOVersion, m.ClientSecretWOVersion, m.SecretKeyWOVersion} {
		if !v.IsNull() {
			return v
		}
	}
	return types.Int64Null()
}

func (m credentialResourceModel) validateSecrets(diags *diag.Diagnostics) {
	kind := m.Type.ValueString()
	for _, arg := range []struct {
		name    string
		value   types.String
		version types.Int64
		matches bool
	}{
		{"password_wo", m.PasswordWO, m.PasswordWOVersion, kind == "username-password" || kind == "username-password-keypair"},
		{"api_key_wo", m.APIKeyWO, m.APIKeyWOVersion, kind == "api-key" || kind == "username-api-key"},
		{"client_secret_wo", m.ClientSecretWO, m.ClientSecretWOVersion, kind == "client-id-secret"},
		{"secret_key_wo", m.SecretKeyWO, m.SecretKeyWOVersion, kind == "access-key-secret"},
	} {
		if arg.value.IsNull() && arg.version.IsNull() {
			continue
		}
		switch {
		case m.hasLegacySecret():
			diags.AddError("Conflicting credential secrets", "Remove password, api_key, client_secret and secret_key when using a write-only credential.")
			return
		case !m.Type.IsUnknown() && !arg.matches:
			diags.AddError("Invalid credential type", arg.name+" does not apply to this credential type.")
		case !arg.value.IsUnknown() && arg.value.ValueString() == "" || !arg.version.IsUnknown() && arg.version.ValueInt64() < 1:
			diags.AddError("Incomplete write-only credential", "Set a nonempty "+arg.name+" together with a positive "+arg.name+"_version.")
		}
	}
}

func (r *credentialResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config credentialResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if !resp.Diagnostics.HasError() {
		config.validateSecrets(&resp.Diagnostics)
	}
}

// MTN does not document that omitting the password on PUT preserves it.
// Refuse a metadata-only PUT instead of clearing or resending the secret.
func (m credentialResourceModel) validateAdvance(prior credentialResourceModel, diags *diag.Diagnostics) {
	previous := prior.secretVersion()
	if previous.IsNull() || !m.Type.Equal(prior.Type) {
		return
	}
	version := m.secretVersion()
	if version.IsUnknown() {
		return
	}
	if version.IsNull() || version.ValueInt64() <= previous.ValueInt64() {
		diags.AddError("Credential version must increase", "Keep the write-only argument and increase its version for every update, including metadata changes. The API does not guarantee that omitting a secret preserves it.")
	}
}

func (r *credentialResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() || req.Plan.Raw.Equal(req.State.Raw) {
		return
	}
	var plan, prior credentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if !resp.Diagnostics.HasError() {
		plan.validateAdvance(prior, &resp.Diagnostics)
	}
}

// Terraform intentionally nulls the write-only fields in plan and state.
// Only copy values from configuration into the short-lived request input.
func (r *credentialResource) writeInput(ctx context.Context, config tfsdk.Config, plan, prior credentialResourceModel, diags *diag.Diagnostics) (client.CredentialInput, bool) {
	input := r.input(plan)
	var cfg credentialResourceModel
	diags.Append(config.Get(ctx, &cfg)...)
	if diags.HasError() {
		return input, false
	}
	cfg.validateSecrets(diags)
	plan.validateAdvance(prior, diags)
	if diags.HasError() || plan.secretVersion().IsNull() && cfg.secretVersion().IsNull() {
		return input, false
	}
	if plan.hasLegacySecret() || plan.secretVersion().IsUnknown() || !plan.secretVersion().Equal(cfg.secretVersion()) || !plan.Type.Equal(cfg.Type) {
		diags.AddError("Unresolved credential version", "The credential type and version must match the approved plan.")
		return input, false
	}
	input.Password = cfg.PasswordWO.ValueString()
	input.APIKey = cfg.APIKeyWO.ValueString()
	input.ClientSecret = cfg.ClientSecretWO.ValueString()
	input.SecretKey = cfg.SecretKeyWO.ValueString()
	if input.Password == "" && input.APIKey == "" && input.ClientSecret == "" && input.SecretKey == "" {
		diags.AddError("Unresolved write-only secret", "The secret must be known and nonempty at apply.")
	}
	return input, true
}
