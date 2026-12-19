package client

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// RecoveryDrill runs on an independent, trusted verifier. The adapter is
// responsible for authenticating the guest and making a fresh application read.
type RecoveryDrill struct {
	TenantID, ProjectID, InstanceID, NetworkID, BackupID int64
	ReviewID, CaptureDir, OutputDir                      string
	Key                                                  ed25519.PrivateKey
	Adapter                                              func(ctx context.Context, operation string, instance int64, nonce, archive string) ([]byte, error)
}

type drillObservation struct {
	InstanceID       int64     `json:"instance_id"`
	Nonce            string    `json:"nonce"`
	ArchiveSHA256    string    `json:"archive_sha256"`
	SHA256           string    `json:"sha256"`
	Transactions     int64     `json:"transactions"`
	RecoveredThrough time.Time `json:"recovered_through"`
}

// The signed handoff lets a runner provision the target after capture. The
// archive digest is the point ID. Captures cannot be used as v1 receipts.
type drillCapture struct {
	recoveryScope
	SourceNetworkID  int64     `json:"source_network_id"`
	SHA256           string    `json:"sha256"`
	Transactions     int64     `json:"transactions"`
	RecoveredThrough time.Time `json:"recovered_through"`
}

const captureRecordType = "mtncloud-capture-v1+jws"

func signRecoveryRecord(key ed25519.PrivateKey, kind string, record any) ([]byte, error) {
	payload, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	enc := base64.RawURLEncoding.EncodeToString
	input := enc([]byte(`{"alg":"Ed25519","typ":"`+kind+`"}`)) + "." + enc(payload)
	compact := input + "." + enc(ed25519.Sign(key, []byte(input)))
	if len(compact) > 64<<10 {
		return nil, errors.New("recovery record exceeds 64 KiB")
	}
	return []byte(compact), nil
}

