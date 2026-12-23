package provider

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Test the actual signed S3 requests. The server owns its state independently.
func TestMOSLifecycle(t *testing.T) {
	var mu sync.Mutex
	var bucket bool
	var contents []byte
	var tag string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=example/") {
			t.Error("expected MOS signature")
		}
		switch r.Method + " " + strings.TrimSuffix(r.URL.Path, "/") {
		case "GET ":
			entries := ""
			if bucket {
				entries = "<Bucket><Name>test-assets</Name></Bucket>"
			}
			fmt.Fprintf(w, "<ListAllMyBucketsResult><Owner><ID>test-owner</ID></Owner><Buckets>%s</Buckets></ListAllMyBucketsResult>", entries)
		case "HEAD /test-assets":
			if !bucket {
				w.WriteHeader(404)
			}
		case "PUT /test-assets":
			bucket = true
		case "GET /test-assets/web/page":
			if contents == nil {
				w.WriteHeader(404)
				fmt.Fprint(w, "<Error><Code>NoSuchKey</Code></Error>")
				return
			}
			w.Header().Set("ETag", tag)
			_, _ = w.Write(contents)
		case "PUT /test-assets/web/page":
			if !bucket || contents == nil && r.Header.Get("If-None-Match") != "*" || contents != nil && r.Header.Get("If-Match") != tag {
				t.Error("unsafe write")
				w.WriteHeader(412)
				return
			}
			contents, _ = io.ReadAll(r.Body)
			tag = fmt.Sprintf("%q", contents)
			w.Header().Set("ETag", tag)
		case "DELETE /test-assets/web/page":
			if r.Header.Get("If-Match") != tag {
				t.Error("missing delete precondition")
			}
			contents = nil
		case "GET /test-assets":
			fmt.Fprint(w, "<ListBucketResult/>")
		case "DELETE /test-assets":
			if contents != nil {
				t.Error("bucket removed before object")
			}
			bucket = false
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	old := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = old }()
	t.Setenv("MTN_CLOUD_TOKEN_FILE", "")
	t.Setenv("MTN_CLOUD_USERNAME", "")
	t.Setenv("MTN_CLOUD_PASSWORD", "")
	t.Setenv("MTN_MOS_ENDPOINT", server.URL)
	t.Setenv("MTN_MOS_ACCESS_KEY", "example")
	t.Setenv("MTN_MOS_SECRET_KEY", "test")
	config := func(content string) string {
		file := t.TempDir() + "/page"
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf(`provider "mtncloud" { token = "test" }
resource "mtncloud_mos_bucket" "assets" { name = "test-assets" }
resource "mtncloud_mos_object" "page" {
 bucket = mtncloud_mos_bucket.assets.name
 exclusive_writer=true
 key = "web/page"
 source = %[1]q
 sha256 = filesha256(%[1]q)
}`, file)
	}
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
		{Config: config("initial")},
		{Config: config("changed")},
		{ResourceName: "mtncloud_mos_bucket.assets", ImportState: true, ImportStateVerify: true},
		{ResourceName: "mtncloud_mos_object.page", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"source", "exclusive_writer"}},
	}})
	mu.Lock()
	defer mu.Unlock()
	if bucket || contents != nil || tag != `"changed"` {
		t.Error("expected an update followed by complete cleanup")
	}
}
