package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// PlacementPolicy is the approved snapshot for one provider instance. The
// caller supplies the digest independently of the administrator's JSON file.
type PlacementPolicy struct {
	TenantID       int64       `json:"tenant_id"`
	ConsoleOrigin  string      `json:"console_origin"`
	ExpiresAt      time.Time   `json:"expires_at"`
	Placements     []Placement `json:"placements"`
	Digest         string      `json:"-"`
	file           string
	networkProject map[int64]int64
}

// Placement binds authorizations to a single project, not a cross product
// of separately permitted groups, projects, networks and origins.
type Placement struct {
	GroupID        int64    `json:"group_id"`
	CloudID        int64    `json:"cloud_id"`
	ProjectID      int64    `json:"project_id"`
	NetworkIDs     []int64  `json:"network_ids"`
	NetworkCIDRs   []string `json:"network_cidrs"`
	StorageOrigins []string `json:"storage_origins"`
	Owner          string   `json:"owner"`
	EvidenceRef    string   `json:"evidence_ref"`
	ApprovalID     string   `json:"approval_id"`
}

func placementOrigin(value string) (string, error) {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
		strings.ContainsAny(value, "?#%\\") || strings.HasSuffix(u.Host, ":") || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("expected an HTTPS origin without user info, path, query or fragment")
	}
	host := strings.ToLower(u.Host)
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != port {
			return "", fmt.Errorf("invalid HTTPS port")
		}
		host = strings.TrimSuffix(host, ":443")
	}
	return "https://" + host, nil
}

