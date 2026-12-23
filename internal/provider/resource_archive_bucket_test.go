package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func TestArchiveBucketImportAndEmptyDescription(t *testing.T) {
	b := &client.ArchiveBucket{ID: 42, Name: "vault", StorageProvider: client.ObjectRef{ID: 7, Name: "store"}}
	var state archiveBucketResourceModel
	setArchiveBucketState(&state, b)
	if state.StorageProviderID.ValueInt64() != 7 || state.StorageProvider.ValueString() != "store" || !state.Description.IsNull() {
		t.Fatal("import lost the registration or populated an omitted description")
	}
	state.Description = types.StringValue("")
	setArchiveBucketState(&state, b)
	if !state.Description.Equal(types.StringValue("")) {
		t.Fatal("explicit empty description became null")
	}
}
