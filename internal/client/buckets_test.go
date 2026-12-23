package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCreateStorageBucketEmbedsConfig(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/storage-buckets" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		bucket := payload["storageBucket"].(map[string]any)
		if bucket["providerType"] != "s3" || bucket["bucketName"] != "my-archive" {
			t.Fatalf("unexpected bucket: %#v", bucket)
		}
		config := bucket["config"].(map[string]any)
		if config["accessKey"] != "AK" || config["secretKey"] != "SK" || config["endpoint"] != "https://s3.example" {
			t.Fatalf("unexpected config: %#v", config)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"storageBucket": map[string]any{"id": 7, "name": "store"}})
	}))
	defer server.Close()

	c, err := New(Config{URL: server.URL, Token: "test-token", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	created, err := c.CreateStorageBucket(context.Background(), StorageBucketInput{
		Name:       "store",
		BucketName: "my-archive",
		AccessKey:  "AK",
		SecretKey:  "SK",
		Endpoint:   "https://s3.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != 7 {
		t.Fatalf("unexpected created bucket: %#v", created)
	}
}

func TestCreateArchiveBucketPayloadShape(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/archives/buckets" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		bucket := payload["archiveBucket"].(map[string]any)
		if bucket["name"] != "vault" {
			t.Fatalf("unexpected name: %#v", bucket)
		}
		if bucket["storageProvider"].(map[string]any)["id"].(float64) != 7 {
			t.Fatalf("unexpected storageProvider: %#v", bucket["storageProvider"])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"archiveBucket": map[string]any{"id": 12, "name": "vault"}})
	}))
	defer server.Close()

	c, err := New(Config{URL: server.URL, Token: "test-token", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	created, err := c.CreateArchiveBucket(context.Background(), ArchiveBucketInput{
		Name:              "vault",
		StorageProviderID: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != 12 {
		t.Fatalf("unexpected created archive bucket: %#v", created)
	}
}

func TestArchiveBucketRejectsDifferentIdentity(t *testing.T) {
	returnedID := 99
	c, closeFn := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/archives/buckets/42" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"archiveBucket": ArchiveBucket{ID: int64(returnedID), StorageProvider: ObjectRef{ID: 7, Name: "storage"}}})
	})
	defer closeFn()
	ctx := t.Context()
	if _, err := c.GetArchiveBucket(ctx, 42); err == nil || IsNotFound(err) {
		t.Fatal("refresh must fail without forgetting the original ID")
	}
	if _, err := c.UpdateArchiveBucket(ctx, 42, ArchiveBucketInput{Name: "vault", StorageProviderID: 7}); err == nil {
		t.Fatal("accepted unrelated update response")
	}
	if err := c.DeleteArchiveBucket(ctx, 42, 7); err == nil {
		t.Fatal("deleted after a mismatched read")
	}
	returnedID = 42
	if err := c.DeleteArchiveBucket(ctx, 42, 8); err == nil || IsNotFound(err) {
		t.Fatal("deleted after storage registration changed")
	}
	if _, err := c.UpdateArchiveBucket(ctx, 42, ArchiveBucketInput{StorageProviderID: 8}); err == nil {
		t.Fatal("updated after storage registration changed")
	}
}

func TestArchiveDeleteRechecksRegistrationAfterRateLimit(t *testing.T) {
	var deletes atomic.Int32
	c, closeFn := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deletes.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		registration := int64(7 + deletes.Load())
		_ = json.NewEncoder(w).Encode(map[string]any{"archiveBucket": ArchiveBucket{ID: 42, StorageProvider: ObjectRef{ID: registration, Name: "storage"}}})
	})
	defer closeFn()
	err := c.DeleteArchiveBucket(t.Context(), 42, 7)
	if err == nil || !strings.Contains(err.Error(), "storage provider mismatch") || deletes.Load() != 1 {
		t.Fatalf("expected reassignment to block the retry, got %d deletes and %v", deletes.Load(), err)
	}
}

func TestStorageRegistrationRequiresUniqueExactName(t *testing.T) {
	c, closeFn := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		name := "store"
		if q.Get("offset") == "0" && q.Get("name") != "duplicate" {
			name = "store-old"
		}
		if q.Get("name") == "duplicate" {
			name = "duplicate"
		}
		id := 7
		if q.Get("offset") != "0" {
			id++
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"storageBuckets": []ObjectRef{{ID: int64(id), Name: name}}, "meta": map[string]int{"total": 2}})
	})
	defer closeFn()
	ctx := t.Context()
	if got, err := c.GetStorageBucketByName(ctx, "store"); err != nil || got.ID != 8 {
		t.Fatal("missed exact match on second page", err)
	}
	if _, err := c.GetStorageBucketByName(ctx, "duplicate"); err == nil || IsNotFound(err) {
		t.Fatal("expected ambiguity across pages")
	}
	if _, err := c.GetStorageBucketByName(ctx, "stor"); !IsNotFound(err) {
		t.Fatal("matched a prefix")
	}
}
