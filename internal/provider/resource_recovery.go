package provider

import (
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type backupJobResource struct{ provisioningBase }
type backupJobModel struct {
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	Code     types.String `tfsdk:"code"`
	Schedule types.Int64  `tfsdk:"schedule_id"`
	Backups  types.Set    `tfsdk:"backup_ids"`
	Count    types.Int64  `tfsdk:"retention_count"`
}

func NewBackupJobResource() resource.Resource { return &backupJobResource{} }
func (*backupJobResource) Metadata(_ context.Context, q resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_backup_job"
}
func (*backupJobResource) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	o.Schema = schema.Schema{Description: "Manage retention and an optional execute schedule for a backup job. A new job is empty. Assign backup sources separately. Reducing retention may expire existing recovery points. Destroy requires an empty job.", Attributes: map[string]schema.Attribute{
		"id":              computedIDAttribute("Backup job ID."),
		"code":            lbFixed("Unique job code."),
		"name":            schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}, Description: "Job name."},
		"schedule_id":     schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Execute schedule ID. Omit for manual execution."},
		"backup_ids":      schema.SetAttribute{Computed: true, ElementType: types.Int64Type, Description: "IDs of backups assigned in MTN. An empty set means the job protects no sources. Null means assignment details are unavailable."},
		"retention_count": schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Number of restore points to retain. Must be at least 1."},
	}}
}
func (m *backupJobModel) set(ctx context.Context, j *client.BackupJob, d *diag.Diagnostics) {
	m.ID = types.StringValue(strconv.FormatInt(j.ID, 10))
	m.Name = types.StringValue(j.Name)
	m.Code = types.StringValue(j.Code)
	m.Count = types.Int64Value(j.RetentionCount)
	m.Schedule = int64ValueOrNull(j.Schedule.ID)
	m.Backups = types.SetNull(types.Int64Type)
	if j.Backups == nil {
		return
	}
	ids := make([]int64, len(j.Backups))
	for i, b := range j.Backups {
		if b.ID < 1 {
			d.AddWarning("Incomplete backup assignments", "Verify backup sources in MTN before relying on this job.")
			return
		}
		ids[i] = b.ID
	}
	v, diags := int64SetValue(ctx, ids)
	d.Append(diags...)
	m.Backups = v
	if len(ids) == 0 && j.Schedule.ID > 0 {
		d.AddWarning("Scheduled backup job has no sources", "Assign backups to this job in MTN before relying on the schedule.")
	}
}
func (r *backupJobResource) save(ctx context.Context, p tfsdk.Plan, old *tfsdk.State, s *tfsdk.State, d *diag.Diagnostics) {
	var m backupJobModel
	d.Append(p.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	j := client.BackupJob{Name: m.Name.ValueString(), Code: m.Code.ValueString(), RetentionCount: m.Count.ValueInt64(), Schedule: client.ObjectRef{ID: m.Schedule.ValueInt64()}}
	if old != nil {
		var id types.String
		d.Append(old.GetAttribute(ctx, pathRootID(), &id)...)
		var ok bool
		j.ID, ok = parseID(id, "backup job", d)
		if !ok || d.HasError() {
			return
		}
	}
	x, e := r.client.SaveBackupJob(ctx, j)
	if e != nil {
		opError(d, "Save", "backup job", e)
		if old != nil || x == nil {
			return
		}
	}
	m.set(ctx, x, d)
	d.Append(s.Set(ctx, &m)...)
}
func (r *backupJobResource) Create(ctx context.Context, q resource.CreateRequest, o *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &o.Diagnostics) {
		return
	}
	r.save(ctx, q.Plan, nil, &o.State, &o.Diagnostics)
}
func (r *backupJobResource) Update(ctx context.Context, q resource.UpdateRequest, o *resource.UpdateResponse) {
	r.save(ctx, q.Plan, &q.State, &o.State, &o.Diagnostics)
}
func (r *backupJobResource) Read(ctx context.Context, q resource.ReadRequest, o *resource.ReadResponse) {
	var m backupJobModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	id, ok := parseID(m.ID, "backup job", &o.Diagnostics)
	if !ok || o.Diagnostics.HasError() {
		return
	}
	x, e := r.client.BackupJob(ctx, id)
	if handleReadError(ctx, e, "backup job", &o.State, &o.Diagnostics) {
		return
	}
	if !m.Code.IsNull() && x.Code != m.Code.ValueString() {
		o.Diagnostics.AddError("Backup job identity changed", "Inspect the job code before continuing.")
		return
	}
	m.set(ctx, x, &o.Diagnostics)
	o.Diagnostics.Append(o.State.Set(ctx, &m)...)
}
func (r *backupJobResource) Delete(ctx context.Context, q resource.DeleteRequest, o *resource.DeleteResponse) {
	var m backupJobModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	id, ok := parseID(m.ID, "backup job", &o.Diagnostics)
	if !ok || o.Diagnostics.HasError() {
		return
	}
	if e := r.client.RemoveBackupJob(ctx, id, m.Code.ValueString()); e != nil {
		opError(&o.Diagnostics, "Delete", "backup job", e)
	}
}
func (*backupJobResource) ImportState(ctx context.Context, q resource.ImportStateRequest, o *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, pathRootID(), q, o)
}

