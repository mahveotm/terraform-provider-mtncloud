package client

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"time"
)

type RecoveryReadinessPolicy struct {
	InstanceID, BackupID                                           int64
	MaxRPOMinutes, MaxRTOMinutes, MaxDrillAgeDays                  int64
	ReviewID, EvidencePublicKey, BackupRecordFile, DrillRecordFile string
}

type RecoveryReadiness struct {
	Ready, Complete                                          bool
	BackupAgeMinutes, ObservedRPOMinutes, ObservedRTOMinutes int64
	BackupConsistentAt, DrillValidatedAt                     time.Time
	Violations, Unresolved                                   []string
	EvidenceSHA256                                           string
}

// The backup ID identifies an external backup series. A historical drill
// can exercise a different point in that series from the latest backup.
type recoveryScope struct {
	ConsoleOrigin string    `json:"console_origin"`
	TenantID      int64     `json:"tenant_id"`
	ProjectID     int64     `json:"project_id"`
	InstanceID    int64     `json:"instance_id"`
	VolumeIDs     []int64   `json:"volume_ids"`
	BackupID      int64     `json:"backup_id"`
	PointID       string    `json:"point_id"`
	ReviewID      string    `json:"review_id"`
	IssuedAt      time.Time `json:"issued_at"`
	ExpiresAt     time.Time `json:"expires_at"`
}

type backupRecord struct {
	recoveryScope
	ConsistentAt time.Time `json:"consistent_at"`
	Successful   *bool     `json:"successful"`
	Independent  *bool     `json:"independent"`
}

type drillRecord struct {
	recoveryScope
	TargetInstanceID  int64     `json:"target_instance_id"`
	Isolated          *bool     `json:"isolated"`
	ExpectedSHA256    string    `json:"expected_sha256"`
	RestoredSHA256    string    `json:"restored_sha256"`
	ApplicationReadOK *bool     `json:"application_read_ok"`
	InterruptedAt     time.Time `json:"interrupted_at"`
	RecoveredThrough  time.Time `json:"recovered_through"`
	ValidatedAt       time.Time `json:"validated_at"`
}

const (
	backupRecordType = "mtncloud-backup-v1+jws"
	drillRecordType  = "mtncloud-drill-v1+jws"
)

var (
	recoveryReviewID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	recoveryDigest   = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

func (s *recoveryScope) matches(origin string, p RecoveryReadinessPolicy) bool {
	slices.Sort(s.VolumeIDs)
	return s.ConsoleOrigin == origin && s.TenantID > 0 && s.ProjectID > 0 &&
		s.InstanceID == p.InstanceID && s.BackupID == p.BackupID && s.ReviewID == p.ReviewID &&
		accessTokenPart.MatchString(s.PointID) && len(s.VolumeIDs) > 0 && s.VolumeIDs[0] > 0 &&
		len(slices.Compact(s.VolumeIDs)) == len(s.VolumeIDs)
}

func (s *recoveryScope) validTimes(at, now time.Time) bool {
	return !at.IsZero() && !s.IssuedAt.Before(at) && !s.IssuedAt.After(now) && s.ExpiresAt.After(s.IssuedAt)
}

// The tested role could not read /servers/{id}. The instance detail
// returned both disk lists. Require independent agreement on the root and
// the entire set, including any extra disks visible only on the server.
type recoveryDisk struct {
	ID         int64
	RootVolume *Flag
}

type recoveryInventory struct {
	Volumes          []recoveryDisk
	ContainerDetails []struct {
		ID     int64
		Server struct{ Volumes []recoveryDisk }
	}
}

func (v recoveryInventory) covers(ids []int64) bool {
	if len(v.ContainerDetails) != 1 {
		return false
	}
	var root int64
	for _, disks := range [][]recoveryDisk{v.Volumes, v.ContainerDetails[0].Server.Volumes} {
		var current int64
		observed := make([]int64, 0, len(disks))
		for _, disk := range disks {
			if disk.ID <= 0 || disk.RootVolume == nil {
				return false
			}
			if *disk.RootVolume {
				if current != 0 {
					return false
				}
				current = disk.ID
			}
			observed = append(observed, disk.ID)
		}
		slices.Sort(observed)
		if current == 0 || root != 0 && root != current || !slices.Equal(observed, ids) {
			return false
		}
		root = current
	}
	return true
}

func (p RecoveryReadinessPolicy) verifyRecords(backup *backupRecord, drill *drillRecord) (string, error) {
	bHash, err := verifyRecoveryRecord(p.BackupRecordFile, p.EvidencePublicKey, backupRecordType, backup)
	if err != nil {
		return "", fmt.Errorf("backup evidence: %w", err)
	}
	dHash, err := verifyRecoveryRecord(p.DrillRecordFile, p.EvidencePublicKey, drillRecordType, drill)
	if err != nil {
		return "", fmt.Errorf("drill evidence: %w", err)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(bHash+"."+dHash))), nil
}

