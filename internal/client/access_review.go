package client

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
)

type FeatureGrant struct {
	Code, Access string
}

type AccessReviewPolicy struct {
	TenantID                    int64
	IncompatibleRolePairs       [][2]int64
	ForbiddenFeaturePairs       [][2]FeatureGrant
	RequireEffectivePermissions bool
	ExpectedUserIDs             []int64
}

type AccessReviewUser struct {
	UserID        int64
	Enabled       *bool
	RoleIDs       []int64
	FeatureAccess map[string]string
}

type AccessReview struct {
	Users          []AccessReviewUser
	RoleIDs        []int64
	Conflicts      []string
	Unresolved     []string
	Coverage       string
	Complete       bool
	EvidenceSHA256 string `json:"-"`
}

var accessTokenPart = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// Use the same canonical keys for policy evidence and conflict codes, independent
// of Terraform set order or which side of a pair was specified first.
func rolePairKey(p [2]int64) string {
	return fmt.Sprintf("incompatible_roles:%d:%d", min(p[0], p[1]), max(p[0], p[1]))
}

func featurePairKey(p [2]FeatureGrant) string {
	a, b := p[0].Code+"="+p[0].Access, p[1].Code+"="+p[1].Access
	return "forbidden_features:" + min(a, b) + ":" + max(a, b)
}

func (c *Client) ReviewAccess(ctx context.Context, p AccessReviewPolicy) (*AccessReview, error) {
	r := &AccessReview{Coverage: "visible_users", Users: []AccessReviewUser{}, Conflicts: []string{}, Unresolved: []string{}}
	rules := []string{}
	for _, pair := range p.IncompatibleRolePairs {
		if pair[0] <= 0 || pair[1] <= 0 || pair[0] == pair[1] {
			return nil, fmt.Errorf("each incompatible role pair must have two distinct positive role IDs")
		}
		rules = append(rules, rolePairKey(pair))
	}
	selected := map[string]bool{}
	for _, pair := range p.ForbiddenFeaturePairs {
		if pair[0].Code == pair[1].Code {
			return nil, fmt.Errorf("each forbidden feature pair must have two distinct feature codes")
		}
		for _, grant := range pair {
			if !accessTokenPart.MatchString(grant.Code) || !accessTokenPart.MatchString(grant.Access) {
				return nil, fmt.Errorf("feature codes and access levels must be nonempty identifiers")
			}
			selected[grant.Code] = true
		}
		rules = append(rules, featurePairKey(pair))
	}
	slices.Sort(rules)
	if len(slices.Compact(rules)) != len(rules) {
		return nil, fmt.Errorf("duplicate access review pair")
	}
	scoped, err := c.reviewTenant(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}
	// The ordinary ListUsers/ListRoles helpers only read the first page.
	ids := func(key string) ([]int64, error) {
		rows, err := inventoryPages(scoped, ctx, "/"+key, key, func(row *idRef) int64 { return row.ID }, nil)
		if err != nil {
			return nil, fmt.Errorf("cannot confirm complete %s inventory (%s)", key, optionalReadIssue(err))
		}
		result := refIDs(rows)
		slices.Sort(result)
		return result, nil
	}
	userIDs, err := ids("users")
	if err != nil {
		return nil, err
	}
	r.RoleIDs, err = ids("roles")
	if err != nil {
		return nil, err
	}
	if len(userIDs) == 0 || len(r.RoleIDs) == 0 {
		r.Unresolved = append(r.Unresolved, "empty_inventory")
	}
	expected := slices.Sorted(slices.Values(p.ExpectedUserIDs))
	if len(expected) > 0 {
		r.Coverage = "expected_and_visible_users"
	}
	for _, id := range expected {
		if _, ok := slices.BinarySearch(userIDs, id); !ok {
			r.Unresolved = append(r.Unresolved, fmt.Sprintf("user:%d:not_visible", id))
		}
	}
	for _, pair := range p.IncompatibleRolePairs {
		for _, id := range pair {
			if _, ok := slices.BinarySearch(r.RoleIDs, id); !ok {
				r.Unresolved = append(r.Unresolved, fmt.Sprintf("role:%d:not_visible", id))
			}
		}
	}
	permissions := p.RequireEffectivePermissions || len(selected) > 0
	for _, id := range userIDs {
		if err := scoped.reviewAccessUser(ctx, id, p, selected, permissions, r); err != nil {
			return nil, err
		}
	}
	slices.Sort(r.Conflicts)
	slices.Sort(r.Unresolved)
	r.Unresolved = slices.Compact(r.Unresolved)
	r.Complete = len(r.Unresolved) == 0
	evidence, err := json.Marshal([]any{p.TenantID, rules, permissions, expected, r})
	if err != nil {
		return nil, fmt.Errorf("cannot encode access review evidence")
	}
	r.EvidenceSHA256 = fmt.Sprintf("%x", sha256.Sum256(evidence))
	return r, nil
}

