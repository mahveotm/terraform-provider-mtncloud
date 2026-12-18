package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func lbNetwork() schema.Int64Attribute {
	return schema.Int64Attribute{Required: true, Description: "MTN network ID. Changing this replaces the object.", Validators: []validator.Int64{int64validator.AtLeast(1)}, PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}}
}
func lbFixed(desc string, choices ...string) schema.StringAttribute {
	var check validator.String = stringvalidator.LengthAtLeast(1)
	if len(choices) > 0 {
		check = stringvalidator.OneOf(choices...)
	}
	return schema.StringAttribute{Required: true, Description: desc + " Changing this replaces the object.", Validators: []validator.String{check}, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}}
}
func lbPort() schema.Int64Attribute {
	return schema.Int64Attribute{Required: true, Description: "Transport port, 1–65535. Changing this replaces the object.", Validators: []validator.Int64{int64validator.Between(1, 65535)}, PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}}
}

func importLB(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse, keys ...string) {
	parts := strings.Split(req.ID, "/")
	n, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || n <= 0 || len(parts) != len(keys)+1 || strings.HasSuffix(req.ID, "/") || strings.Contains(req.ID, "//") {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected network_id/%s", strings.Join(keys, "/")))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("network_id"), types.Int64Value(n))...)
	for i, key := range keys {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(key), types.StringValue(parts[i+1]))...)
	}
}