// ReviewRecoveryReadiness verifies external evidence without initiating a
// backup or restore. MTN returned empty results and restores during the
// pilot. Neither a job assignment nor a completion time proves data freshness.
func (c *Client) ReviewRecoveryReadiness(ctx context.Context, p RecoveryReadinessPolicy) (*RecoveryReadiness, error) {
	return c.reviewRecoveryReadiness(ctx, p, 0, nil)
}

func (c *Client) reviewRecoveryReadiness(ctx context.Context, p RecoveryReadinessPolicy, project int64, held *instanceRecovery) (*RecoveryReadiness, error) {
	if p.InstanceID <= 0 || p.BackupID <= 0 || !recoveryReviewID.MatchString(p.ReviewID) ||
		p.MaxRPOMinutes < 1 || p.MaxRPOMinutes > 5256000 || p.MaxRTOMinutes < 1 || p.MaxRTOMinutes > 5256000 ||
		p.MaxDrillAgeDays < 1 || p.MaxDrillAgeDays > 3650 {
		return nil, fmt.Errorf("invalid recovery review scope or time limits")
	}
	var backup backupRecord
	var drill drillRecord
	digest, err := p.verifyRecords(&backup, &drill)
	if err != nil {
		return nil, err
	}
	origin, err := placementOrigin(c.baseURL)
	if err != nil || !backup.matches(origin, p) || !drill.matches(origin, p) ||
		backup.TenantID != drill.TenantID || backup.ProjectID != drill.ProjectID || project != 0 && backup.ProjectID != project ||
		!slices.Equal(backup.VolumeIDs, drill.VolumeIDs) {
		return nil, fmt.Errorf("recovery evidence does not match the requested review or source")
	}
	scoped := c
	if held == nil {
		scoped, err = c.reviewTenant(ctx, backup.TenantID)
		if err != nil {
			return nil, err
		}
	} else if c.session.reviewPrincipal == nil || c.expectedTenantID != backup.TenantID {
		return nil, fmt.Errorf("recovery evidence does not match the deletion session")
	}
	var disks recoveryInventory
	vm, err := scoped.reviewInstance(ctx, p.InstanceID, backup.ProjectID, &disks)
	if err != nil {
		return nil, err
	}

	r := &RecoveryReadiness{Violations: []string{}, Unresolved: []string{}}
	if (vm.Status != "running" && vm.Status != "stopped") || len(vm.Containers) != 1 || vm.Containers[0] <= 0 ||
		len(disks.ContainerDetails) != 1 || disks.ContainerDetails[0].ID != vm.Containers[0] || vm.server.ID <= 0 {
		r.Unresolved = append(r.Unresolved, "instance_unverified")
	}
	if !disks.covers(backup.VolumeIDs) {
		r.Unresolved = append(r.Unresolved, "volume_coverage_unverified")
	}
	// Reuse the per-VM rollback guard. Never wait behind a long mutation
	// or mistake a locally submitted restore for an idle instance.
	guard := scoped.recovery.instance(p.InstanceID)
	if held != guard && !guard.TryLock() {
		r.Unresolved = append(r.Unresolved, "recovery_in_progress")
	} else {
		err = guard.idle(ctx, scoped, p.InstanceID)
		if held != guard {
			guard.Unlock()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			r.Unresolved = append(r.Unresolved, "restore_idle_unverified")
		}
	}

	// Protection must also notice a receipt withdrawn or changed while
	// the console was responding, including during rate-limit delays.
	if project != 0 {
		current, err := p.verifyRecords(&backupRecord{}, &drillRecord{})
		if err != nil {
			return nil, err
		}
		if current != digest {
			return nil, fmt.Errorf("recovery evidence changed during verification")
		}
	}
	// Evaluate after the last read so a retry cannot extend validity.
	if err := r.evaluate(p, backup, drill, time.Now().UTC()); err != nil {
		return nil, err
	}
	r.EvidenceSHA256 = digest
	return r, nil
}

