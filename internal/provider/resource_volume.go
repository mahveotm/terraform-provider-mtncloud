package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type volumeResource struct{ provisioningBase }
type blockVolumeModel struct {
	ID        types.String `tfsdk:"id"`
	UUID      types.String `tfsdk:"uuid"`
	Name      types.String `tfsdk:"name"`
	Type      types.String `tfsdk:"type_code"`
	Server    types.Int64  `tfsdk:"storage_server_id"`
	Group     types.Int64  `tfsdk:"storage_group_id"`
	Size      types.Int64  `tfsdk:"size_gib"`
	Delete    types.Int64  `tfsdk:"delete_volume_id"`
	Status    types.String `tfsdk:"status"`
	Encrypted types.Bool   `tfsdk:"encrypted"`
}

func NewVolumeResource() resource.Resource { return &volumeResource{} }

func (*volumeResource) Metadata(_ context.Context, q resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_volume"
}

func fixedPositiveID(desc string) schema.Int64Attribute {
	a := lbNetwork()
	a.Description = desc + " Use a separate resource to change this ID."
	return a
}

func (*volumeResource) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	fixed := func(desc string) schema.StringAttribute {
		a := lbFixed(desc)
		a.Description = desc + " Create a separate volume to change this value."
		return a
	}
	group := fixedPositiveID("Storage group ID when required by the server.")
	group.Required = false
	group.Optional = true
	o.Schema = schema.Schema{Description: "Manages independent block storage on eligible storage servers. This preview resource requires a detached, resizable volume for expansion. Use the instance configuration for VM data disks. Destroy is blocked until the exact volume ID has been applied separately. Back up the disk first.", Attributes: map[string]schema.Attribute{
		"id": computedIDAttribute("Volume ID."), "name": fixed("Unique volume name."), "type_code": fixed("Enabled block volume type code."),
		"storage_server_id": fixedPositiveID("Eligible storage server ID."), "storage_group_id": group,
		"size_gib":         schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.Between(1, (1<<33)-1)}, Description: "Size in whole GiB. Shrink is prohibited."},
		"delete_volume_id": schema.Int64Attribute{Optional: true, Description: "Apply the existing numeric volume ID separately to authorize permanent deletion on destroy. Omit during creation."},
		"uuid":             schema.StringAttribute{Computed: true, Description: "Pinned MTN volume UUID."}, "status": schema.StringAttribute{Computed: true, Description: "Observed status."}, "encrypted": schema.BoolAttribute{Computed: true, Description: "Reported encryption state when known."},
	}}
}

func (m blockVolumeModel) input() client.BlockVolume {
	id, _ := strconv.ParseInt(m.ID.ValueString(), 10, 64)
	return client.BlockVolume{ID: id, UUID: m.UUID.ValueString(), Name: m.Name.ValueString(), Type: client.ObjectRef{Code: m.Type.ValueString()}, MaxStorage: m.Size.ValueInt64() * client.GiB, StorageServer: client.ObjectRef{ID: m.Server.ValueInt64()}, StorageGroup: client.ObjectRef{ID: m.Group.ValueInt64()}}
}

func (m *blockVolumeModel) set(v *client.BlockVolume) {
	m.ID = types.StringValue(strconv.FormatInt(v.ID, 10))
	m.UUID = types.StringValue(v.UUID)
	m.Name = types.StringValue(v.Name)
	m.Type = types.StringValue(v.Type.Code)
	m.Size = types.Int64Value(v.MaxStorage / client.GiB)
	m.Server = types.Int64Value(v.StorageServer.ID)
	m.Group = int64ValueOrNull(v.StorageGroup.ID)
	m.Status = types.StringValue(v.Status)
	m.Encrypted = maybeBool(v.IsEncrypted)
}