// Inspect the user's effective grants directly. A role's defaults can be
// overridden by another role's explicit restrictions or by the tenant role.
func (c *Client) reviewAccessUser(ctx context.Context, id int64, p AccessReviewPolicy, selected map[string]bool, permissions bool, r *AccessReview) error {
	var detail struct {
		User struct {
			ID, AccountID int64
			Account       idRef
			Enabled       *bool
			Roles         []idRef
			Access        struct{ Features []FeatureGrant }
		}
	}
	query := map[string]string{}
	if permissions {
		query["includeAccess"] = "true"
	}
	prefix := fmt.Sprintf("user:%d:", id)
	path := fmt.Sprintf("/users/%d", id)
	err := c.get(ctx, path, query, &detail)
	if permissions && optionalReadUnavailable(err) {
		// A caller may have permission to see assignments but not grants.
		// Preserve any role conflicts even when effective access is denied.
		r.Unresolved = append(r.Unresolved, prefix+"effective_permissions_unavailable")
		err = c.get(ctx, path, nil, &detail)
	}
	if err != nil {
		if !optionalReadUnavailable(err) {
			return fmt.Errorf("cannot read access for user %d (%s)", id, optionalReadIssue(err))
		}
		r.Unresolved = append(r.Unresolved, prefix+"detail_unavailable")
		r.Users = append(r.Users, AccessReviewUser{UserID: id})
		return nil
	}
	u := detail.User
	if u.ID != id || u.AccountID != p.TenantID || u.Account.ID != p.TenantID {
		return fmt.Errorf("cannot verify user %d in the reviewed tenant", id)
	}
	row := AccessReviewUser{UserID: id, Enabled: u.Enabled}
	if u.Enabled == nil {
		r.Unresolved = append(r.Unresolved, prefix+"enabled_unknown")
	}
	if u.Roles == nil {
		r.Unresolved = append(r.Unresolved, prefix+"roles_unavailable")
	} else {
		row.RoleIDs = refIDs(u.Roles)
		slices.Sort(row.RoleIDs)
		for i, role := range row.RoleIDs {
			if role <= 0 || i > 0 && role == row.RoleIDs[i-1] {
				return fmt.Errorf("invalid role assignments for user %d", id)
			}
			if _, ok := slices.BinarySearch(r.RoleIDs, role); !ok {
				r.Unresolved = append(r.Unresolved, fmt.Sprintf("%srole_not_visible:%d", prefix, role))
			}
		}
	}
	for _, pair := range p.IncompatibleRolePairs {
		if slices.Contains(row.RoleIDs, pair[0]) && slices.Contains(row.RoleIDs, pair[1]) {
			r.Conflicts = append(r.Conflicts, prefix+rolePairKey(pair))
		}
	}
	if permissions {
		row.FeatureAccess = map[string]string{}
		seen := map[string]bool{}
		for _, f := range u.Access.Features {
			if !accessTokenPart.MatchString(f.Code) || f.Access == "" || seen[f.Code] {
				return fmt.Errorf("invalid effective permissions for user %d", id)
			}
			seen[f.Code] = true
			if !selected[f.Code] && len(selected) > 0 {
				continue
			}
			// Persist only observed MTN levels or an exact grant explicitly
			// named by the reviewer. Never copy opaque response values.
			switch f.Access {
			case "full", "full_decrypted", "read", "user", "none":
			default:
				if !slices.ContainsFunc(p.ForbiddenFeaturePairs, func(pair [2]FeatureGrant) bool {
					return pair[0] == f || pair[1] == f
				}) {
					r.Unresolved = append(r.Unresolved, prefix+"unknown_access_level")
					continue
				}
			}
			if selected[f.Code] {
				row.FeatureAccess[f.Code] = f.Access
			}
		}
		if len(seen) == 0 {
			r.Unresolved = append(r.Unresolved, prefix+"effective_permissions_unavailable")
		}
		for code := range selected {
			if row.FeatureAccess[code] == "" {
				r.Unresolved = append(r.Unresolved, prefix+"missing_feature:"+code)
			}
		}
		for _, pair := range p.ForbiddenFeaturePairs {
			if row.FeatureAccess[pair[0].Code] == pair[0].Access && row.FeatureAccess[pair[1].Code] == pair[1].Access {
				r.Conflicts = append(r.Conflicts, prefix+featurePairKey(pair))
			}
		}
	}
	r.Users = append(r.Users, row)
	return nil
}
