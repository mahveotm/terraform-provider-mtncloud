package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCertificateUploadTransport(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/certificates" || r.Method != "POST" {
			t.Errorf("unexpected certificate request")
		}
		fmt.Fprint(w, `{"certificate":{"id":12}}`)
	}))
	defer s.Close()
	c, err := New(Config{URL: s.URL, Token: "test", Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.UploadCertificate(t.Context(), 0, "test", "example.invalid", "leaf", "key", ""); err == nil {
		t.Fatal("sent key over unverified TLS")
	}
	c.httpClient.Transport = s.Client().Transport
	if id, err := c.UploadCertificate(t.Context(), 0, "test", "example.invalid", "leaf", "key", ""); err != nil || id != 12 {
		t.Fatalf("upload failed: %v", err)
	}
}
