package client

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Decode only diagnostic metadata. Task output and command bodies can contain
// secrets and must never be included in Terraform errors or state.
type processStep struct {
	ID, InstanceID                                     int64
	Status, Description, Error, Message, StatusMessage string
	ProcessType                                        struct{ Code, Name string }
}

type instanceProcess struct {
	processStep
	DateCreated string
	Events      []processStep
}

func failedStatus(s string) bool {
	return strings.EqualFold(s, "failed") || strings.EqualFold(s, "error")
}

var unsafeDiagnostic = regexp.MustCompile(`(?i)password|passwd|passphrase|token|secret|credential|authorization|bearer|cookie|client[ _-]?key|ssh-|#!|api[ _-]?key|access[ _-]?key|private[ _-]?key|-----BEGIN|://|<[^>]+>|[\x00-\x1f]|[A-Za-z0-9_+/=-]{32,}`)

func diagnosticText(values ...string) string {
	for _, s := range values {
		s = strings.TrimSpace(s)
		if s == "" || unsafeDiagnostic.MatchString(s) {
			continue
		}
		return fmt.Sprintf("%.240s", s)
	}
	return ""
}

func (step processStep) summary() string {
	label := diagnosticText(step.ProcessType.Name, step.ProcessType.Code)
	if desc := diagnosticText(step.Description); desc != "" && !strings.EqualFold(label, desc) {
		if label == "" {
			label = desc
		} else {
			label += " (" + desc + ")"
		}
	}
	detail := diagnosticText(step.Error, step.StatusMessage, step.Message)
	if label == "" {
		return detail
	}
	if detail == "" || detail == label {
		return label
	}
	return label + " — " + detail
}

func newestProcess(rows []instanceProcess, id int64) *instanceProcess {
	var latest *instanceProcess
	var stamp time.Time
	for j := range rows {
		p := &rows[j]
		if p.InstanceID != 0 && p.InstanceID != id {
			continue
		}
		at, _ := time.Parse(time.RFC3339, p.DateCreated)
		if latest == nil || at.After(stamp) || (at.Equal(stamp) && p.ID > latest.ID) {
			latest, stamp = p, at
		}
	}
	return latest
}

func (c *Client) recentProcess(ctx context.Context, id int64) (*instanceProcess, error) {
	var data struct{ Processes []instanceProcess }
	q := map[string]string{"instanceId": strconv.FormatInt(id, 10), "max": "10", "sort": "dateCreated", "direction": "desc"}
	err := c.get(ctx, "/processes", q, &data)
	if err != nil && !optionalReadUnavailable(err) {
		return nil, err
	}
	if err != nil || len(data.Processes) == 0 {
		// Older deployments expose only per-instance history.
		var history struct{ Processes []instanceProcess }
		if fallback := c.get(ctx, fmt.Sprintf("/instances/%d/history", id), nil, &history); fallback != nil {
			if err != nil {
				return nil, err
			}
			return nil, fallback
		}
		return newestProcess(history.Processes, id), nil
	}
	p := newestProcess(data.Processes, id)
	if p == nil || p.ID <= 0 || len(p.Events) > 0 || !failedStatus(p.Status) {
		return p, nil
	}
	var detail struct{ Process instanceProcess }
	if err := c.get(ctx, fmt.Sprintf("/processes/%d", p.ID), nil, &detail); err != nil {
		return p, err
	}
	if detail.Process.ID != p.ID || (detail.Process.InstanceID != 0 && detail.Process.InstanceID != id) {
		return p, fmt.Errorf("process identity mismatch")
	}
	p.Events = detail.Process.Events
	if detail.Process.Error != "" {
		p.Error = detail.Process.Error
	}
	if detail.Process.Message != "" {
		p.Message = detail.Process.Message
	}
	if detail.Process.StatusMessage != "" {
		p.StatusMessage = detail.Process.StatusMessage
	}
	return p, nil
}

// InstanceFailure retains the VM failure even if optional history is denied,
// delayed or malformed. The timeout always respects the caller's deadline.
func (c *Client) InstanceFailure(ctx context.Context, vm *Instance) string {
	ctx, cancel := context.WithTimeout(ctx, optionalReadTimeout)
	defer cancel()
	parts := []string{fmt.Sprintf("instance %d entered %s state", vm.ID, strings.ToLower(vm.Status))}
	if msg := diagnosticText(vm.StatusMsg); msg != "" {
		parts = append(parts, msg)
	}
	p, err := c.recentProcess(ctx, vm.ID)
	if p != nil && failedStatus(p.Status) {
		if p.ID > 0 {
			parts = append(parts, fmt.Sprintf("process %d", p.ID))
		}
		if msg := p.summary(); msg != "" {
			parts = append(parts, msg)
		}
		for _, step := range p.Events {
			if !failedStatus(step.Status) || (step.InstanceID != 0 && step.InstanceID != vm.ID) {
				continue
			}
			if msg := step.summary(); msg != "" {
				parts = append(parts, "failed step "+msg)
				break
			}
		}
	}
	if err != nil {
		parts = append(parts, "process details unavailable ("+optionalReadIssue(err)+")")
	}
	if len(parts) == 1 {
		parts = append(parts, "no failure details reported")
	}
	return strings.Join(parts, ". ") + ". Check the instance activity in MTN Cloud before retrying."
}

// Restrict this diagnostic to the instance history and a known status.
// Process descriptions and task output may contain credentials.
func (c *Client) agentWaitHint(ctx context.Context, id int64) string {
	ctx, cancel := context.WithTimeout(ctx, optionalReadTimeout)
	defer cancel()
	var history struct{ Processes []instanceProcess }
	if err := c.get(ctx, fmt.Sprintf("/instances/%d/history", id), nil, &history); err != nil {
		return ""
	}
	p := newestProcess(history.Processes, id)
	if p == nil || p.ID <= 0 || !strings.EqualFold(p.Status, "Waiting for Agent Connectivity from Server") {
		return ""
	}
	return fmt.Sprintf(" Process %d was waiting for agent connectivity.", p.ID)
}
