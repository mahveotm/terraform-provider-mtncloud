package client

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// LBRef identifies one object in a network editor snapshot. Only network IDs
// are numeric. The other IDs are opaque cloud identifiers.
type LBRef struct {
	ListenerID                       string
	NetworkID                        int64
	Kind, LoadBalancerID, PoolID, ID string
}

type LBObject struct {
	Backup *bool `json:"backup"`
	LBRoute
	Policies                                      []LBObject `json:"l7policies_expanded"`
	PolicyError                                   string     `json:"l7policies_error"`
	TLSRef                                        string     `json:"default_tls_container_ref"`
	ID, Name, Protocol, Address, Type             string
	Enabled                                       bool   `json:"admin_state_up"`
	Status                                        string `json:"provisioning_status"`
	OperatingStatus                               string `json:"operating_status"`
	VIPAddress                                    string `json:"vip_address"`
	VIPSubnetID                                   string `json:"vip_subnet_id"`
	Port                                          int64  `json:"protocol_port"`
	DefaultPoolID                                 string `json:"default_pool_id"`
	Algorithm                                     string `json:"lb_algorithm"`
	Weight, Delay, Timeout                        int64
	MaxRetries                                    int64 `json:"max_retries"`
	Listeners, Pools, Members                     []LBObject
	Tags                                          []string
	HealthMonitor                                 *LBObject
	monitorPresent, enabledPresent, weightPresent bool
}

// MTN omits healthmonitor on a fully expanded pool after deletion.
// Sparse rows cannot establish absence.
func (x *LBObject) monitorKnown() bool {
	return x.monitorPresent || (x.Status == "ACTIVE" && x.Members != nil && x.Listeners != nil && x.Protocol != "" && x.Algorithm != "" && x.enabledPresent)
}

