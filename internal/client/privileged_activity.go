package client

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ActivityEvent deliberately excludes names, messages, and event payloads.
type ActivityEvent struct {
	ID           string
	Timestamp    time.Time
	ActivityType string
	ActorID      int64
	ObjectType   string
	ObjectID     int64
	Success      *bool
}

type ActivityReview struct {
	TenantID       int64
	Start, End     time.Time
	Events         []ActivityEvent
	Unresolved     []string
	EvidenceSHA256 string `json:"-"`
}

type activityRow struct {
	ID           string `json:"_id"`
	TS           string
	ActivityType string
	User         struct{ ID int64 }
	ObjectType   string
	ObjectID     int64
	Success      *bool
}

type activityPage struct {
	Activity []activityRow
	Meta     struct{ Offset, Size, Max, Total *int }
}

// ReviewActivity checks a closed interval of the caller-visible activity feed.
// The API reports neither a tenant on each event nor the actor's privileges.
func (c *Client) ReviewActivity(ctx context.Context, tenantID int64, start, end string) (*ActivityReview, error) {
	from, errStart := time.Parse(time.RFC3339, start)
	to, errEnd := time.Parse(time.RFC3339, end)
	if errStart != nil || errEnd != nil || !from.Before(to) || to.After(time.Now()) {
		return nil, fmt.Errorf("start and end must be RFC 3339 timestamps with start before end and end no later than now")
	}
	scoped, err := c.reviewTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	review := &ActivityReview{TenantID: tenantID, Start: from.UTC(), End: to.UTC(), Events: []ActivityEvent{}}
	gaps := map[string]bool{}
	seen := map[string]bool{}
	const limit = 1000
	query := map[string]string{
		"start": review.Start.Format(time.RFC3339Nano), "end": review.End.Format(time.RFC3339Nano),
		"sort": "ts", "order": "asc", "max": "500",
	}
	var firstTotal int
	var remainingTotal bool
	for offset, page := 0, 0; ; page++ {
		if page == 20 {
			gaps["page_limit"] = true
			break
		}
		query["offset"] = strconv.Itoa(offset)
		var p activityPage
		if err := scoped.get(ctx, "/activity", query, &p); err != nil {
			return nil, fmt.Errorf("cannot read MTN activity for the specified interval")
		}
		m, n := p.Meta, len(p.Activity)
		// Bad page metadata prevents further paging, but individual events
		// already received still count towards reconciliation.
		for _, raw := range p.Activity[:min(n, 500, limit-offset)] {
			review.addEvent(raw, seen, gaps)
		}
		if p.Activity == nil || m.Offset == nil || *m.Offset != offset || m.Size == nil || *m.Size != n ||
			m.Max == nil || *m.Max < 1 || n > *m.Max || n > 500 || m.Total == nil || *m.Total < 0 {
			gaps["invalid_page"] = true
			break
		}

		// MTN reports the number remaining from this offset. Also accept a
		// fixed total, but never use the decreasing value as the stopping point.
		if page == 0 {
			firstTotal = *m.Total
			if firstTotal >= limit {
				gaps["event_limit"] = true
			}
		}
		if page == 1 {
			remainingTotal = *m.Total == firstTotal-offset
		}
		expected := firstTotal
		if remainingTotal {
			expected -= offset
		}
		if *m.Total != expected || offset+n > firstTotal || n == 0 && offset < firstTotal {
			gaps["inconsistent_total"] = true
			break
		}
		offset += n
		if offset >= min(firstTotal, limit) {
			break
		}
	}
	review.Unresolved = slices.AppendSeq([]string{}, maps.Keys(gaps))
	slices.Sort(review.Unresolved)
	slices.SortFunc(review.Events, func(a, b ActivityEvent) int {
		if cmp := a.Timestamp.Compare(b.Timestamp); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})
	evidence, err := json.Marshal(review)
	if err != nil {
		return nil, fmt.Errorf("cannot encode activity evidence")
	}
	review.EvidenceSHA256 = fmt.Sprintf("%x", sha256.Sum256(evidence))
	return review, nil
}

func (review *ActivityReview) addEvent(raw activityRow, seen, gaps map[string]bool) {
	ts, err := time.Parse(time.RFC3339, raw.TS)
	if err != nil {
		// MTN returns compact numeric offsets such as +0000.
		ts, err = time.Parse("2006-01-02T15:04:05-0700", raw.TS)
	}
	if err != nil || ts.Before(review.Start) || ts.After(review.End) {
		gaps["invalid_or_outside_window"] = true
		return
	}
	if !cloudUUID.MatchString(raw.ID) {
		gaps["invalid_event_id"] = true
		return
	}
	if seen[raw.ID] {
		gaps["duplicate_event"] = true
		return
	}
	seen[raw.ID] = true
	if i := len(review.Events); i > 0 && ts.Before(review.Events[i-1].Timestamp) {
		gaps["unstable_order"] = true
	}
	event := ActivityEvent{ID: raw.ID, Timestamp: ts.UTC(), Success: raw.Success}
	if raw.Success == nil {
		gaps["missing_outcome"] = true
	}
	if raw.User.ID > 0 {
		event.ActorID = raw.User.ID
	} else {
		gaps["missing_actor"] = true
	}
	switch raw.ActivityType {
	case "Admin", "Alert", "Provisioning":
		event.ActivityType = raw.ActivityType
	default:
		gaps["unrecognized_activity_type"] = true
	}
	switch raw.ObjectType {
	case "ComputeServer", "Instance", "MonitorCheck", "User", "UserGroup":
		event.ObjectType = raw.ObjectType
		if raw.ObjectID > 0 {
			event.ObjectID = raw.ObjectID
		}
	case "":
	default:
		gaps["unrecognized_object_type"] = true
	}
	if event.ObjectID == 0 {
		gaps["missing_object"] = true
	}
	review.Events = append(review.Events, event)
}
