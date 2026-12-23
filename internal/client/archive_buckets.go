package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type ArchiveBucket struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	Code            string    `json:"code"`
	Visibility      string    `json:"visibility"`
	IsPublic        *Flag     `json:"isPublic"`
	StorageProvider ObjectRef `json:"storageProvider"`
	FileCount       *int64    `json:"fileCount"`
	RawSize         *int64    `json:"rawSize"`
}

type ArchiveBucketInput struct {
	Name              string
	StorageProviderID int64
	Description       string
	Visibility        string
	IsPublic          *bool
	AccountID         *int64
}

func archiveBucketBody(input ArchiveBucketInput, includeProvider bool) map[string]any {
	bucket := map[string]any{"name": input.Name}
	if includeProvider {
		bucket["storageProvider"] = map[string]any{"id": input.StorageProviderID}
	}
	if input.Description != "" || !includeProvider {
		bucket["description"] = input.Description
	}
	if input.Visibility != "" {
		bucket["visibility"] = input.Visibility
	}
	if input.IsPublic != nil {
		bucket["isPublic"] = *input.IsPublic
	}
	if input.AccountID != nil {
		bucket["accounts"] = map[string]any{"id": *input.AccountID}
	}
	return map[string]any{"archiveBucket": bucket}
}

func (c *Client) CreateArchiveBucket(ctx context.Context, input ArchiveBucketInput) (*ArchiveBucket, error) {
	return createObj[ArchiveBucket](c, ctx, "/archives/buckets", "archiveBucket", archiveBucketBody(input, true))
}

func (c *Client) GetArchiveBucket(ctx context.Context, id int64) (*ArchiveBucket, error) {
	bucket, err := getObj[ArchiveBucket](c, ctx, "/archives/buckets", id, "archiveBucket")
	if err != nil {
		return nil, err
	}
	if bucket.StorageProvider.ID <= 0 || bucket.StorageProvider.Name == "" {
		return nil, fmt.Errorf("cannot verify storage provider for archive bucket %d", id)
	}
	return bucket, nil
}

func (c *Client) GetArchiveBucketByName(ctx context.Context, name string) (*ArchiveBucket, error) {
	return exactBucket(c, ctx, "/archives/buckets", "archiveBuckets", name, func(v *ArchiveBucket) (int64, string) { return v.ID, v.Name })
}

// Saved plans can skip refresh. Recheck the binding immediately before a write.
func (c *Client) checkArchiveBinding(ctx context.Context, id, providerID int64) error {
	if providerID <= 0 {
		return fmt.Errorf("missing storage provider ID for archive bucket %d, refresh state before applying", id)
	}
	bucket, err := c.GetArchiveBucket(ctx, id)
	if err != nil {
		return err
	}
	return bucket.CheckStorageProvider(providerID)
}

func (b *ArchiveBucket) CheckStorageProvider(expected int64) error {
	if expected <= 0 || b.StorageProvider.ID != expected {
		return fmt.Errorf("archive bucket %d storage provider mismatch: expected ID %d, observed %d. Verify the registration and re-import only if reassignment was intentional", b.ID, expected, b.StorageProvider.ID)
	}
	return nil
}

func (c *Client) UpdateArchiveBucket(ctx context.Context, id int64, input ArchiveBucketInput) (*ArchiveBucket, error) {
	check := func() error { return c.checkArchiveBinding(ctx, id, input.StorageProviderID) }
	var response map[string]json.RawMessage
	if err := c.doWithChecks(ctx, http.MethodPut, fmt.Sprintf("/archives/buckets/%d", id), nil, archiveBucketBody(input, false), &response, nil, check); err != nil {
		return nil, err
	}
	bucket, err := decodeObject[ArchiveBucket](response, "archiveBucket", id)
	if err != nil {
		return nil, err
	}
	if bucket.StorageProvider.ID == 0 {
		bucket, err = c.GetArchiveBucket(ctx, id)
		if err != nil {
			return nil, err
		}
	}
	if err := bucket.CheckStorageProvider(input.StorageProviderID); err != nil {
		return nil, err
	}
	return bucket, nil
}

func (c *Client) DeleteArchiveBucket(ctx context.Context, id, providerID int64) error {
	check := func() error { return c.checkArchiveBinding(ctx, id, providerID) }
	var response map[string]any
	return c.doChecked(ctx, http.MethodDelete, fmt.Sprintf("/archives/buckets/%d", id), nil, nil, &response, check)
}