func (r *volumeResource) ModifyPlan(ctx context.Context, q resource.ModifyPlanRequest, o *resource.ModifyPlanResponse) {
	if r.checkSpendingPlan(ctx, q, o) {
		return
	}
	if q.Plan.Raw.IsNull() {
		return
	}
	var m, old blockVolumeModel
	o.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if !q.State.Raw.IsNull() {
		o.Diagnostics.Append(q.State.Get(ctx, &old)...)
	}
	if o.Diagnostics.HasError() {
		return
	}
	if !q.State.Raw.IsNull() && (!m.Name.Equal(old.Name) || !m.Type.Equal(old.Type) || !m.Group.Equal(old.Group) || !m.Server.Equal(old.Server)) {
		o.Diagnostics.AddError("Automatic volume replacement refused", "Create a separate volume, migrate and verify data, then retire the original disk explicitly.")
		return
	}
	if !m.Delete.IsNull() && (q.State.Raw.IsNull() || m.Delete.IsUnknown() || m.Delete.ValueInt64() != old.input().ID || !m.Size.Equal(old.Size)) {
		o.Diagnostics.AddError("Invalid deletion confirmation", "Apply delete_volume_id only to an existing volume with the matching ID.")
		return
	}
	if !q.State.Raw.IsNull() && !m.Size.IsUnknown() && m.Size.ValueInt64() < old.Size.ValueInt64() {
		o.Diagnostics.AddError("Volume shrink refused", "Choose the current size or a larger value.")
		return
	}
	if q.State.Raw.IsNull() && r.client != nil && !m.Server.IsUnknown() && !m.Type.IsUnknown() {
		if e := r.client.CanCreateVolume(ctx, m.Server.ValueInt64(), m.Type.ValueString()); e != nil {
			opError(&o.Diagnostics, "Check", "volume placement", e)
		}
	}
}

func (r *volumeResource) Create(ctx context.Context, q resource.CreateRequest, o *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &o.Diagnostics) {
		return
	}
	var m blockVolumeModel
	o.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	if !m.Delete.IsNull() {
		o.Diagnostics.AddError("Delete permission denied", "Omit delete_volume_id on creation.")
		return
	}
	v, e := r.client.CreateVolume(ctx, m.input())
	if e != nil {
		opError(&o.Diagnostics, "Create", "volume", e)
		if v == nil {
			return
		}
	}
	m.set(v)
	o.Diagnostics.Append(o.State.Set(ctx, &m)...)
}

func (r *volumeResource) Read(ctx context.Context, q resource.ReadRequest, o *resource.ReadResponse) {
	var m blockVolumeModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	id, ok := parseID(m.ID, "volume", &o.Diagnostics)
	if !ok || o.Diagnostics.HasError() {
		return
	}
	v, e := r.client.Volume(ctx, id)
	if handleReadError(ctx, e, "volume", &o.State, &o.Diagnostics) {
		return
	}
	if !v.Independent() || v.MaxStorage%client.GiB != 0 || (!m.UUID.IsNull() && m.UUID.ValueString() != v.UUID) {
		o.Diagnostics.AddError("Volume ownership unconfirmed", "Check the UUID and verify this is an independent, single-attach data volume in whole GiB.")
		return
	}
	m.set(v)
	o.Diagnostics.Append(o.State.Set(ctx, &m)...)
}

func (r *volumeResource) Update(ctx context.Context, q resource.UpdateRequest, o *resource.UpdateResponse) {
	var old, m blockVolumeModel
	o.Diagnostics.Append(q.State.Get(ctx, &old)...)
	o.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	if m.Size.Equal(old.Size) {
		old.Delete = m.Delete
		o.Diagnostics.Append(o.State.Set(ctx, &old)...)
		return
	}
	want := old.input()
	want.MaxStorage = m.input().MaxStorage
	v, e := r.client.GrowVolume(ctx, want)
	if e != nil {
		opError(&o.Diagnostics, "Grow", "volume", e)
		return
	}
	m.set(v)
	o.Diagnostics.Append(o.State.Set(ctx, &m)...)
}

func (r *volumeResource) Delete(ctx context.Context, q resource.DeleteRequest, o *resource.DeleteResponse) {
	var m blockVolumeModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	v := m.input()
	if v.ID < 1 || m.Delete.ValueInt64() != v.ID {
		o.Diagnostics.AddError("Volume protected", "Back up and detach the volume, then apply the matching delete_volume_id separately before destroy.")
		return
	}
	if e := r.client.RemoveVolume(ctx, v); e != nil {
		opError(&o.Diagnostics, "Delete", "volume", e)
	}
}

func (*volumeResource) ImportState(ctx context.Context, q resource.ImportStateRequest, o *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, pathRootID(), q, o)
}

type attachmentResource struct{ resourceBase }
type attachmentModel struct {
	ID     types.String `tfsdk:"id"`
	Server types.Int64  `tfsdk:"server_id"`
	Volume types.Int64  `tfsdk:"volume_id"`
	UUID   types.String `tfsdk:"volume_uuid"`
}