func archiveDigest(path string) (string, error) {
	invalid := errors.New("expected a private, nonempty PostgreSQL custom archive")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() <= 5 {
		return "", invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return "", invalid
	}
	defer f.Close()
	h := sha256.New()
	var header [5]byte
	if _, err := io.ReadFull(io.TeeReader(f, h), header[:]); err != nil || string(header[:]) != "PGDMP" {
		return "", invalid
	}
	if n, err := io.Copy(h, f); err != nil || n+5 != info.Size() {
		return "", invalid
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (d RecoveryDrill) loadCapture(vm *DrillScope, archive string) (*drillCapture, error) {
	var capture drillCapture
	pub := base64.RawURLEncoding.EncodeToString(d.Key.Public().(ed25519.PublicKey))
	if _, err := verifyRecoveryRecord(filepath.Join(d.CaptureDir, "capture.jws"), pub, captureRecordType, &capture); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	policy := RecoveryReadinessPolicy{InstanceID: capture.InstanceID, BackupID: d.BackupID, ReviewID: d.ReviewID}
	if !capture.matches(vm.ConsoleOrigin, policy) || capture.TenantID != vm.TenantID || capture.ProjectID != vm.ProjectID ||
		len(capture.VolumeIDs) != 1 || capture.InstanceID <= 0 || capture.InstanceID == vm.InstanceID || capture.SourceNetworkID <= 0 || capture.SourceNetworkID == vm.NetworkID ||
		!capture.validTimes(capture.RecoveredThrough, now) || !now.Before(capture.ExpiresAt) ||
		!recoveryDigest.MatchString(capture.SHA256) || capture.Transactions <= 0 ||
		slices.ContainsFunc(vm.VolumeIDs, func(id int64) bool { return slices.Contains(capture.VolumeIDs, id) }) {
		return nil, errors.New("capture expired, invalid, outside review scope or overlaps the restore target")
	}
	if digest, err := archiveDigest(archive); err != nil || digest != capture.PointID {
		return nil, errors.New("archive does not match signed capture")
	}
	return &capture, nil
}

// RunRecoveryDrill publishes both v1 records only after a matching restore.
// The synthetic interruption starts when the independent capture is sealed.
func (c *Client) RunRecoveryDrill(ctx context.Context, operation string, d RecoveryDrill) error {
	if (operation != "capture" && operation != "restore") || d.BackupID <= 0 || !recoveryReviewID.MatchString(d.ReviewID) ||
		len(d.Key) != ed25519.PrivateKeySize || d.Adapter == nil || !filepath.IsAbs(d.CaptureDir) || operation == "restore" && !filepath.IsAbs(d.OutputDir) {
		return errors.New("invalid drill operation, review, backup series, signer, adapter or directory")
	}
	inspect := func() (*DrillScope, error) {
		return c.InspectDrillVM(ctx, d.TenantID, d.ProjectID, d.InstanceID, d.NetworkID)
	}
	vm, err := inspect()
	if err != nil {
		return err
	}
	// A single-DB exercise cannot attest to coverage of additional disks.
	if len(vm.VolumeIDs) != 1 {
		return errors.New("PostgreSQL drill requires a single-disk VM")
	}
	archive := filepath.Join(d.CaptureDir, "database.dump")
	var source *drillCapture
	dir := d.CaptureDir
	if operation == "restore" {
		source, err = d.loadCapture(vm, archive)
		if err != nil {
			return err
		}
		dir = d.OutputDir
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return errors.New("drill requires a new private destination directory")
	}
	var challenge [16]byte
	rand.Read(challenge[:])
	nonce := hex.EncodeToString(challenge[:])
	raw, err := d.Adapter(ctx, operation, vm.InstanceID, nonce, archive)
	if err != nil {
		return fmt.Errorf("%s adapter failed: %w", operation, err)
	}
	validated := time.Now().UTC()
	var obs drillObservation
	if len(raw) > 4096 || !recoveryObject(base64.RawURLEncoding.EncodeToString(raw), &obs) ||
		obs.InstanceID != vm.InstanceID || obs.Nonce != nonce || obs.Transactions <= 0 || !recoveryDigest.MatchString(obs.SHA256) ||
		obs.RecoveredThrough.IsZero() || obs.RecoveredThrough.After(validated) {
		return errors.New("invalid or stale application observation")
	}
	digest, err := archiveDigest(archive)
	if err != nil || digest != obs.ArchiveSHA256 {
		return errors.New("adapter and verifier disagree on the PostgreSQL archive")
	}
	after, err := inspect()
	if err != nil {
		return err
	}
	if after.ConsoleOrigin != vm.ConsoleOrigin || !slices.Equal(after.VolumeIDs, vm.VolumeIDs) {
		return errors.New("VM scope changed during the drill")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	now := time.Now().UTC()
	if now.Before(validated) {
		return errors.New("verifier clock moved backwards")
	}
	if source == nil {
		capture := drillCapture{
			recoveryScope: recoveryScope{ConsoleOrigin: vm.ConsoleOrigin, TenantID: vm.TenantID, ProjectID: vm.ProjectID, InstanceID: vm.InstanceID,
				VolumeIDs: vm.VolumeIDs, BackupID: d.BackupID, PointID: digest, ReviewID: d.ReviewID, IssuedAt: now, ExpiresAt: now.Add(24 * time.Hour)},
			SourceNetworkID: vm.NetworkID, SHA256: obs.SHA256, Transactions: obs.Transactions, RecoveredThrough: obs.RecoveredThrough.UTC(),
		}
		data, err := signRecoveryRecord(d.Key, captureRecordType, capture)
		if err != nil {
			return err
		}
		return writeReceipt(dir, "capture.jws", data)
	}
	if source.PointID != digest || source.SHA256 != obs.SHA256 || source.Transactions != obs.Transactions ||
		!source.RecoveredThrough.Equal(obs.RecoveredThrough) || validated.Before(source.IssuedAt) || !now.Before(source.ExpiresAt) {
		return errors.New("restore differs from the capture or the drill window has elapsed")
	}
	return source.publish(d, obs, validated, now)
}

func (s drillCapture) publish(d RecoveryDrill, restored drillObservation, validated, now time.Time) error {
	ok := true
	backup := backupRecord{recoveryScope: s.recoveryScope, ConsistentAt: s.RecoveredThrough, Successful: &ok, Independent: &ok}
	drill := drillRecord{recoveryScope: s.recoveryScope, TargetInstanceID: d.InstanceID, Isolated: &ok, ExpectedSHA256: s.SHA256,
		RestoredSHA256: restored.SHA256, ApplicationReadOK: &ok, InterruptedAt: s.IssuedAt, RecoveredThrough: restored.RecoveredThrough.UTC(), ValidatedAt: validated}
	drill.IssuedAt = now
	b, err := signRecoveryRecord(d.Key, backupRecordType, backup)
	if err != nil {
		return err
	}
	r, err := signRecoveryRecord(d.Key, drillRecordType, drill)
	if err != nil {
		return err
	}
	if err := writeReceipt(d.OutputDir, "backup.jws", b); err != nil {
		return err
	}
	if err := writeReceipt(d.OutputDir, "drill.jws", r); err != nil {
		_ = os.Remove(filepath.Join(d.OutputDir, "backup.jws"))
		return err
	}
	return nil
}

func writeReceipt(dir, name string, data []byte) error {
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(path)
	}
	return err
}