// False and zero are valid member settings and must be present to confirm writes.
func (x *LBObject) UnmarshalJSON(data []byte) error {
	type wire LBObject
	var obj struct {
		wire
		Monitor json.RawMessage `json:"healthmonitor"`
		Enabled *bool           `json:"admin_state_up"`
		Weight  *int64          `json:"weight"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	*x = LBObject(obj.wire)
	if obj.Enabled != nil {
		x.Enabled = *obj.Enabled
		x.enabledPresent = true
	}
	if obj.Weight != nil {
		x.Weight = *obj.Weight
		x.weightPresent = true
	}
	if obj.Monitor != nil {
		x.monitorPresent = true
		return json.Unmarshal(obj.Monitor, &x.HealthMonitor)
	}
	return nil
}

func findLB(objects []LBObject, id string) (*LBObject, error) {
	if objects == nil {
		return nil, fmt.Errorf("load balancer response omitted the requested collection")
	}
	for i := range objects {
		if objects[i].ID == "" {
			return nil, fmt.Errorf("load balancer entry missing ID")
		}
		if objects[i].ID == id {
			return &objects[i], nil
		}
	}
	return nil, nil
}

func (ref LBRef) selectObject(lb *LBObject) (*LBObject, error) {
	switch ref.Kind {
	case "l7policy":
		rows, err := ref.policies(lb)
		if err != nil || rows == nil {
			return nil, err
		}
		return findLB(rows, ref.ID)
	case "group":
		return ref.group(lb)
	case "loadbalancer":
		return lb, nil
	case "listener":
		return findLB(lb.Listeners, ref.ID)
	case "pool":
		return findLB(lb.Pools, ref.ID)
	case "member", "monitor":
		pool, err := findLB(lb.Pools, ref.PoolID)
		if err != nil || pool == nil {
			return nil, err
		}
		if ref.Kind == "member" {
			return findLB(pool.Members, ref.ID)
		}
		if !pool.monitorKnown() || pool.HealthMonitor != nil && pool.HealthMonitor.ID == "" {
			return nil, fmt.Errorf("monitor response missing ID")
		}
		if m := pool.HealthMonitor; m != nil && m.ID == ref.ID {
			return m, nil
		}
		return nil, nil
	}
	return nil, fmt.Errorf("unsupported load balancer object %q", ref.Kind)
}

func (ref LBRef) network() string { return strconv.FormatInt(ref.NetworkID, 10) }

// Confirm disappearance against complete network inventory. Job 404s,
// inaccessible networks and failed plugin reads must never evict state.
func (c *Client) lbAbsent(ctx context.Context, ref LBRef) bool {
	reply, err := c.runLB(ctx, "list", map[string]any{"networkId": ref.network()})
	list := reply.Result
	if err != nil || !list.CanManage || list.LoadBalancers == nil || list.Total == nil || len(list.LoadBalancers) != *list.Total {
		return false
	}
	seen := make(map[string]bool)
	for _, row := range list.LoadBalancers {
		if seen[row.ID] {
			return false
		}
		seen[row.ID] = true
		if row.ID == "" || row.ID == ref.LoadBalancerID {
			return false
		}
	}
	return true
}

func (c *Client) lbSnapshot(ctx context.Context, ref LBRef) (*LBObject, error) {
	reply, err := c.runLB(ctx, "read", map[string]any{"networkId": ref.network(), "lbId": ref.LoadBalancerID})
	if err != nil {
		message := strings.ToLower(reply.Error)
		missing := strings.Contains(message, "not found") || strings.Contains(message, "could not be found") || strings.Contains(message, "404")
		if missing && c.lbAbsent(ctx, ref) {
			return nil, nil
		}
		return nil, err
	}
	lb := reply.Result.LoadBalancer
	if lb == nil || lb.ID != ref.LoadBalancerID || lb.Status == "" {
		return nil, fmt.Errorf("invalid load balancer response for %s", ref.LoadBalancerID)
	}
	return lb, nil
}

func (c *Client) GetLoadBalancerObject(ctx context.Context, ref LBRef) (*LBObject, error) {
	lb, err := c.lbSnapshot(ctx, ref)
	if lb == nil || err != nil {
		return nil, err
	}
	if strings.HasPrefix(lb.Status, "PENDING") {
		return nil, fmt.Errorf("load balancer %s is still %s, retry refresh after it settles", lb.ID, lb.Status)
	}
	obj, err := ref.selectObject(lb)
	if err == nil && obj != nil && (ref.Kind != "loadbalancer" && !obj.enabledPresent || ref.Kind == "member" && !obj.weightPresent) {
		return nil, fmt.Errorf("incomplete settings for %s %s", ref.Kind, ref.ID)
	}
	if err == nil && obj != nil && obj.Status == "" {
		return nil, fmt.Errorf("missing provisioning status for %s %s", ref.Kind, ref.ID)
	}
	return obj, err
}

func (c *Client) lbSubnet(ctx context.Context, id int64) (string, error) {
	network, err := c.GetNetwork(ctx, id)
	if err != nil {
		return "", err
	}
	if len(network.Subnets) != 1 {
		return "", fmt.Errorf("automatic VIP placement requires a network with exactly one subnet")
	}
	subnet, err := getByID[struct{ ExternalID string }](c, ctx, fmt.Sprintf("/subnets/%d", network.Subnets[0].ID), "subnet")
	if err != nil {
		return "", err
	}
	if subnet.ExternalID == "" {
		return "", fmt.Errorf("network %d subnet has no external ID", id)
	}
	return subnet.ExternalID, nil
}

func (ref LBRef) writeOptions(verb string, spec map[string]any) (string, map[string]any) {
	action := ref.Kind + "-" + verb
	options := map[string]any{"networkId": ref.network()}
	if verb == "create" {
		options["requestId"] = rand.Text()
	}
	if verb != "delete" {
		options["spec"] = spec
	}
	if ref.LoadBalancerID != "" {
		options["lbId"] = ref.LoadBalancerID
	}
	if ref.ListenerID != "" {
		options["listenerId"] = ref.ListenerID
	}
	if ref.PoolID != "" {
		options["poolId"] = ref.PoolID
	}
	switch ref.Kind {
	case "loadbalancer":
		if verb != "update" {
			action = verb
		}
		if verb == "create" {
			spec["listeners"] = []any{}
			spec["pools"] = []any{}
			spec["tags"] = []string{}
		}
	case "group":
		k, v := groupKey(ref.ID)
		if verb == "create" {
			spec[k] = v
			return "member-add", options
		}
		options[k] = v
		return "member-remove", options
	case "member":
		if verb == "create" {
			action = "member-add"
		}
		if verb == "delete" {
			action = "member-remove"
		}
	}
	if verb != "create" && ref.Kind != "loadbalancer" && ref.Kind != "monitor" {
		options[ref.Kind+"Id"] = ref.ID
	}
	return action, options
}

func (r lbReply) createdID(kind, requestID string) string {
	// A refusal may refer to an object managed elsewhere. Retain a partial
	// result only when its request tag proves ownership by this operation.
	if !r.Success {
		tag := "mtncloud-req-" + requestID
		if kind == "loadbalancer" {
			if lb := r.Result.LoadBalancer; lb != nil && slices.Contains(lb.Tags, tag) {
				return lb.ID
			}
		} else if slices.Contains(r.Piece.Tags, tag) {
			return r.Piece.ID
		}
		return ""
	}
	if kind == "loadbalancer" && r.Result.LoadBalancer != nil {
		return r.Result.LoadBalancer.ID
	}
	if r.Piece.ID != "" {
		return r.Piece.ID
	}
	if kind == "monitor" {
		kind = "health monitor"
	}
	for _, s := range r.Result.Steps {
		if s.Kind == kind && (s.Created || s.Applied) {
			return s.ID
		}
	}
	return ""
}

// A single editor accepts one write at a time. Hold the lock until a fresh
// snapshot confirms the object, including the absence of a deleted piece.
func (c *Client) WriteLoadBalancer(ctx context.Context, ref LBRef, verb string, input LBSpec) (*LBObject, error) {
	if ref.Kind == "listener" && verb != "delete" && ((input.Protocol == "TERMINATED_HTTPS") != (input.TLSRef != "")) {
		return nil, fmt.Errorf("TERMINATED_HTTPS requires a certificate reference and other protocols forbid it")
	}
	spec := input.payload(ref.Kind, verb)
	ctx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()
	select {
	case c.lbWrites <- struct{}{}:
		defer func() { <-c.lbWrites }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if ref.Kind == "loadbalancer" && verb == "create" && spec["vipSubnetId"] == "" {
		subnet, err := c.lbSubnet(ctx, ref.NetworkID)
		if err != nil {
			return nil, err
		}
		spec["vipSubnetId"] = subnet
	}
	if verb == "create" && (ref.Kind == "group" || ref.Kind == "l7policy") {
		if err := ref.checkCreate(ctx, c, input); err != nil {
			return nil, err
		}
	}
	if verb != "create" {
		current, err := c.GetLoadBalancerObject(ctx, ref)
		if err != nil {
			return nil, err
		}
		if current == nil {
			if verb == "delete" {
				return nil, nil
			}
			return nil, fmt.Errorf("%s %s no longer exists", ref.Kind, ref.ID)
		}
		if verb == "delete" {
			if ref.Kind == "listener" && (current.Protocol == "HTTP" || current.Protocol == "TERMINATED_HTTPS") && (current.Policies == nil || current.PolicyError != "" || len(current.Policies) > 0) {
				return nil, fmt.Errorf("verify and remove all policies before deleting this listener")
			}
			if ref.Kind == "l7policy" {
				lb, e := c.lbSnapshot(ctx, ref)
				if e != nil || lb == nil || lb.Status != "ACTIVE" {
					return nil, fmt.Errorf("cannot confirm policy order")
				}
				rows, e := ref.policies(lb)
				if e != nil || current.Position != int64(len(rows)) || current.Position < 1 || !input.matches(ref.Kind, current) {
					return nil, fmt.Errorf("refresh the policy and remove later positions first")
				}
			}
			if ref.Kind == "group" {
				ids := []string{}
				for _, m := range current.Members {
					ids = append(ids, m.ID)
				}
				slices.Sort(ids)
				if !slices.Equal(ids, input.MemberIDs) {
					return nil, fmt.Errorf("membership changed, refresh and review before deleting")
				}
			}
			if ref.Kind == "loadbalancer" && (current.Listeners == nil || current.Pools == nil || len(current.Listeners)+len(current.Pools) > 0) {
				return nil, fmt.Errorf("remove listeners and pools before deleting this load balancer")
			}
			if ref.Kind == "pool" && (!current.monitorKnown() || current.Members == nil || len(current.Members) > 0 || current.HealthMonitor != nil) {
				return nil, fmt.Errorf("remove members and health monitor before deleting this pool")
			}
		}
	}
	action, options := ref.writeOptions(verb, spec)
	reply, err := c.runLB(ctx, action, options)
	var saved *LBObject
	if verb == "create" {
		requestID, _ := options["requestId"].(string)
		if ref.Kind == "group" {
			if err != nil {
				return nil, fmt.Errorf("%w. Inspect group %s before retrying", err, ref.ID)
			}
		} else {
			ref.ID = reply.createdID(ref.Kind, requestID)
			if ref.Kind == "l7policy" && ref.ID == "" && reply.Result.LoadBalancer != nil {
				rows, _ := ref.policies(reply.Result.LoadBalancer)
				for _, v := range rows {
					if slices.Contains(v.Tags, "mtncloud-req-"+requestID) {
						ref.ID = v.ID
					}
				}
			}
		}
		if ref.ID != "" {
			saved = &LBObject{ID: ref.ID}
		}
		if ref.Kind == "loadbalancer" {
			ref.LoadBalancerID = ref.ID
		}
	}
	if err != nil {
		if verb == "create" && saved == nil {
			return nil, fmt.Errorf("%w. Inspect network %d for request %v and import any created object before retrying", err, ref.NetworkID, options["requestId"])
		}
		return saved, err
	}
	if ref.ID == "" {
		return nil, fmt.Errorf("%s returned no ID, inspect network %d and import any created object before retrying (request %v)", action, ref.NetworkID, options["requestId"])
	}
	for {
		lb, err := c.lbSnapshot(ctx, ref)
		if err != nil {
			return saved, err
		}
		if lb == nil && verb == "delete" {
			return nil, nil
		}
		if lb != nil {
			obj, err := ref.selectObject(lb)
			if err != nil {
				return saved, err
			}
			if lb.Status == "ERROR" || obj != nil && obj.Status == "ERROR" {
				return saved, fmt.Errorf("%s %s entered ERROR", ref.Kind, ref.ID)
			}
			if lb.Status == "ACTIVE" {
				if obj == nil && verb == "delete" {
					return nil, nil
				}
				if obj != nil && verb != "delete" && obj.Status == "ACTIVE" && input.matches(ref.Kind, obj) {
					return obj, nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return saved, fmt.Errorf("waiting for %s %s: %w", action, ref.ID, ctx.Err())
		case <-time.After(4 * time.Second):
		}
	}
}

type LBSpec struct {
	LBRoute
	MemberIDs                                               []string
	TLSRef                                                  string
	Name, Protocol, Algorithm, Address, Type, DefaultPoolID string
	Enabled                                                 bool
	Port, Weight, Delay, Timeout, MaxRetries                int64
}

func (s LBSpec) payload(kind, verb string) map[string]any {
	if kind == "l7policy" {
		return s.LBRoute.payload(s.Name)
	}
	if kind == "group" {
		return map[string]any{"port": s.Port, "weight": s.Weight, "backup": false}
	}
	m := map[string]any{"name": s.Name}
	if kind != "loadbalancer" {
		m["adminStateUp"] = s.Enabled
	}
	switch kind {
	case "listener":
		m["defaultPoolId"] = s.DefaultPoolID
		if s.TLSRef != "" {
			m["defaultTlsContainerRef"] = s.TLSRef
		}
	case "pool":
		m["algorithm"] = s.Algorithm
	case "member":
		m["weight"] = s.Weight
	case "monitor":
		m["delay"] = s.Delay
		m["timeout"] = s.Timeout
		m["maxRetries"] = s.MaxRetries
	}
	if verb == "create" {
		switch kind {
		case "loadbalancer":
			m["vipSubnetId"] = ""
		case "pool":
			m["protocol"] = s.Protocol
		case "listener":
			m["protocol"] = s.Protocol
			m["port"] = s.Port
		case "member":
			m["address"] = s.Address
			m["port"] = s.Port
		case "monitor":
			m["type"] = s.Type
		}
	}
	return m
}

// An ACTIVE snapshot may still describe the pre-update configuration.
func (s LBSpec) matches(kind string, x *LBObject) bool {
	if kind == "group" {
		return s.Port == x.Port && s.Weight == x.Weight
	}
	if kind == "l7policy" {
		return x.Enabled && s.Name == x.Name && s.LBRoute.matches(x.LBRoute)
	}
	if s.Name != x.Name {
		return false
	}
	if kind == "loadbalancer" {
		return x.VIPAddress != "" && x.VIPSubnetID != ""
	}
	if !x.enabledPresent || x.Enabled != s.Enabled {
		return false
	}
	switch kind {
	case "listener":
		return s.TLSRef == x.TLSRef && s.Protocol == x.Protocol && s.Port == x.Port && s.DefaultPoolID == x.DefaultPoolID
	case "pool":
		return s.Protocol == x.Protocol && s.Algorithm == x.Algorithm
	case "member":
		return x.weightPresent && s.Address == x.Address && s.Port == x.Port && s.Weight == x.Weight
	case "monitor":
		return s.Type == x.Type && s.Timeout == x.Timeout && s.Delay == x.Delay && s.MaxRetries == x.MaxRetries
	}
	return false
}
