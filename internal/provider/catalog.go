package provider

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type catalogRow map[string]attr.Value
type catalogSchema map[string]schema.Attribute

func catalogText(desc string) schema.StringAttribute {
	return schema.StringAttribute{Computed: true, Description: desc}
}

func catalogNumber(desc string) schema.Int64Attribute {
	return schema.Int64Attribute{Computed: true, Description: desc}
}

func catalogBool(desc string) schema.BoolAttribute {
	return schema.BoolAttribute{Computed: true, Description: desc}
}

func catalogInput(desc string) schema.StringAttribute {
	return schema.StringAttribute{Optional: true, Description: desc}
}

func catalogList(fields catalogSchema, desc string) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{Computed: true, Description: desc, NestedObject: schema.NestedAttributeObject{Attributes: fields}}
}

func setCatalogList(ctx context.Context, resp *datasource.ReadResponse, key string, fields catalogSchema, rows []catalogRow) {
	ts := map[string]attr.Type{}
	for k, f := range fields {
		ts[k] = f.GetType()
	}
	vals := make([]attr.Value, 0, len(rows))
	for _, r := range rows {
		obj, d := types.ObjectValue(ts, r)
		resp.Diagnostics.Append(d...)
		vals = append(vals, obj)
	}
	list, d := types.ListValue(types.ObjectType{AttrTypes: ts}, vals)
	resp.Diagnostics.Append(d...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(key), list)...)
}

func catalogFilter(ctx context.Context, req datasource.ReadRequest, diags *diag.Diagnostics) *regexp.Regexp {
	var pattern types.String
	diags.Append(req.Config.GetAttribute(ctx, path.Root("name_regex"), &pattern)...)
	re, err := regexp.Compile(pattern.ValueString())
	if err != nil {
		diags.AddAttributeError(path.Root("name_regex"), "Invalid catalog name filter", err.Error())
	}
	return re
}

func catalogSelector(ctx context.Context, req datasource.ReadRequest, diags *diag.Diagnostics, prefix string, withCode bool) (int64, string, string) {
	var id types.Int64
	var name, code types.String
	diags.Append(req.Config.GetAttribute(ctx, path.Root(prefix+"id"), &id)...)
	diags.Append(req.Config.GetAttribute(ctx, path.Root(prefix+"name"), &name)...)
	choices := prefix + "id or " + prefix + "name"
	if withCode {
		diags.Append(req.Config.GetAttribute(ctx, path.Root(prefix+"code"), &code)...)
		choices = prefix + "id, " + prefix + "code or " + prefix + "name"
	}
	if (!id.IsNull() && id.ValueInt64() <= 0) ||
		(!name.IsNull() && name.ValueString() == "") ||
		(withCode && !code.IsNull() && code.ValueString() == "") {
		diags.AddError("Invalid catalog selector", "Use a positive ID or a non-empty string.")
	}
	count := 0
	for _, v := range []bool{!id.IsNull(), !name.IsNull(), withCode && !code.IsNull()} {
		if v {
			count++
		}
	}
	if count != 1 {
		diags.AddError("Invalid catalog selector", "Specify exactly one of "+choices+".")
	}
	return id.ValueInt64(), code.ValueString(), name.ValueString()
}
