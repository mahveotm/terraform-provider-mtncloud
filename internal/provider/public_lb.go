package provider

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	ds "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type publicPools struct{ dataSourceBase }
type publicPool struct {
	Name types.String `tfsdk:"name"`
	ID   types.String `tfsdk:"id"`
}
type publicPoolData struct {
	Network types.Int64  `tfsdk:"network_id"`
	Pools   []publicPool `tfsdk:"pools"`
}

func (*publicPools) Metadata(_ context.Context, r datasource.MetadataRequest, o *datasource.MetadataResponse) {
	o.TypeName = r.ProviderTypeName + "_load_balancer_floating_ip_pools"
}
func (*publicPools) Schema(_ context.Context, _ datasource.SchemaRequest, o *datasource.SchemaResponse) {
	o.Schema = ds.Schema{Description: "Allocation pools for a load balancer network. Verify router connectivity before attaching.", Attributes: map[string]ds.Attribute{
		"network_id": ds.Int64Attribute{Required: true, Description: "Private network ID of the load balancer."},
		"pools": ds.ListNestedAttribute{Computed: true, Description: "External address pools available for this network.", NestedObject: ds.NestedAttributeObject{Attributes: map[string]ds.Attribute{
			"id":   ds.StringAttribute{Computed: true, Description: "External pool ID to use as pool_id when allocating a floating IP."},
			"name": ds.StringAttribute{Computed: true, Description: "Pool name."},
		}}},
	}}
}
func (r *publicPools) Read(ctx context.Context, q datasource.ReadRequest, o *datasource.ReadResponse) {
	var m publicPoolData
	o.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	rows, err := r.client.PublicPools(ctx, m.Network.ValueInt64())
	if err != nil {
		opError(&o.Diagnostics, "Discover", "Floating IP pools", err)
		return
	}
	m.Pools = []publicPool{}
	for _, v := range rows {
		m.Pools = append(m.Pools, publicPool{types.StringValue(v.Name), types.StringValue(v.ExternalID)})
	}
	o.Diagnostics.Append(o.State.Set(ctx, m)...)
}

type publicBinding struct{ provisioningBase }
type binding struct {
	Network types.Int64  `tfsdk:"network_id"`
	LB      types.String `tfsdk:"load_balancer_id"`
	Pool    types.String `tfsdk:"pool_id"`
	ID      types.String `tfsdk:"id"`
	Address types.String `tfsdk:"address"`
}

func (m binding) ref() client.LBRef {
	return client.LBRef{NetworkID: m.Network.ValueInt64(), LoadBalancerID: m.LB.ValueString()}
}
func (*publicBinding) Metadata(_ context.Context, r resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = r.ProviderTypeName + "_load_balancer_floating_ip"
}
func (*publicBinding) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	o.Schema = schema.Schema{Description: "Allocate a public IP from a routed pool. Destroy releases this allocation. Changing pools replaces the address. Existing held addresses are never adopted.", Attributes: map[string]schema.Attribute{
		"network_id": lbNetwork(), "load_balancer_id": lbFixed("Load balancer ID."), "pool_id": lbFixed("External allocation pool ID."), "id": computedIDAttribute("Binding address."), "address": schema.StringAttribute{Computed: true, Description: "Public IP on the VIP."}}}
}
func (r *publicBinding) Create(ctx context.Context, q resource.CreateRequest, o *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &o.Diagnostics) {
		return
	}
	var m binding
	o.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	v, err := r.client.ChangePublicAddress(ctx, m.ref(), m.Pool.ValueString(), "")
	if v != "" {
		m.ID = types.StringValue(v)
		m.Address = m.ID
		o.Diagnostics.Append(o.State.Set(context.WithoutCancel(ctx), m)...)
	}
	if err != nil {
		opError(&o.Diagnostics, "Attach", "Public IP", err)
	}
}
func (r *publicBinding) Read(ctx context.Context, q resource.ReadRequest, o *resource.ReadResponse) {
	var m binding
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	ip, err := r.client.PublicAddress(ctx, m.ref())
	if err != nil {
		opError(&o.Diagnostics, "Read", "Public IP", err)
		return
	}
	if ip == "" {
		o.State.RemoveResource(ctx)
		return
	}
	if ip != m.Address.ValueString() {
		o.Diagnostics.AddError("Public address replaced", "Refusing to adopt or release a different address. Reconcile the VIP in MTN.")
		return
	}
	o.Diagnostics.Append(o.State.Set(ctx, m)...)
}
func (*publicBinding) Update(_ context.Context, _ resource.UpdateRequest, o *resource.UpdateResponse) {
	o.Diagnostics.AddError("Replacement required", "Change the pool by replacing this binding.")
}
func (r *publicBinding) Delete(ctx context.Context, q resource.DeleteRequest, o *resource.DeleteResponse) {
	var m binding
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if o.Diagnostics.HasError() {
		return
	}
	if m.Address.ValueString() == "" || !m.Address.Equal(m.ID) {
		o.Diagnostics.AddError("Unverified public IP", "Check the recorded address.")
		return
	}
	if _, err := r.client.ChangePublicAddress(ctx, m.ref(), "", m.Address.ValueString()); err != nil {
		opError(&o.Diagnostics, "Release", "Public IP", err)
	}
}

