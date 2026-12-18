package client

import (
	"fmt"
	"net/http"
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
