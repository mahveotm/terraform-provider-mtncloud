package provider

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type mosBucket struct{ provisioningBase }

type mosBucketModel struct {
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	Owner    types.String `tfsdk:"owner_fingerprint"`
	Endpoint types.String `tfsdk:"endpoint"`
}

var mosName = regexp.MustCompile("^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$")

func mosNameAttr() schema.StringAttribute {
	return schema.StringAttribute{Required: true, Description: "MOS bucket name. Changing it requires replacement.", PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Validators: []validator.String{stringvalidator.RegexMatches(mosName, "use 3 to 63 lowercase letters, numbers or internal hyphens")}}
}

func requireMOS(ctx context.Context, c *client.Client, endpoint, owner types.String, d *diag.Diagnostics) *client.MOS {
	if d.HasError() {
		return nil
	}
	m, err := c.MOS(ctx)
	switch {
	case err != nil:
		opError(d, "Configure", "MOS", err)
	case m == nil:
		d.AddError("MOS credentials unavailable", mosSetup)
	case owner.ValueString() != "" && m.Owner != owner.ValueString():
		d.AddError("MOS owner changed", "Restore the original storage account before managing this resource.")
	case endpoint.ValueString() != "" && m.Endpoint != endpoint.ValueString():
		d.AddError("MOS endpoint changed", "Restore the endpoint recorded in state before managing this resource.")
	default:
		return m
	}
	return nil
}

func NewMOSBucketResource() resource.Resource { return &mosBucket{} }

func (*mosBucket) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mos_bucket"
}

func (*mosBucket) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Manages a bucket directly in MTN Object Storage without a console storage registration. Destroy requires an empty bucket. Import using its name. " + mosSetup, Attributes: map[string]schema.Attribute{
		"id":                schema.StringAttribute{Computed: true, Description: "Bucket name."},
		"name":              mosNameAttr(),
		"owner_fingerprint": schema.StringAttribute{Computed: true, Description: "SHA-256 fingerprint of the MOS owner. A changed owner blocks management."},
		"endpoint":          schema.StringAttribute{Computed: true, Description: "MOS HTTPS origin."},
	}}
}

func (*mosBucket) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !mosName.MatchString(req.ID) {
		resp.Diagnostics.AddError("Invalid bucket name", "Import with the bucket name.")
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
}

func (r *mosBucket) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &resp.Diagnostics) {
		return
	}
	var data mosBucketModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	m := requireMOS(ctx, r.client, data.Endpoint, data.Owner, &resp.Diagnostics)
	if m == nil {
		return
	}
	if err := m.CreateBucket(ctx, data.Name.ValueString()); err != nil {
		opError(&resp.Diagnostics, "Create", "MOS bucket", err)
		return
	}
	data.ID = data.Name
	data.Owner = types.StringValue(m.Owner)
	data.Endpoint = types.StringValue(m.Endpoint)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	if err := m.WaitBucket(ctx, data.Name.ValueString(), true); err != nil {
		opError(&resp.Diagnostics, "Verify", "MOS bucket", err)
	}
}

func (r *mosBucket) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data mosBucketModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	m := requireMOS(ctx, r.client, data.Endpoint, data.Owner, &resp.Diagnostics)
	if m == nil {
		return
	}
	exists, err := m.Bucket(ctx, data.Name.ValueString())
	if err != nil {
		opError(&resp.Diagnostics, "Read", "MOS bucket", err)
		return
	}
	if !exists {
		resp.State.RemoveResource(ctx)
		return
	}
	data.ID = data.Name
	data.Owner = types.StringValue(m.Owner)
	data.Endpoint = types.StringValue(m.Endpoint)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (*mosBucket) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Bucket update unsupported", "Bucket name changes require replacement.")
}

func (r *mosBucket) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data mosBucketModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	m := requireMOS(ctx, r.client, data.Endpoint, data.Owner, &resp.Diagnostics)
	if m == nil {
		return
	}
	if err := m.DeleteBucket(ctx, data.Name.ValueString()); err != nil {
		opError(&resp.Diagnostics, "Delete", "MOS bucket", err)
	}
}
