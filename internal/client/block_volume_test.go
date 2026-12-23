package client

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestVolumeHiddenDetailPreservesAttachment(t *testing.T) {
	c, stop := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/storage-volumes/7":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"success":false}`)
		case "/api/storage-volumes":
			fmt.Fprint(w, `{"storageVolumes":[{"id":7}],"meta":{"total":1}}`)
		default:
			t.Error("unexpected disk mutation")
		}
	})
	defer stop()
	if _, err := c.ChangeVolumeLink(t.Context(), VolumeLink{Server: 2, Volume: 7, UUID: "disk"}, false); err == nil || IsNotFound(err) {
		t.Fatal("visible volume was treated as absent")
	}
}

func TestVolumeDeleteRechecksAttachmentAfterRateLimit(t *testing.T) {
	var deletes atomic.Int32
	c, stop := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/storage-volumes/7" {
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(400)
			return
		}
		if r.Method == http.MethodDelete {
			if deletes.Add(1) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
			} else {
				w.WriteHeader(http.StatusBadRequest)
			}
			return
		}
		ref := "null"
		if deletes.Load() > 0 {
			ref = "42"
		}
		fmt.Fprintf(w, `{"storageVolume":{"id":7,"uuid":"disk","name":"data","type":{"code":"ssd"},"storageServer":{"id":3},"rootVolume":false,"isMultiAttach":false,"status":"available","removable":true,"maxStorage":%d,"refId":%s,"controllerId":null,"controller":null}}`, GiB, ref)
	})
	defer stop()
	err := c.RemoveVolume(t.Context(), BlockVolume{ID: 7, UUID: "disk", Name: "data", Type: ObjectRef{Code: "ssd"}, StorageServer: ObjectRef{ID: 3}, MaxStorage: GiB})
	if err == nil || !strings.Contains(err.Error(), "detached") || deletes.Load() != 1 {
		t.Fatalf("expected new attachment to prevent retry, got %d deletes and %v", deletes.Load(), err)
	}
}
