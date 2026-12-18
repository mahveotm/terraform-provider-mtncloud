package client

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

type LBCondition struct {
	Type, Value string
	Compare     string `json:"compare_type"`
	Enabled     bool   `json:"admin_state_up"`
	Invert      bool
}

type LBRoute struct {
	Action      string
	Position    int64
	URL         string        `json:"redirect_url"`
	Destination string        `json:"redirect_pool_id"`
	Rules       []LBCondition `json:"rules_expanded"`
	RuleError   string        `json:"rules_error"`
}

func (r LBRoute) ValidRules() bool {
	if r.RuleError != "" || len(r.Rules) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, rule := range r.Rules {
		supported := rule.Type == "HOST_NAME" && rule.Compare == "EQUAL_TO" || rule.Type == "PATH" && rule.Compare == "STARTS_WITH"
		if seen[rule.Type] || !rule.Enabled || rule.Invert || rule.Value == "" || !supported {
			return false
		}
		seen[rule.Type] = true
	}
	return true
}

func (r LBRoute) payload(name string) map[string]any {
	rules := []map[string]any{}
	for _, v := range r.Rules {
		rules = append(rules, map[string]any{"type": v.Type, "compareType": v.Compare, "value": v.Value, "adminStateUp": true, "invert": false})
	}
	m := map[string]any{"name": name, "position": r.Position, "action": r.Action, "rules": rules, "adminStateUp": true}
	if r.URL != "" {
		m["redirectUrl"] = r.URL
	}
	if r.Destination != "" {
		m["redirectPoolId"] = r.Destination
	}
	return m
}

func (r LBRoute) matches(x LBRoute) bool {
	if !x.ValidRules() || r.Position != x.Position || r.Action != x.Action || r.URL != x.URL || r.Destination != x.Destination || len(r.Rules) != len(x.Rules) {
		return false
	}
	for _, v := range r.Rules {
		if !slices.Contains(x.Rules, v) {
			return false
		}
	}
	return true
}

func (ref LBRef) policies(lb *LBObject) ([]LBObject, error) {
	l, err := findLB(lb.Listeners, ref.ListenerID)
	if err != nil || l == nil {
		return nil, err
	}
	if l.PolicyError != "" || l.Policies == nil {
		return nil, fmt.Errorf("listener policies unavailable")
	}
	return l.Policies, nil
}

// A group is removed by selector, never by the individual member address.
// Require complete group tags and a stable membership before removal.
func (ref LBRef) group(lb *LBObject) (*LBObject, error) {
	p, err := findLB(lb.Pools, ref.PoolID)
	if err != nil || p == nil {
		return nil, err
	}
	if p.Members == nil {
		return nil, fmt.Errorf("pool membership unavailable")
	}
	var out *LBObject
	seen := map[string]bool{}
	tag := "morpheus:group:" + strings.TrimPrefix(ref.ID, "instance:")
	for _, v := range p.Members {
		if v.Tags == nil || v.ID == "" || seen[v.ID] {
			return nil, fmt.Errorf("incomplete pool member identity")
		}
		seen[v.ID] = true
		if !slices.Contains(v.Tags, tag) {
			continue
		}
		if v.Backup == nil || *v.Backup || !v.enabledPresent || !v.weightPresent || v.Port <= 0 || v.Address == "" || v.Status != "ACTIVE" || !v.Enabled {
			return nil, fmt.Errorf("member settings unavailable or inactive")
		}
		if out == nil {
			out = &LBObject{ID: ref.ID, Port: v.Port, Weight: v.Weight, Enabled: true, enabledPresent: true, Status: "ACTIVE"}
		}
		if out.Port != v.Port || out.Weight != v.Weight {
			return nil, fmt.Errorf("group members have inconsistent ports or weights")
		}
		out.Members = append(out.Members, v)
	}
	return out, nil
}

func groupKey(id string) (string, string) {
	if strings.HasPrefix(id, "instance:") {
		return "instanceId", strings.TrimPrefix(id, "instance:")
	}
	return "clusterGroup", id
}

func (ref LBRef) checkCreate(ctx context.Context, c *Client, s LBSpec) error {
	lb, err := c.lbSnapshot(ctx, ref)
	if err != nil {
		return err
	}
	if lb == nil || lb.Status != "ACTIVE" {
		return fmt.Errorf("active load balancer required")
	}
	if ref.Kind == "group" {
		p, e := findLB(lb.Pools, ref.PoolID)
		if e != nil || p == nil {
			return fmt.Errorf("pool not found")
		}
		g, e := ref.group(lb)
		if e != nil {
			return e
		}
		if g != nil {
			return fmt.Errorf("backend group already exists in this pool")
		}
		return nil
	}
	policies, e := ref.policies(lb)
	if e != nil {
		return e
	}
	listener, _ := findLB(lb.Listeners, ref.ListenerID)
	if listener == nil || (listener.Protocol != "HTTP" && listener.Protocol != "TERMINATED_HTTPS") {
		return fmt.Errorf("HTTP or terminated HTTPS listener required")
	}
	if policies == nil || s.Position != int64(len(policies)+1) {
		return fmt.Errorf("append policies in order using depends_on, next position is %d", len(policies)+1)
	}
	if s.Destination != "" {
		pool, e := findLB(lb.Pools, s.Destination)
		if e != nil || pool == nil || pool.Protocol != "HTTP" {
			return fmt.Errorf("target must be an HTTP pool on this load balancer")
		}
	}
	return nil
}

// Check identity, settings and order against the same final snapshot.
func (ref LBRef) canDeletePolicy(lb *LBObject, input LBSpec) bool {
	rows, err := ref.policies(lb)
	if err != nil || len(rows) == 0 {
		return false
	}
	seen := map[int64]bool{}
	matched := false
	for _, row := range rows {
		if row.ID == "" || row.Position < 1 || row.Position > int64(len(rows)) || seen[row.Position] {
			return false
		}
		seen[row.Position] = true
		if row.ID == ref.ID {
			if matched || row.Status != "ACTIVE" || row.Position != int64(len(rows)) || !input.matches(ref.Kind, &row) {
				return false
			}
			matched = true
		}
	}
	return matched
}