// Round up: even a fractional minute over the limit must fail. Avoid adding
// to a possibly saturated duration for records with ancient timestamps.
func recoveryMinutes(d time.Duration) int64 {
	if d == 0 {
		return 0
	}
	return int64((d-1)/time.Minute) + 1
}

func (r *RecoveryReadiness) evaluate(p RecoveryReadinessPolicy, b backupRecord, d drillRecord, now time.Time) error {
	if !b.validTimes(b.ConsistentAt, now) || !d.validTimes(d.ValidatedAt, now) ||
		d.RecoveredThrough.IsZero() || d.RecoveredThrough.After(d.InterruptedAt) || d.InterruptedAt.After(d.ValidatedAt) ||
		b.PointID == d.PointID && !b.ConsistentAt.Equal(d.RecoveredThrough) {
		return fmt.Errorf("missing, future or inconsistent recovery timestamps")
	}
	if d.TargetInstanceID <= 0 || !recoveryDigest.MatchString(d.ExpectedSHA256) || !recoveryDigest.MatchString(d.RestoredSHA256) ||
		b.Successful == nil || b.Independent == nil || d.Isolated == nil || d.ApplicationReadOK == nil {
		return fmt.Errorf("incomplete signed backup or drill record")
	}
	r.BackupConsistentAt = b.ConsistentAt.UTC()
	r.DrillValidatedAt = d.ValidatedAt.UTC()
	r.BackupAgeMinutes = recoveryMinutes(now.Sub(b.ConsistentAt))
	r.ObservedRPOMinutes = recoveryMinutes(d.InterruptedAt.Sub(d.RecoveredThrough))
	r.ObservedRTOMinutes = recoveryMinutes(d.ValidatedAt.Sub(d.InterruptedAt))
	check := func(ok bool, code string) {
		if !ok {
			r.Violations = append(r.Violations, code)
		}
	}
	check(now.Before(b.ExpiresAt), "backup_record_expired")
	check(now.Before(d.ExpiresAt), "drill_record_expired")
	check(*b.Successful, "backup_failed")
	check(*b.Independent, "backup_not_independent")
	check(r.BackupAgeMinutes <= p.MaxRPOMinutes, "backup_too_old")
	check(now.Sub(d.ValidatedAt) <= time.Duration(p.MaxDrillAgeDays)*24*time.Hour, "drill_too_old")
	check(d.TargetInstanceID != p.InstanceID && *d.Isolated, "drill_not_isolated")
	check(d.ExpectedSHA256 == d.RestoredSHA256, "checksum_mismatch")
	check(*d.ApplicationReadOK, "application_read_failed")
	check(r.ObservedRPOMinutes <= p.MaxRPOMinutes, "rpo_exceeded")
	check(r.ObservedRTOMinutes <= p.MaxRTOMinutes, "rto_exceeded")
	r.Complete = len(r.Unresolved) == 0
	r.Ready = r.Complete && len(r.Violations) == 0
	return nil
}