func policyBytes(file, digest string) ([]byte, error) {
	const maxBytes = 1 << 20
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return nil, fmt.Errorf("expected a readable regular placement policy file of at most 1 MiB")
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("cannot open placement policy file")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || len(raw) > maxBytes {
		return nil, fmt.Errorf("cannot read placement policy file within 1 MiB")
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != digest {
		return nil, fmt.Errorf("placement_policy_sha256 does not match the placement policy file")
	}
	return raw, nil
}

// Reject duplicate (including case-folded) JSON object keys before decoding.
// encoding/json would otherwise merge arrays and objects or keep the last key.
func uniquePolicyKeys(d *json.Decoder) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') && token != json.Delim('[') {
		return nil
	}
	keys := map[string]bool{}
	for d.More() {
		if token == json.Delim('{') {
			k, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := k.(string)
			if !ok || name != strings.ToLower(name) || keys[name] {
				return fmt.Errorf("invalid or repeated placement policy key")
			}
			keys[name] = true
		}
		if err := uniquePolicyKeys(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

func LoadPlacementPolicy(file, digest string) (*PlacementPolicy, error) {
	p := &PlacementPolicy{file: file, Digest: strings.ToLower(digest)}
	raw, err := policyBytes(file, p.Digest)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if uniquePolicyKeys(json.NewDecoder(bytes.NewReader(raw))) != nil || d.Decode(p) != nil || d.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("invalid placement policy JSON: check field types, duplicate and unknown fields")
	}
	if p.TenantID <= 0 || len(p.Placements) == 0 || !time.Now().Before(p.ExpiresAt) {
		return nil, fmt.Errorf("placement policy requires a positive tenant_id, placements and a future expires_at")
	}
	p.ConsoleOrigin, err = placementOrigin(p.ConsoleOrigin)
	if err != nil {
		return nil, fmt.Errorf("invalid console_origin: %w", err)
	}
	projects, origins := map[int64]bool{}, map[string]bool{}
	p.networkProject = make(map[int64]int64)
	for i := range p.Placements {
		pl := &p.Placements[i]
		if pl.GroupID <= 0 || pl.CloudID <= 0 || pl.ProjectID <= 0 || projects[pl.ProjectID] ||
			strings.TrimSpace(pl.EvidenceRef) == "" || strings.TrimSpace(pl.Owner) == "" || strings.TrimSpace(pl.ApprovalID) == "" {
			return nil, fmt.Errorf("placement %d requires positive group_id, cloud_id, unique project_id, owner, evidence_ref and approval_id", i)
		}
		projects[pl.ProjectID] = true
		for _, id := range pl.NetworkIDs {
			if id <= 0 || p.networkProject[id] != 0 {
				return nil, fmt.Errorf("network IDs must be positive and unique across placements")
			}
			p.networkProject[id] = pl.ProjectID
		}
		for _, cidr := range pl.NetworkCIDRs {
			prefix, err := netip.ParsePrefix(cidr)
			if err != nil || prefix.Masked().String() != cidr {
				return nil, fmt.Errorf("placement %d requires exact canonical network CIDRs", i)
			}
		}
		for j, endpoint := range pl.StorageOrigins {
			origin, err := placementOrigin(endpoint)
			if err != nil || origins[origin] {
				return nil, fmt.Errorf("storage origins must be valid and unique across placements")
			}
			origins[origin] = true
			pl.StorageOrigins[j] = origin
		}
	}
	return p, nil
}

func (p *PlacementPolicy) validate(baseURL string) error {
	origin, err := placementOrigin(baseURL)
	if err != nil || origin != p.ConsoleOrigin {
		return fmt.Errorf("console origin is outside the approved placement policy")
	}
	if !time.Now().Before(p.ExpiresAt) {
		return fmt.Errorf("placement policy has expired")
	}
	_, err = policyBytes(p.file, p.Digest)
	return err
}

func projectNumber(pool any) int64 {
	switch v := pool.(type) {
	case float64:
		if v > 0 && v < 1<<53 && float64(int64(v)) == v {
			return int64(v)
		}
	case int64:
		if v > 0 {
			return v
		}
	case string:
		s := strings.TrimPrefix(v, "pool-")
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 && strconv.FormatInt(n, 10) == s {
			return n
		}
	}
	return 0
}

func (p *PlacementPolicy) project(id int64) *Placement {
	for i := range p.Placements {
		if p.Placements[i].ProjectID == id {
			return &p.Placements[i]
		}
	}
	return nil
}

func (p *PlacementPolicy) scope(group, cloud, project int64) (*Placement, error) {
	pl := p.project(project)
	if pl == nil || group != pl.GroupID || cloud != pl.CloudID {
		return nil, fmt.Errorf("placement policy cannot approve group %d, cloud %d, project %d", group, cloud, project)
	}
	return pl, nil
}

func (p *PlacementPolicy) network(n *Network) (*Placement, error) {
	pl, err := p.scope(n.Group.ID, n.Zone.ID, n.ZonePool.ID)
	if err != nil {
		return nil, err
	}
	// An explicit network ID takes precedence over a CIDR in any other project.
	project, pinned := p.networkProject[n.ID]
	approved := project == pl.ProjectID || !pinned && slices.Contains(pl.NetworkCIDRs, n.CIDR)
	if n.Site.ID != 0 && n.Site.ID != pl.GroupID || !approved {
		return nil, fmt.Errorf("placement policy does not approve network %d in project %d", n.ID, pl.ProjectID)
	}
	return pl, nil
}

func (p *PlacementPolicy) instance(vm *Instance) (*Placement, error) {
	pl, err := p.scope(vm.Group.ID, vm.Cloud.ID, projectNumber(vm.Config.ResourcePoolID))
	if err != nil {
		return nil, err
	}
	if vm.Site.ID != 0 && vm.Site.ID != pl.GroupID || vm.multipleServers || vm.incompleteInterfaces || vm.NetworkID <= 0 {
		return nil, fmt.Errorf("cannot verify placement or all interfaces of instance %d", vm.ID)
	}
	return pl, nil
}

func (p *PlacementPolicy) storage(endpoint string) (*Placement, error) {
	origin, err := placementOrigin(endpoint)
	if err != nil {
		return nil, err
	}
	for i := range p.Placements {
		if slices.Contains(p.Placements[i].StorageOrigins, origin) {
			return &p.Placements[i], nil
		}
	}
	return nil, fmt.Errorf("storage origin is outside the approved placement policy")
}