func NewAttachmentResource() resource.Resource { return &attachmentResource{} }

func (*attachmentResource) Metadata(_ context.Context, q resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_volume_attachment"
}

func (*attachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	o.Schema = schema.Schema{Description: "Manages a volume attachment on a stopped HVM server. This preview resource requires server API access. Unmount the disk and stop the server before changing the attachment. Destroy detaches the disk. Manage the volume separately and detach it before replacing the VM.", Attributes: map[string]schema.Attribute{
		"id": computedIDAttribute("Server and volume ID."), "server_id": fixedPositiveID("Compute server ID, distinct from the instance ID."), "volume_id": fixedPositiveID("Independent volume ID."), "volume_uuid": schema.StringAttribute{Computed: true, Description: "Pinned disk UUID."},
	}}
}

func (m attachmentModel) link() client.VolumeLink {
	return client.VolumeLink{Server: m.Server.ValueInt64(), Volume: m.Volume.ValueInt64(), UUID: m.UUID.ValueString()}
}

func (r *attachmentResource) Create(ctx context.Context, q resource.CreateRequest, o *resource.CreateResponse) {
	var m attachmentModel
	o.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	v, e := r.client.Volume(ctx, m.Volume.ValueInt64())
	if e != nil {
		opError(&o.Diagnostics, "Read", "volume", e)
		return
	}
	m.UUID = types.StringValue(v.UUID)
	m.ID = types.StringValue(fmt.Sprintf("%d/%d", m.Server.ValueInt64(), v.ID))
	sent, e := r.client.ChangeVolumeLink(ctx, m.link(), true)
	if e != nil {
		opError(&o.Diagnostics, "Attach", "volume", e)
		if !sent {
			return
		}
	}
	o.Diagnostics.Append(o.State.Set(ctx, &m)...)
}

func (r *attachmentResource) Read(ctx context.Context, q resource.ReadRequest, o *resource.ReadResponse) {
	var m attachmentModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	v, e := r.client.Volume(ctx, m.Volume.ValueInt64())
	if client.IsNotFound(e) {
		o.State.RemoveResource(ctx)
		return
	}
	if e != nil {
		opError(&o.Diagnostics, "Read", "volume", e)
		return
	}
	if !v.Independent() || (!m.UUID.IsNull() && m.UUID.ValueString() != v.UUID) {
		o.Diagnostics.AddError("Disk identity mismatch", "Verify the independent data disk before continuing.")
		return
	}
	m.UUID = types.StringValue(v.UUID)
	found, e := r.client.Attached(ctx, m.link(), false)
	if client.IsNotFound(e) {
		o.State.RemoveResource(ctx)
		return
	}
	if e != nil {
		opError(&o.Diagnostics, "Read", "attachment", e)
		return
	}
	if !found {
		o.State.RemoveResource(ctx)
		return
	}
	o.Diagnostics.Append(o.State.Set(ctx, &m)...)
}

func (*attachmentResource) Update(_ context.Context, _ resource.UpdateRequest, o *resource.UpdateResponse) {
	o.Diagnostics.AddError("Replace attachment", "Attachment endpoints are immutable.")
}

func (r *attachmentResource) Delete(ctx context.Context, q resource.DeleteRequest, o *resource.DeleteResponse) {
	var m attachmentModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	if _, e := r.client.ChangeVolumeLink(ctx, m.link(), false); e != nil {
		opError(&o.Diagnostics, "Detach", "volume", e)
	}
}

func (*attachmentResource) ImportState(ctx context.Context, q resource.ImportStateRequest, o *resource.ImportStateResponse) {
	a, b, _ := strings.Cut(q.ID, "/")
	server, e := strconv.ParseInt(a, 10, 64)
	volume, f := strconv.ParseInt(b, 10, 64)
	if e != nil || f != nil || server < 1 || volume < 1 {
		o.Diagnostics.AddError("Invalid attachment ID", "Use server_id/volume_id.")
		return
	}
	o.Diagnostics.Append(o.State.SetAttribute(ctx, pathRootID(), types.StringValue(q.ID))...)
	o.Diagnostics.Append(o.State.SetAttribute(ctx, path.Root("server_id"), types.Int64Value(server))...)
	o.Diagnostics.Append(o.State.SetAttribute(ctx, path.Root("volume_id"), types.Int64Value(volume))...)
}
