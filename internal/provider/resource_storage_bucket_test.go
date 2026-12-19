package provider

import (
	"testing"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func TestStorageBucketImportOmitsReturnedKeys(t *testing.T) {
	var imported storageBucketResourceModel
	setStorageBucketState(&imported, &client.StorageBucket{
		ID: 7, Config: map[string]any{"accessKey": "example", "secretKey": "example"},
	})
	if !imported.AccessKey.IsNull() || !imported.SecretKey.IsNull() {
		t.Fatal("import copied storage credentials into state")
	}
}
