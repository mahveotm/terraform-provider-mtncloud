package client

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRecoveryReadinessUsesConsistentPoint(t *testing.T) {
	dir := t.TempDir()
	var deletes atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete && r.URL.Path == "/api/instances/12" {
			if deletes.Add(1) == 1 {
				// A rate-limit delay must not let a second attempt reuse
				// the earlier authorization after evidence is withdrawn.
				if err := os.Remove(filepath.Join(dir, "backup")); err != nil {
					t.Error(err)
				}
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if r.Method != http.MethodGet {
			t.Errorf("unexpected write %s", r.Method)
		}
		switch r.URL.Path {
		case "/api/whoami":
			fmt.Fprint(w, `{"user":{"id":9,"account":{"id":7}}}`)
		case "/api/instances/12":
			if deletes.Load() >= 2 {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, `{"instance":{"id":12,"status":"running","accountId":7,"cloud":{"id":1},"config":{"resourcePoolId":"pool-3"},
    "containers":[1],"containerDetails":[{"id":1,"server":{"id":8,"volumes":[{"id":5,"rootVolume":false},{"id":4,"rootVolume":true}]}}],
    "volumes":[{"id":4,"rootVolume":true},{"id":5,"rootVolume":false}]}}`)
		case "/api/backups/restores":
			fmt.Fprint(w, `{"restores":[],"meta":{"total":0,"offset":0,"size":0}}`)
		default:
			t.Errorf("unexpected GET %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c := govClient(t, srv.URL)
	c.httpClient.Transport = srv.Client().Transport
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	write := func(file, kind string, record any) {
		t.Helper()
		b, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		input := encode([]byte(`{"alg":"Ed25519","typ":"`+kind+`"}`)) + "." + encode(b)
		if err := os.WriteFile(file, []byte(input+"."+encode(ed25519.Sign(key, []byte(input)))), 0600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	ok := true
	scope := recoveryScope{ConsoleOrigin: srv.URL, TenantID: 7, ProjectID: 3, InstanceID: 12, VolumeIDs: []int64{5, 4}, BackupID: 42,
		PointID: "previous", ReviewID: "review-2026-0012", IssuedAt: now, ExpiresAt: now.Add(time.Hour)}
	p := RecoveryReadinessPolicy{InstanceID: 12, BackupID: 42, MaxRPOMinutes: 15, MaxRTOMinutes: 60, MaxDrillAgeDays: 7,
		EvidencePublicKey: encode(pub), ReviewID: scope.ReviewID, BackupRecordFile: filepath.Join(dir, "backup"), DrillRecordFile: filepath.Join(dir, "drill")}
	digest := strings.Repeat("a", 64)
	write(p.DrillRecordFile, drillRecordType, drillRecord{recoveryScope: scope, TargetInstanceID: 19, Isolated: &ok, ApplicationReadOK: &ok,
		ExpectedSHA256: digest, RestoredSHA256: digest, RecoveredThrough: now.Add(-70 * time.Minute), InterruptedAt: now.Add(-time.Hour), ValidatedAt: now.Add(-time.Minute)})
	scope.PointID = "latest"
	b := backupRecord{recoveryScope: scope, Successful: &ok, Independent: &ok, ConsistentAt: now.Add(-time.Minute)}
	write(p.BackupRecordFile, backupRecordType, b)
	r, err := c.ReviewRecoveryReadiness(t.Context(), p)
	if err != nil || !r.Ready || r.ObservedRPOMinutes != 10 || r.ObservedRTOMinutes != 59 {
		t.Fatalf("fresh evidence: %+v, %v", r, err)
	}
	// Newly signed evidence for stale data must fail, even just past the limit.
	b.ConsistentAt = now.Add(-15*time.Minute - time.Second)
	write(p.BackupRecordFile, backupRecordType, b)
	r, err = c.ReviewRecoveryReadiness(t.Context(), p)
	if err != nil || r.Ready || !r.Complete || !slices.Equal(r.Violations, []string{"backup_too_old"}) {
		t.Fatalf("stale evidence: %+v, %v", r, err)
	}
	if err := c.DeleteProtectedInstanceAndWait(t.Context(), p, "pool-3"); err == nil || !strings.Contains(err.Error(), "backup_too_old") || deletes.Load() != 0 {
		t.Fatalf("stale point must block before DELETE: %v", err)
	}
	b.ConsistentAt = now.Add(-time.Minute)
	write(p.BackupRecordFile, backupRecordType, b)
	if err := c.DeleteProtectedInstanceAndWait(t.Context(), p, "pool-3"); err == nil || !strings.Contains(err.Error(), "backup evidence") || deletes.Load() != 1 {
		t.Fatalf("retry must recheck evidence: %v", err)
	}
	write(p.BackupRecordFile, backupRecordType, b)
	if err := c.DeleteProtectedInstanceAndWait(t.Context(), p, "pool-3"); err != nil || deletes.Load() != 2 {
		t.Fatalf("fresh evidence should permit deletion: %v", err)
	}
	// A valid record signed by a different verifier must fail the read.
	other, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	p.EvidencePublicKey = encode(other)
	if _, err := c.ReviewRecoveryReadiness(t.Context(), p); err == nil || !strings.Contains(err.Error(), "invalid recovery record signature") {
		t.Fatal("accepted evidence from an untrusted signer")
	}
}
