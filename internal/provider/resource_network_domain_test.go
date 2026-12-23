package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func TestNetworkDomainImportHint(t *testing.T) {
	ctx := t.Context()
	r := &networkDomainResource{}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	var resp resource.ImportStateResponse
	resp.State.Schema = schema.Schema
	if d := resp.State.Set(ctx, &networkDomainResourceModel{}); d.HasError() {
		t.Fatal(d)
	}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "32/corp.example"}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	var m networkDomainResourceModel
	if d := resp.State.Get(ctx, &m); d.HasError() {
		t.Fatal(d)
	}
	if m.ID.ValueString() != "32" {
		t.Fatal(m.ID)
	}
	domain := &client.NetworkDomain{ID: 32, Name: "corp"}
	setNetworkDomainState(&m, domain)
	if m.FQDN.ValueString() != "corp.example" {
		t.Fatal("lost import hint")
	}
	domain.FQDN = "actual.example"
	setNetworkDomainState(&m, domain)
	if m.FQDN.ValueString() != domain.FQDN {
		t.Fatal("hint overrode remote value")
	}
}
