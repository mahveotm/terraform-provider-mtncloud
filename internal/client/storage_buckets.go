package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type StorageBucket struct {
	ID                        int64          `json:"id"`
	Name                      string         `json:"name"`
	BucketName                string         `json:"bucketName"`
	ProviderType              string         `json:"providerType"`
	Config                    map[string]any `json:"config"`
	DefaultBackupTarget       *Flag          `json:"defaultBackupTarget"`
	CopyToStore               *Flag          `json:"copyToStore"`
	DefaultDeploymentTarget   *Flag          `json:"defaultDeploymentTarget"`
	DefaultVirtualImageTarget *Flag          `json:"defaultVirtualImageTarget"`
	RetentionPolicyType       string         `json:"retentionPolicyType"`
	RetentionPolicyDays       any            `json:"retentionPolicyDays"`
	RetentionProvider         string         `json:"retentionProvider"`

	// Strict placement rejects any visible override regardless of its shape.
	StorageServer *json.RawMessage `json:"storageServer"`
}

type StorageBucketInput struct {
	Name                      string
	BucketName                string
	AccessKey                 string
	SecretKey                 string
	Endpoint                  string
	StorageServer             *int64
	CreateBucket              *bool
	DefaultBackupTarget       *bool
	CopyToStore               *bool
	DefaultDeploymentTarget   *bool
	DefaultVirtualImageTarget *bool
	RetentionPolicyType       string
	RetentionPolicyDays       *int64
	RetentionProvider         string
}

func storageBucketBody(input StorageBucketInput, includeProviderType bool) map[string]any {
	bucket := map[string]any{
		"name":       input.Name,
		"bucketName": input.BucketName,
		"config": map[string]any{
			"accessKey": input.AccessKey,
			"secretKey": input.SecretKey,
			"endpoint":  input.Endpoint,
		},
	}
	if includeProviderType {
		bucket["providerType"] = "s3"
	}
	if input.StorageServer != nil {
		bucket["storageServer"] = *input.StorageServer
	}
	if input.CreateBucket != nil {
		bucket["createBucket"] = *input.CreateBucket
	}
	if input.DefaultBackupTarget != nil {
		bucket["defaultBackupTarget"] = *input.DefaultBackupTarget
	}
	if input.CopyToStore != nil {
		bucket["copyToStore"] = *input.CopyToStore
	}
	if input.DefaultDeploymentTarget != nil {
		bucket["defaultDeploymentTarget"] = *input.DefaultDeploymentTarget
	}
	if input.DefaultVirtualImageTarget != nil {
		bucket["defaultVirtualImageTarget"] = *input.DefaultVirtualImageTarget
	}
	if input.RetentionPolicyType != "" {
		bucket["retentionPolicyType"] = input.RetentionPolicyType
	}
	if input.RetentionPolicyDays != nil {
		bucket["retentionPolicyDays"] = *input.RetentionPolicyDays
	}
	if input.RetentionProvider != "" {
		bucket["retentionProvider"] = input.RetentionProvider
	}
	return map[string]any{"storageBucket": bucket}
}

func (c *Client) CreateStorageBucket(ctx context.Context, input StorageBucketInput) (*StorageBucket, error) {
	check := func() error { return c.CheckStoragePlacement(ctx, input.Endpoint, input.StorageServer) }
	var response map[string]json.RawMessage
	if err := c.doChecked(ctx, http.MethodPost, "/storage-buckets", nil, storageBucketBody(input, true), &response, check); err != nil {
		return nil, err
	}
	return decodeObject[StorageBucket](response, "storageBucket", 0)
}

func (c *Client) getStorageBucket(ctx context.Context, id int64) (*StorageBucket, error) {
	return getObj[StorageBucket](c, ctx, "/storage-buckets", id, "storageBucket")
}

func (c *Client) GetStorageBucketByName(ctx context.Context, name string) (*StorageBucket, error) {
	return exactBucket(c, ctx, "/storage-buckets", "storageBuckets", name, func(v *StorageBucket) (int64, string) { return v.ID, v.Name })
}

func (c *Client) UpdateStorageBucket(ctx context.Context, id int64, input StorageBucketInput) (*StorageBucket, error) {
	if id <= 0 {
		return nil, fmt.Errorf("invalid storageBucket ID %d", id)
	}
	check := func() error { return c.CheckStoragePlacement(ctx, input.Endpoint, input.StorageServer) }
	var response map[string]json.RawMessage
	if err := c.doChecked(ctx, http.MethodPut, fmt.Sprintf("/storage-buckets/%d", id), nil, storageBucketBody(input, false), &response, check); err != nil {
		return nil, err
	}
	return decodeObject[StorageBucket](response, "storageBucket", id)
}

func (c *Client) DeleteStorageBucket(ctx context.Context, id int64, removeResources bool) error {
	var query map[string]string
	if removeResources {
		query = map[string]string{"removeResources": "true"}
	}
	return c.delete(ctx, fmt.Sprintf("/storage-buckets/%d", id), query)
}

// A name filter can return partial matches. Require a complete inventory
// before selecting the backing registration for a new archive.
func exactBucket[T any](c *Client, ctx context.Context, path, key, name string, ref func(*T) (int64, string)) (*T, error) {
	if name == "" {
		return nil, fmt.Errorf("empty bucket name")
	}
	items, err := readInventory(c, ctx, path, key, func(v *T) int64 { id, _ := ref(v); return id }, map[string]string{"name": name}, true)
	if err != nil {
		return nil, err
	}
	var match *T
	for i := range items {
		_, candidate := ref(&items[i])
		if candidate != name {
			continue
		}
		if match != nil {
			return nil, fmt.Errorf("ambiguous %s name %q", key, name)
		}
		match = &items[i]
	}
	if match == nil {
		return nil, &APIError{StatusCode: 404, Message: fmt.Sprintf("%s %q not found", key, name)}
	}
	return match, nil
}