type snapshotResource struct{ provisioningBase }
type snapshotModel struct {
	ID     types.String `tfsdk:"id"`
	VM     types.Int64  `tfsdk:"instance_id"`
	Name   types.String `tfsdk:"name"`
	Marker types.String `tfsdk:"description"`
	Status types.String `tfsdk:"status"`
}

func NewSnapshotResource() resource.Resource { return &snapshotResource{} }
func (*snapshotResource) Metadata(_ context.Context, q resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_instance_snapshot"
}
func (*snapshotResource) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	vm := lbNetwork()
	vm.Description = "Single-workload instance ID. Changing this replaces the snapshot."
	o.Schema = schema.Schema{Description: "Capture a disk snapshot on a supported VM. Quiesce applications first. Destroy permanently removes the snapshot. Use prevent_destroy to protect recovery points. If creation times out, inspect the instance for the reported marker and import the snapshot before retrying.", Attributes: map[string]schema.Attribute{
		"id": computedIDAttribute("Snapshot ID."), "name": lbFixed("Unique snapshot name on the VM."), "instance_id": vm,
		"description": schema.StringAttribute{Computed: true, Description: "Snapshot description used to verify identity."}, "status": schema.StringAttribute{Computed: true, Description: "Reported snapshot status."},
	}}
}
func (m *snapshotModel) set(x *client.InstanceSnapshot) {
	m.ID = types.StringValue(strconv.FormatInt(x.ID, 10))
	m.Name = types.StringValue(x.Name)
	m.Status = types.StringValue(x.Status)
	m.Marker = types.StringValue(x.Description)
}
func (r *snapshotResource) Create(ctx context.Context, q resource.CreateRequest, o *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &o.Diagnostics) {
		return
	}
	var m snapshotModel
	o.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	x, e := r.client.CreateSnapshot(ctx, m.VM.ValueInt64(), m.Name.ValueString(), "tf-"+rand.Text())
	if e != nil {
		opError(&o.Diagnostics, "Create", "instance snapshot", e)
		if x == nil {
			return
		}
	}
	m.set(x)
	o.Diagnostics.Append(o.State.Set(ctx, &m)...)
}
func (*snapshotResource) Update(_ context.Context, _ resource.UpdateRequest, o *resource.UpdateResponse) {
	o.Diagnostics.AddError("Replacement required", "Snapshots are immutable.")
}
func (r *snapshotResource) Read(ctx context.Context, q resource.ReadRequest, o *resource.ReadResponse) {
	var m snapshotModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	id, ok := parseID(m.ID, "snapshot", &o.Diagnostics)
	if !ok || o.Diagnostics.HasError() {
		return
	}
	x, e := r.client.Snapshot(ctx, m.VM.ValueInt64(), id)
	if e != nil {
		opError(&o.Diagnostics, "Read", "instance snapshot", e)
		return
	}
	if x == nil {
		o.State.RemoveResource(ctx)
		return
	}
	if !m.Marker.IsNull() && (m.Marker.ValueString() != x.Description || m.Name.ValueString() != x.Name) {
		o.Diagnostics.AddError("Snapshot identity changed", "Inspect the snapshot before continuing.")
		return
	}
	m.set(x)
	o.Diagnostics.Append(o.State.Set(ctx, &m)...)
}
func (r *snapshotResource) Delete(ctx context.Context, q resource.DeleteRequest, o *resource.DeleteResponse) {
	var m snapshotModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	id, ok := parseID(m.ID, "snapshot", &o.Diagnostics)
	if !ok || o.Diagnostics.HasError() {
		return
	}
	if e := r.client.DeleteSnapshot(ctx, m.VM.ValueInt64(), client.InstanceSnapshot{ID: id, Name: m.Name.ValueString(), Description: m.Marker.ValueString()}); e != nil {
		opError(&o.Diagnostics, "Delete", "instance snapshot", e)
	}
}
func (*snapshotResource) ImportState(ctx context.Context, q resource.ImportStateRequest, o *resource.ImportStateResponse) {
	a, b, _ := strings.Cut(q.ID, "/")
	vm, e := strconv.ParseInt(a, 10, 64)
	id, f := strconv.ParseInt(b, 10, 64)
	if e != nil || f != nil || vm < 1 || id < 1 {
		o.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected instance_id/snapshot_id, received %q", q.ID))
		return
	}
	o.Diagnostics.Append(o.State.SetAttribute(ctx, path.Root("instance_id"), types.Int64Value(vm))...)
	o.Diagnostics.Append(o.State.SetAttribute(ctx, pathRootID(), types.StringValue(b))...)
}
