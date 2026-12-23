package provider

import (
	"context"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type mosObject struct{ provisioningBase }

type mosObjectModel struct {
	ID        types.String `tfsdk:"id"`
	Bucket    types.String `tfsdk:"bucket"`
	Key       types.String `tfsdk:"key"`
	Source    types.String `tfsdk:"source"`
	SHA256    types.String `tfsdk:"sha256"`
	ETag      types.String `tfsdk:"etag"`
	Exclusive types.Bool   `tfsdk:"exclusive_writer"`
	Owner     types.String `tfsdk:"owner_fingerprint"`
	Endpoint  types.String `tfsdk:"endpoint"`
}

var mosKey = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*(/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*)*$`)

func NewMOSObjectResource() resource.Resource { return &mosObject{} }

func (*mosObject) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mos_object"
}

func (*mosObject) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Manages one file up to 16 MiB in MOS. Refresh downloads the current object to verify its SHA-256. Reserve the key for this configuration. Conditional updates and deletes may be ignored by MOS. Destroy removes the current object and does not purge historical versions. Import with bucket/key and configure the matching file. " + mosSetup, Attributes: map[string]schema.Attribute{
		"id":                schema.StringAttribute{Computed: true, Description: "Bucket and object key separated by a slash."},
		"bucket":            mosNameAttr(),
		"key":               schema.StringAttribute{Required: true, Description: "Slash-separated ASCII object key. Use letters, numbers, hyphens, underscores and internal dots. Changing it requires replacement.", PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Validators: []validator.String{stringvalidator.LengthBetween(1, 1024), stringvalidator.RegexMatches(mosKey, "invalid MOS object key")}},
		"source":            schema.StringAttribute{Required: true, Description: "Local file path. Only the path and digest are stored, never file contents.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"sha256":            schema.StringAttribute{Required: true, Description: "Lowercase hex SHA-256 of source. Use filesha256() to track changes.", Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile("^[0-9a-f]{64}$"), "expected lowercase hexadecimal SHA-256")}},
		"etag":              schema.StringAttribute{Computed: true, Description: "Remote ETag used for conditional writes and deletion."},
		"exclusive_writer":  schema.BoolAttribute{Optional: true, Description: "Set true only for a key managed exclusively by this configuration. Apply separately before updating content or deleting. MOS may ignore If-Match."},
		"owner_fingerprint": schema.StringAttribute{Computed: true, Description: "SHA-256 fingerprint of the MOS owner. A changed owner blocks management."},
		"endpoint":          schema.StringAttribute{Computed: true, Description: "MOS HTTPS origin."},
	}}
}

func (*mosObject) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	b, k, _ := strings.Cut(req.ID, "/")
	if !mosName.MatchString(b) || !mosKey.MatchString(k) || len(k) > 1024 {
		resp.Diagnostics.AddError("Invalid MOS object ID", "Import with bucket/key.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("bucket"), b)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("key"), k)...)
}

func (r *mosObject) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &resp.Diagnostics) {
		return
	}
	r.write(ctx, req.Plan, mosObjectModel{}, &resp.State, &resp.Diagnostics)
}

func (r *mosObject) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var prior mosObjectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if prior.ETag.ValueString() == "" {
		resp.Diagnostics.AddError("Missing ETag", "Refresh before updating.")
		return
	}
	r.write(ctx, req.Plan, prior, &resp.State, &resp.Diagnostics)
}

func (r *mosObject) write(ctx context.Context, plan tfsdk.Plan, prior mosObjectModel, state *tfsdk.State, d *diag.Diagnostics) {
	var data mosObjectModel
	d.Append(plan.Get(ctx, &data)...)
	m := requireMOS(ctx, r.client, prior.Endpoint, prior.Owner, d)
	if m == nil {
		return
	}
	b, k := data.Bucket.ValueString(), data.Key.ValueString()
	if prior.ETag.ValueString() != "" && data.SHA256.ValueString() != prior.SHA256.ValueString() && (!prior.Exclusive.ValueBool() || !data.Exclusive.ValueBool()) {
		d.AddError("MOS object protected", "Apply exclusive_writer = true separately before updating a dedicated key.")
		return
	}
	tag, err := m.PutObject(ctx, b, k, data.Source.ValueString(), data.SHA256.ValueString(), prior.ETag.ValueString(), prior.SHA256.ValueString())
	if err != nil {
		opError(d, "Write", "MOS object", err)
		return
	}
	data.ID = types.StringValue(b + "/" + k)
	data.Owner = types.StringValue(m.Owner)
	data.Endpoint = types.StringValue(m.Endpoint)
	data.ETag = types.StringValue(tag)
	d.Append(state.Set(ctx, &data)...)
	remote, err := m.Object(ctx, b, k)
	if err != nil {
		opError(d, "Verify", "MOS object", err)
		return
	}
	if remote == nil || remote.SHA256 != data.SHA256.ValueString() {
		d.AddError("MOS object verification failed", "Refresh before retrying. The uploaded file is missing or has a different digest.")
		return
	}
	data.ETag = types.StringValue(remote.ETag)
	d.Append(state.Set(ctx, &data)...)
}

func (r *mosObject) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data mosObjectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	m := requireMOS(ctx, r.client, data.Endpoint, data.Owner, &resp.Diagnostics)
	if m == nil {
		return
	}
	b, k := data.Bucket.ValueString(), data.Key.ValueString()
	remote, err := m.Object(ctx, b, k)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "MOS object", err)
		return
	}
	if remote == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	if !data.ETag.IsNull() && (data.ETag.ValueString() != remote.ETag || data.SHA256.ValueString() != remote.SHA256) {
		resp.Diagnostics.AddError("MOS object changed outside Terraform", "Inspect and back up the remote content. To adopt the change, remove the old binding from state and import the verified bucket/key again.")
		return
	}
	data.ID = types.StringValue(b + "/" + k)
	data.Owner = types.StringValue(m.Owner)
	data.Endpoint = types.StringValue(m.Endpoint)
	data.ETag = types.StringValue(remote.ETag)
	data.SHA256 = types.StringValue(remote.SHA256)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *mosObject) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data mosObjectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	m := requireMOS(ctx, r.client, data.Endpoint, data.Owner, &resp.Diagnostics)
	if m == nil {
		return
	}
	if !data.Exclusive.ValueBool() || data.ETag.ValueString() == "" {
		resp.Diagnostics.AddError("MOS object protected", "Refresh and apply exclusive_writer = true separately before deleting a dedicated key.")
		return
	}
	if err := m.DeleteObject(ctx, data.Bucket.ValueString(), data.Key.ValueString(), data.ETag.ValueString(), data.SHA256.ValueString()); err != nil {
		opError(&resp.Diagnostics, "Delete", "MOS object", err)
	}
}
