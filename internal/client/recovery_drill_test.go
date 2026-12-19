package client

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDrillRequiresMatchingRestoreBeforeReadiness(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("unexpected write %s", r.Method)
		}
		switch r.URL.Path {
		case "/api/whoami":
			fmt.Fprint(w, `{"user":{"id":9,"account":{"id":7}}}`)
		case "/api/instances":
			fmt.Fprint(w, `{"instances":[{"id":12},{"id":13}],"meta":{"total":2}}`)
		case "/api/instances/12", "/api/instances/13":
			id := 12
			if r.URL.Path == "/api/instances/13" {
				id = 13
			}
			fmt.Fprintf(w, `{"instance":{"id":%[1]d,"status":"running","accountId":7,"cloud":{"id":1},"config":{"resourcePoolId":"pool-3"},
 "containers":[1],"containerDetails":[{"id":1,"server":{"id":8,"interfaces":[{"primaryInterface":true,"network":{"id":%[2]d},"ipAddress":"10.0.0.8","ipv6Address":null,"publicIpAddress":null,"publicIpv6Address":null}],"volumes":[{"id":%[3]d,"rootVolume":true}]}}],
 "volumes":[{"id":%[3]d,"rootVolume":true}]}}`, id, id+10, id+20)
		case "/api/networks/22", "/api/networks/23":
			fmt.Fprintf(w, `{"network":{"id":%s,"zone":{"id":1},"zonePool":{"id":3},"labels":[],"visibility":"private","assignPublicIp":false}}`, strings.TrimPrefix(r.URL.Path, "/api/networks/"))
		case "/api/networks/routers":
			fmt.Fprint(w, `{"networkRouters":[],"meta":{"total":0}}`)
		case "/api/backups/restores":
			fmt.Fprint(w, `{"restores":[],"meta":{"total":0,"size":0,"offset":0}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c := govClient(t, srv.URL)
	c.httpClient.Transport = srv.Client().Transport
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	d := RecoveryDrill{Key: key, TenantID: 7, ProjectID: 3, InstanceID: 12, NetworkID: 22, BackupID: 42, ReviewID: "review-2026-0012", CaptureDir: filepath.Join(dir, "capture")}
	archive := []byte("PGDMPfixture")
	obs := drillObservation{SHA256: strings.Repeat("a", 64), Transactions: 4, RecoveredThrough: time.Now().UTC(), ArchiveSHA256: fmt.Sprintf("%x", sha256.Sum256(archive))}
	d.Adapter = func(_ context.Context, op string, id int64, nonce, path string) ([]byte, error) {
		if op == "capture" {
			if err := os.WriteFile(path, archive, 0600); err != nil {
				return nil, err
			}
		}
		obs.InstanceID = id
		obs.Nonce = nonce
		return json.Marshal(obs)
	}
	if err := c.RunRecoveryDrill(t.Context(), "capture", d); err != nil {
		t.Fatal(err)
	}
	d.InstanceID, d.NetworkID, d.OutputDir = 13, 23, filepath.Join(dir, "mismatch")
	obs.Transactions--
	if err := c.RunRecoveryDrill(t.Context(), "restore", d); err == nil {
		t.Fatal("accepted a missing transaction")
	}
	if entries, err := os.ReadDir(d.OutputDir); err != nil || len(entries) != 0 {
		t.Fatal("expected no signed evidence on mismatch")
	}
	obs.Transactions++
	d.OutputDir = filepath.Join(dir, "verified")
	if err := c.RunRecoveryDrill(t.Context(), "restore", d); err != nil {
		t.Fatal(err)
	}
	got, err := c.ReviewRecoveryReadiness(t.Context(), RecoveryReadinessPolicy{InstanceID: 12, BackupID: d.BackupID, ReviewID: d.ReviewID,
		EvidencePublicKey: base64.RawURLEncoding.EncodeToString(pub), BackupRecordFile: filepath.Join(d.OutputDir, "backup.jws"),
		DrillRecordFile: filepath.Join(d.OutputDir, "drill.jws"), MaxRPOMinutes: 15, MaxRTOMinutes: 60, MaxDrillAgeDays: 1})
	if err != nil || !got.Ready {
		t.Fatalf("drill evidence: %+v, %v", got, err)
	}
}