type sslCertificate struct{ resourceBase }
type certificateModel struct {
	ID     types.String `tfsdk:"id"`
	Name   types.String `tfsdk:"name"`
	Domain types.String `tfsdk:"domain_name"`
	PEM    types.String `tfsdk:"certificate_pem"`
	Chain  types.String `tfsdk:"chain_pem"`
	Key    types.String `tfsdk:"private_key_env"`
}

func (*sslCertificate) Metadata(_ context.Context, r resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = r.ProviderTypeName + "_ssl_certificate"
}
func (*sslCertificate) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	o.Schema = schema.Schema{Description: "Upload an internal certificate. Supply a public leaf and optional public chain. The matching private key comes from an environment variable during apply. Renew by changing the leaf. Import requires reapplying the public material.", Attributes: map[string]schema.Attribute{
		"id":              computedIDAttribute("Inventory ID, distinct from a TLS container reference."),
		"name":            schema.StringAttribute{Required: true, Description: "Certificate name in MTN Cloud."},
		"domain_name":     schema.StringAttribute{Required: true, Description: "Domain covered by the leaf certificate."},
		"certificate_pem": schema.StringAttribute{Required: true, Description: "Public leaf certificate only."}, "chain_pem": schema.StringAttribute{Optional: true, Description: "Intermediate PEM certificates."}, "private_key_env": schema.StringAttribute{Required: true, Description: "Name of an MTN_CLOUD_TLS_ environment variable containing the private key."}}}
}
func (r *sslCertificate) save(ctx context.Context, plan tfsdk.Plan, state *tfsdk.State, d *diag.Diagnostics, id int64) {
	var m certificateModel
	d.Append(plan.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	name, domain, env := m.Name.ValueString(), m.Domain.ValueString(), m.Key.ValueString()
	leaf, chain := m.PEM.ValueString(), m.Chain.ValueString()
	if !strings.HasPrefix(env, "MTN_CLOUD_TLS_") || strings.Contains(leaf+chain, "PRIVATE KEY") || name == "" || domain == "" {
		d.AddError("Invalid certificate inputs", "Provide a name, domain, public PEM and MTN_CLOUD_TLS_ key variable.")
		return
	}
	key := os.Getenv(env)
	pair, err := tls.X509KeyPair([]byte(leaf), []byte(key))
	if err != nil || len(pair.Certificate) != 1 {
		d.AddError("Invalid key pair", "Verify the public leaf and matching private key variable.")
		return
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || cert.VerifyHostname(domain) != nil || time.Now().Before(cert.NotBefore) || !time.Now().Before(cert.NotAfter) {
		d.AddError("Certificate verification failed", "Check the DNS name and validity dates.")
		return
	}
	if chain != "" && !x509.NewCertPool().AppendCertsFromPEM([]byte(chain)) {
		d.AddError("Invalid chain", "Supply public intermediate certificates.")
		return
	}
	if id > 0 {
		existing, err := r.client.GetCertificate(ctx, id)
		if err != nil || existing.Type.Code != "internal" || len(strings.ReplaceAll(existing.Fingerprint, ":", "")) != 64 {
			d.AddError("Unverified certificate", "In-place rotation requires a verified internal certificate with an observable SHA-256 fingerprint. Otherwise create a second certificate and switch references first.")
			return
		}
	}
	saved, err := r.client.UploadCertificate(ctx, id, name, domain, leaf, key, chain)
	if err != nil {
		opError(d, "Save", "Certificate", err)
		return
	}
	m.ID = types.StringValue(strconv.FormatInt(saved, 10))
	if id == 0 {
		partial := m
		partial.PEM = types.StringNull()
		partial.Chain = types.StringNull()
		d.Append(state.Set(context.WithoutCancel(ctx), partial)...)
	}
	x, err := r.client.GetCertificate(ctx, saved)
	if err != nil || x.Name != name || x.DomainName != domain || x.Type.Code != "internal" {
		d.AddError("Certificate not confirmed", "Check MTN certificate inventory before retrying.")
		return
	}
	if x.Fingerprint != "" || id > 0 {
		if !strings.EqualFold(strings.ReplaceAll(x.Fingerprint, ":", ""), fmt.Sprintf("%x", sha256.Sum256(cert.Raw))) {
			d.AddError("Certificate fingerprint mismatch", "Check the installed leaf before retrying.")
			return
		}
	} else {
		d.AddWarning("Fingerprint unavailable", "MTN returned certificate metadata only. Verify the serving endpoint independently.")
	}
	d.Append(state.Set(context.WithoutCancel(ctx), m)...)
}
func (r *sslCertificate) Create(ctx context.Context, q resource.CreateRequest, o *resource.CreateResponse) {
	r.save(ctx, q.Plan, &o.State, &o.Diagnostics, 0)
}
func (r *sslCertificate) Update(ctx context.Context, q resource.UpdateRequest, o *resource.UpdateResponse) {
	o.State = q.State
	var m certificateModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if id, ok := parseID(m.ID, "Certificate", &o.Diagnostics); ok && !o.Diagnostics.HasError() {
		r.save(ctx, q.Plan, &o.State, &o.Diagnostics, id)
	}
}
func (r *sslCertificate) Read(ctx context.Context, q resource.ReadRequest, o *resource.ReadResponse) {
	var m certificateModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	id, ok := parseID(m.ID, "Certificate", &o.Diagnostics)
	if !ok || o.Diagnostics.HasError() {
		return
	}
	x, err := r.client.GetCertificate(ctx, id)
	if client.IsNotFound(err) {
		o.State.RemoveResource(ctx)
		return
	}
	if err != nil || x.Type.Code != "internal" {
		o.Diagnostics.AddError("Cannot verify certificate", "Check internal certificate ID and permissions.")
		return
	}
	m.Name = types.StringValue(x.Name)
	m.Domain = types.StringValue(x.DomainName)
	o.Diagnostics.Append(o.State.Set(ctx, m)...)
}
func (r *sslCertificate) Delete(ctx context.Context, q resource.DeleteRequest, o *resource.DeleteResponse) {
	var m certificateModel
	o.Diagnostics.Append(q.State.Get(ctx, &m)...)
	id, ok := parseID(m.ID, "Certificate", &o.Diagnostics)
	if !ok || o.Diagnostics.HasError() {
		return
	}
	x, err := r.client.GetCertificate(ctx, id)
	if client.IsNotFound(err) {
		return
	}
	if err != nil || x.Type.Code != "internal" || x.Name != m.Name.ValueString() {
		o.Diagnostics.AddError("Cannot verify certificate", "Check the recorded identity before deletion.")
		return
	}
	if err = r.client.DeleteCertificate(ctx, id); err != nil && !client.IsNotFound(err) {
		o.Diagnostics.AddError("Delete certificate failed", fmt.Sprintf("Check dependencies of certificate %d.", id))
		return
	}
	if _, err = r.client.GetCertificate(ctx, id); !client.IsNotFound(err) {
		o.Diagnostics.AddError("Deletion unconfirmed", "Check certificate inventory before retrying.")
	}
}
func (*sslCertificate) ImportState(ctx context.Context, q resource.ImportStateRequest, o *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, pathRootID(), q, o)
}
