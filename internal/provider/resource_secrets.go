package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const secretGuidance = " Terraform stores legacy sensitive arguments in state. With Terraform 1.11 or later, pass ephemeral variables to write-only arguments to keep secrets out of saved plans and state. Rotate previously stored secrets and protect historical copies."

func immutableVersion(name string) rschema.Int64Attribute {
	v := secretVersion(name)
	v.PlanModifiers = []planmodifier.Int64{int64planmodifier.RequiresReplace()}
	v.Description = "Positive version for `" + name + "_wo`. Changing the version replaces the key pair."
	return v
}

type secretField struct {
	name     string
	required bool
}

type secretFields []secretField

// Validate both at planning and when Terraform resolves ephemeral values at apply.
// Write directly to short-lived client inputs, never to a state model.
func (fields secretFields) resolve(ctx context.Context, cfg tfsdk.Config, plan *tfsdk.Plan, prior *tfsdk.State, diags *diag.Diagnostics, targets map[string]*string) bool {
	transient := false
	for _, field := range fields {
		name := field.name
		wo := path.Root(name + "_wo")
		ver := path.Root(name + "_wo_version")
		var legacy, value types.String
		var version, previous types.Int64
		diags.Append(cfg.GetAttribute(ctx, path.Root(name), &legacy)...)
		diags.Append(cfg.GetAttribute(ctx, wo, &value)...)
		diags.Append(cfg.GetAttribute(ctx, ver, &version)...)
		if prior != nil && !prior.Raw.IsNull() {
			diags.Append(prior.GetAttribute(ctx, ver, &previous)...)
		}
		if diags.HasError() {
			return transient
		}
		if !previous.IsNull() && !version.IsUnknown() && version.ValueInt64() <= previous.ValueInt64() {
			diags.AddAttributeError(ver, "Secret version must increase", "Keep "+name+"_wo and increase its version on every update, including metadata changes. The API may require all secrets on update.")
			continue
		}
		if plan != nil {
			var approved types.Int64
			diags.Append(plan.GetAttribute(ctx, ver, &approved)...)
			if version.IsUnknown() || !version.Equal(approved) || value.IsUnknown() || targets[name] == nil {
				diags.AddAttributeError(wo, "Unresolved write-only secret", "The secret must be known at apply and its version must match the approved plan.")
				continue
			}
		}
		if value.IsNull() && version.IsNull() {
			if field.required && legacy.IsNull() {
				diags.AddAttributeError(path.Root(name), "Missing required secret", "Set either "+name+" or "+name+"_wo and its version.")
			}
			continue
		}
		transient = true
		switch {
		case !legacy.IsNull():
			diags.AddAttributeError(wo, "Conflicting secrets", "Remove "+name+" when using "+name+"_wo.")
		case !value.IsUnknown() && value.ValueString() == "" || !version.IsUnknown() && version.ValueInt64() < 1:
			diags.AddAttributeError(wo, "Incomplete write-only secret", "Supply nonempty "+name+"_wo and a positive "+name+"_wo_version.")
		case plan != nil:
			*targets[name] = value.ValueString()

		}
	}
	return transient
}

func (fields secretFields) checkUpdate(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() || req.Plan.Raw.Equal(req.State.Raw) || len(resp.RequiresReplace) > 0 {
		return
	}
	fields.resolve(ctx, req.Config, nil, &req.State, &resp.Diagnostics, nil)
}

// MTN errors can contain arbitrary request values.
func secretWriteError(diags *diag.Diagnostics, transient bool, operation, kind string, err error) {
	if transient {
		diags.AddError(operation+" "+kind+" failed", "MTN Cloud did not confirm the write. Check the object in MTN before retrying. Response details omitted to protect write-only values.")
		return
	}
	opError(diags, operation, kind, err)
}
