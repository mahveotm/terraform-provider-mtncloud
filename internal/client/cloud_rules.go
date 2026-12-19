package client

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	cloudUUID     = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	cloudIdentity = regexp.MustCompile(`^catalog-([1-9][0-9]*)-([0-9a-f]{24})$`)
	cloudName     = regexp.MustCompile(`^[a-zA-Z0-9 ._/-]{0,200}$`)
	cloudLine     = regexp.MustCompile(`^  - \[([a-f0-9]{8})\] (.+)$`)
	cloudEntry    = regexp.MustCompile(`^(ingress|egress) (IPv[46]) (TCP|UDP|ICMP|ICMPv6)(?: ([0-9-]+))? (from|to) (.+) \(([^ ]+)(?: (.+))?\)$`)
)

func (in SecurityGroupRuleInput) remote() (string, string) {
	if in.Direction == "egress" {
		return in.DestinationType, in.Destination
	}
	return in.SourceType, in.Source
}

func ValidateCloudRule(in SecurityGroupRuleInput) error {
	if in.Policy != "accept" || in.Priority != nil || (in.PortRange != "" && in.PortRange != "1-65535") {
		return fmt.Errorf("enabled rules require accept, no priority and unrestricted source ports")
	}
	switch in.Direction {
	case "ingress":
		if in.DestinationType != "instance" || in.Destination != "" {
			return fmt.Errorf("ingress requires an instance destination without a destination value")
		}
	case "egress":
		if in.SourceType != "instance" || in.Source != "" {
			return fmt.Errorf("egress requires source_type = instance without a source value")
		}
	default:
		return fmt.Errorf("expected ingress or egress")
	}
	kind, remote := in.remote()
	switch kind {
	case "group":
		if !cloudUUID.MatchString(remote) {
			return fmt.Errorf("use the remote security group's external_id UUID")
		}
	case "cidr":
		prefix, err := netip.ParsePrefix(remote)
		if err != nil || prefix.Masked().String() != remote || prefix.Addr().Is4In6() {
			return fmt.Errorf("use a canonical remote network prefix")
		}
		if in.Ethertype != "" && in.Ethertype != ruleFamily(remote) {
			return fmt.Errorf("ethertype must match remote CIDR")
		}
	default:
		return fmt.Errorf("use a cidr or group remote for enabled rules")
	}
	if !cloudName.MatchString(in.Name) || strings.TrimSpace(in.Name) != in.Name {
		return fmt.Errorf("use up to 200 letters, digits, spaces or ._/- in the rule name without surrounding whitespace")
	}
	switch in.Protocol {
	case "icmp":
		if in.PortRange != "" || in.DestinationPortRange != "" {
			return fmt.Errorf("omit both port ranges for ICMP")
		}
		return nil
	case "tcp", "udp":
	default:
		return fmt.Errorf("enabled rules require tcp, udp or icmp")
	}
	ports := strings.Split(in.DestinationPortRange, "-")
	var prev int
	for _, p := range ports {
		n, err := strconv.Atoi(p)
		if err != nil || n <= prev || n > 65535 || strconv.Itoa(n) != p || len(ports) > 2 {
			return fmt.Errorf("specify destination_port_range as a port or ascending range within 1-65535")
		}
		prev = n
	}
	return nil
}

func ruleFamily(source string) string {
	if strings.Contains(source, ":") {
		return "IPv6"
	}
	return "IPv4"
}

// Synced groups sometimes expose the UUID only on their location.
func (g *SecurityGroup) CloudGroupID() string {
	if len(g.Locations) != 1 {
		return ""
	}
	loc := g.Locations[0]
	if loc.Status != "available" || !cloudUUID.MatchString(loc.ExternalID) || (g.ExternalID != "" && g.ExternalID != loc.ExternalID) {
		return ""
	}
	return loc.ExternalID
}

// WaitForGroupLocation keeps the created identity even if MTN never
// confirms the requested project, so Terraform can clean it up.
func (c *Client) WaitForGroupLocation(ctx context.Context, g *SecurityGroup, project int64) (*SecurityGroup, error) {
	for {
		if g.CloudGroupID() != "" && g.Locations[0].ZonePool.ID > 0 {
			if g.Locations[0].ZonePool.ID != project {
				return g, fmt.Errorf("security group %d has a different project than requested", g.ID)
			}
			return g, nil
		}
		current, err := c.GetSecurityGroup(ctx, g.ID)
		if err != nil && !IsNotFound(err) {
			return g, err
		}
		if err == nil {
			g = current
			if g.CloudGroupID() != "" && g.Locations[0].ZonePool.ID > 0 {
				continue
			}
		}
		select {
		case <-ctx.Done():
			return g, fmt.Errorf("security group %d location not confirmed: %w", g.ID, ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}

func (g *SecurityGroup) ruleForm(action string) (map[string]any, error) {
	if g.CloudGroupID() == "" || g.Locations[0].ZonePool.ID <= 0 {
		return nil, fmt.Errorf("security group %d needs one available cloud location with a matching external ID and project", g.ID)
	}
	return map[string]any{"sgrAction": action, "sgrProject": strconv.FormatInt(g.Locations[0].ZonePool.ID, 10), "sgrGroup": g.CloudGroupID()}, nil
}

// Execution status alone does not prove the cloud accepted the requested rule.
// Only use a complete, unambiguous group inventory. Never log task output.
func parseCloudRules(output, group string) (map[string]string, error) {
	header := "Rules of '" + group + "' in the cloud: "
	count := -1
	rules := map[string]string{}
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if suffix, ok := strings.CutPrefix(line, header); ok {
			n, err := strconv.Atoi(suffix)
			if err != nil || count != -1 || n < 0 {
				return nil, fmt.Errorf("invalid cloud rule inventory header")
			}
			count = n
		} else if count >= 0 && strings.HasPrefix(line, "  - ") {
			m := cloudLine.FindStringSubmatch(line)
			if m == nil || rules[m[1]] != "" {
				return nil, fmt.Errorf("invalid or ambiguous cloud rule ID")
			}
			rules[m[1]] = m[2]
		}
	}
	if len(rules) != count {
		return nil, fmt.Errorf("missing or incomplete cloud rule inventory")
	}
	return rules, nil
}

func (c *Client) ruleResult(ctx context.Context, order int64, group string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	item, err := c.WaitForCatalogExecution(ctx, order)
	if err != nil {
		return nil, err
	}
	if item.Execution.ID == nil || *item.Execution.ID <= 0 {
		return nil, fmt.Errorf("catalog item %d has no execution ID", order)
	}
	id := *item.Execution.ID
	var result struct {
		JobExecution struct {
			ID      int64
			Process struct {
				Events []struct {
					ProcessType ObjectRef
					Output      string
				}
			}
		}
	}
	if err := c.get(ctx, fmt.Sprintf("/job-executions/%d", id), nil, &result); err != nil {
		return nil, fmt.Errorf("cannot verify security group execution %d", id)
	}
	var output string
	for _, ev := range result.JobExecution.Process.Events {
		if ev.ProcessType.Code == "executeTask" && ev.Output != "" {
			if output != "" {
				return nil, fmt.Errorf("ambiguous security group execution %d", id)
			}
			output = ev.Output
		}
	}
	if result.JobExecution.ID != id || output == "" {
		return nil, fmt.Errorf("missing security group execution %d", id)
	}
	return parseCloudRules(output, group)
}

func (c *Client) runRuleForm(ctx context.Context, g *SecurityGroup, form map[string]any) (map[string]string, error) {
	order, err := c.SubmitCatalogOrder(ctx, CatalogOrderRequest{Code: "sgr-rules", Values: form})
	if err != nil {
		return nil, err
	}
	rules, err := c.ruleResult(ctx, order, g.Name)
	if err != nil {
		return nil, fmt.Errorf("verify catalog item %d: %w", order, err)
	}
	return rules, nil
}

type CloudRule struct {
	ID, Prefix string
	Input      SecurityGroupRuleInput
}

// The receipt prints group names even though the order takes a UUID.
// Do not guess when names are ambiguous within a project.
func (c *Client) remoteGroups(ctx context.Context, g *SecurityGroup) (map[string]string, error) {
	item, err := c.CatalogItemBy(ctx, 0, "sgr-rules", "")
	if err != nil {
		return nil, err
	}
	choices, err := c.CatalogOptions(ctx, item.ID, "sgrRemoteGroup1", CatalogScope{Values: map[string]string{"sgrProject": strconv.FormatInt(g.Locations[0].ZonePool.ID, 10)}})
	if err != nil {
		return nil, err
	}
	groups := make(map[string]string)
	for _, choice := range choices {
		if _, exists := groups[choice.Name]; exists {
			groups[choice.Name] = ""
		} else {
			groups[choice.Name] = choice.Value
		}
	}
	return groups, nil
}

// A short ID alone is insufficient proof of ownership for removal.
func matchCloudRule(rules map[string]string, tag string, groups map[string]string) (*CloudRule, error) {
	var found *CloudRule
	for prefix, line := range rules {
		if !strings.Contains(line, tag) {
			continue
		}
		m := cloudEntry.FindStringSubmatch(line)
		if found != nil || m == nil || m[7] != tag || (m[1] == "ingress") != (m[5] == "from") {
			return nil, fmt.Errorf("ambiguous or unrecognized managed rule")
		}
		in := SecurityGroupRuleInput{Name: m[8], Direction: m[1], Policy: "accept", Ethertype: m[2], Protocol: strings.ToLower(m[3]), DestinationPortRange: m[4], SourceType: "instance", DestinationType: "instance"}
		if in.Protocol == "icmp" || in.Protocol == "icmpv6" {
			if (in.Protocol == "icmpv6") != (in.Ethertype == "IPv6") {
				return nil, fmt.Errorf("unexpected ICMP family")
			}
			in.Protocol = "icmp"
		} else {
			in.PortRange = "1-65535"
		}
		kind, remote := "cidr", m[6]
		if name, ok := strings.CutPrefix(remote, "group "); ok {
			kind, remote = "group", groups[name]
			if remote == "" {
				return nil, fmt.Errorf("cannot uniquely resolve the remote group in this project")
			}
		}
		if in.Direction == "ingress" {
			in.SourceType, in.Source = kind, remote
		} else {
			in.DestinationType, in.Destination = kind, remote
		}
		if err := ValidateCloudRule(in); err != nil {
			return nil, err
		}
		found = &CloudRule{Prefix: prefix, Input: in}
	}
	return found, nil
}

func (c *Client) AddCloudRule(ctx context.Context, sg int64, in SecurityGroupRuleInput) (*CloudRule, error) {
	if err := ValidateCloudRule(in); err != nil {
		return nil, err
	}
	g, err := c.GetSecurityGroup(ctx, sg)
	if err != nil {
		return nil, err
	}
	form, err := g.ruleForm("add")
	if err != nil {
		return nil, err
	}
	if g.Active == nil || !bool(*g.Active) {
		return nil, fmt.Errorf("security group %d is not active", sg)
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	tag := fmt.Sprintf("tf-%d-%x", sg, nonce)
	kind, remote := in.remote()
	if in.Ethertype == "" {
		in.Ethertype = ruleFamily(remote)
	}
	form["sgrDirection1"], form["sgrEthertype1"] = in.Direction, strings.ToLower(in.Ethertype)
	form["sgrProtocol1"] = in.Protocol
	if in.Protocol != "icmp" {
		in.PortRange = "1-65535"
		form["sgrPorts1"] = in.DestinationPortRange
	} else if in.Ethertype == "IPv6" {
		form["sgrProtocol1"] = "ipv6-icmp"
	}
	form["sgrRemoteType1"] = kind
	var groups map[string]string
	if kind == "group" {
		groups, err = c.remoteGroups(ctx, g)
		if err != nil {
			return nil, err
		}
		matches := 0
		for _, uuid := range groups {
			if uuid == remote {
				matches++
			}
		}
		if matches != 1 {
			return nil, fmt.Errorf("expected one uniquely named remote group in the same project")
		}
		form["sgrRemoteGroup1"] = remote
	} else {
		form["sgrRemoteCidr1"] = remote
	}
	form["sgrDescription1"], form["sgrMore1"] = strings.TrimSpace(tag+" "+in.Name), false
	order, err := c.SubmitCatalogOrder(ctx, CatalogOrderRequest{Code: "sgr-rules", Values: form})
	if err != nil {
		return nil, err
	}
	in.Enabled = nil
	result := &CloudRule{ID: fmt.Sprintf("catalog-%d-%x", order, nonce), Input: in}
	rules, err := c.ruleResult(ctx, order, g.Name)
	if err != nil {
		return result, fmt.Errorf("verify catalog item %d: %w", order, err)
	}
	found, err := matchCloudRule(rules, tag, groups)
	if err != nil || found == nil || found.Input != in {
		return result, fmt.Errorf("catalog item %d did not confirm the exact managed cloud rule. Check Security Groups before retrying", order)
	}
	result.Prefix = found.Prefix
	return result, nil
}

// Only import and destroy need a fresh list order. Refresh must never submit orders.
func (c *Client) LookupCloudRule(ctx context.Context, g *SecurityGroup, id, external string) (*CloudRule, error) {
	parts := cloudIdentity.FindStringSubmatch(id)
	if parts == nil {
		return nil, fmt.Errorf("invalid catalog rule ID")
	}
	form, err := g.ruleForm("list")
	if err != nil {
		return nil, err
	}
	rules, err := c.runRuleForm(ctx, g, form)
	if err != nil {
		return nil, err
	}
	tag := fmt.Sprintf("tf-%d-%s", g.ID, parts[2])
	var groups map[string]string
	for _, line := range rules {
		if strings.Contains(line, tag) && (strings.Contains(line, " from group ") || strings.Contains(line, " to group ")) {
			groups, err = c.remoteGroups(ctx, g)
			if err != nil {
				return nil, err
			}
			break
		}
	}
	rule, err := matchCloudRule(rules, tag, groups)
	if rule == nil && external != "" {
		for prefix := range rules {
			if strings.HasPrefix(external, prefix) {
				return nil, fmt.Errorf("cloud rule still exists without its ownership marker, refusing removal")
			}
		}
	}
	if rule != nil {
		rule.ID = id
	}
	return rule, err
}

func (c *Client) DeleteCloudRule(ctx context.Context, sg int64, id, external string) error {
	g, err := c.GetSecurityGroup(ctx, sg)
	if IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if external == "" {
		parts := cloudIdentity.FindStringSubmatch(id)
		if parts == nil {
			return fmt.Errorf("invalid pending rule ID")
		}
		order, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return err
		}
		// Never conclude a pending create is absent while it can still finish.
		item, err := c.GetCatalogOrder(ctx, order)
		if err != nil {
			return err
		}
		if c.CatalogOrderFailure(ctx, item) == nil {
			if _, err := c.ruleResult(ctx, order, g.Name); err != nil {
				return err
			}
		}
	}
	rule, err := c.LookupCloudRule(ctx, g, id, external)
	if err != nil || rule == nil {
		return err
	}
	if external != "" && !strings.HasPrefix(external, rule.Prefix) {
		return fmt.Errorf("managed rule identity changed, refusing removal")
	}
	form, err := g.ruleForm("remove")
	if err != nil {
		return err
	}
	form["sgrRules"] = rule.Prefix
	rules, err := c.runRuleForm(ctx, g, form)
	if err != nil {
		return err
	}
	if _, exists := rules[rule.Prefix]; exists {
		return fmt.Errorf("cloud still reports rule %s after removal", rule.Prefix)
	}
	return nil
}

// SyncedCloudRule resolves a short ID only after MTN exposes the tagged rule.
// The native rules collection can stay empty long after traffic is flowing.
func (g *SecurityGroup) SyncedCloudRule(id, external string, expected SecurityGroupRuleInput) (uuid string, removed bool, err error) {
	if cloudUUID.MatchString(external) {
		// An empty or console-only inventory is not evidence of cloud deletion.
		hasCloudRules := false
		for _, rule := range g.Rules {
			if cloudUUID.MatchString(rule.ExternalID) {
				hasCloudRules = true
			}
			if rule.ExternalID == external {
				return external, false, rule.checkCloudSettings(expected)
			}
		}
		return "", g.CloudGroupID() != "" && hasCloudRules, nil
	}
	parts := cloudIdentity.FindStringSubmatch(id)
	if len(external) != 8 || parts == nil {
		return "", false, nil
	}
	tag := fmt.Sprintf("tf-%d-%s", g.ID, parts[2])
	for _, rule := range g.Rules {
		if !cloudUUID.MatchString(rule.ExternalID) || !strings.HasPrefix(rule.ExternalID, external) {
			continue
		}
		// Native sync often omits the description. Accept a unique prefix only
		// with matching CIDR, direction, protocol and service port in that case.
		if uuid != "" {
			return "", false, nil
		}
		if rule.Name == tag || strings.HasPrefix(rule.Name, tag+" ") || (rule.Name == "" && rule.matchesCloudCIDR(expected)) {
			if err := rule.checkCloudSettings(expected); err != nil {
				return "", false, err
			}
			uuid = rule.ExternalID
		} else {
			return "", false, nil
		}
	}
	return uuid, false, nil
}

// MTN can omit fields during synchronization. Only report explicit conflicts.
func (rule SecurityGroupRule) checkCloudSettings(expected SecurityGroupRuleInput) error {
	if rule.Direction != "" && rule.Direction != expected.Direction ||
		rule.Policy != "" && rule.Policy != expected.Policy ||
		rule.Enabled != nil && !bool(*rule.Enabled) {
		return fmt.Errorf("synchronized direction, policy or enabled status differs from the managed rule")
	}
	protocol := strings.ToLower(rule.Protocol)
	if protocol == "icmpv6" && expected.Ethertype == "IPv6" {
		protocol = "icmp"
	}
	if protocol != "" && protocol != expected.Protocol {
		return fmt.Errorf("synchronized protocol differs from the managed rule")
	}
	if expected.DestinationPortRange != "" {
		service := rule.DestinationPortRange
		if service == "" {
			service = rule.PortRange
		}
		if service != "" && service != expected.DestinationPortRange {
			return fmt.Errorf("synchronized service port differs from the managed rule")
		}
	}
	kind, remote := expected.remote()
	observedKind, observed := rule.SourceType, rule.Source
	if expected.Direction == "egress" {
		observedKind, observed = rule.DestinationType, rule.Destination
	}
	if observedKind != "" && observedKind != kind {
		return fmt.Errorf("synchronized remote type differs from the managed rule")
	}
	switch kind {
	case "cidr":
		if prefix, err := netip.ParsePrefix(observed); err == nil && prefix.Masked().String() != remote {
			return fmt.Errorf("synchronized remote CIDR differs from the managed rule")
		}
	case "group":
		// The native API sometimes returns a display name instead of the cloud ID.
		if cloudUUID.MatchString(observed) && observed != remote {
			return fmt.Errorf("synchronized remote group differs from the managed rule")
		}
	}
	return nil
}

func (rule SecurityGroupRule) matchesCloudCIDR(expected SecurityGroupRuleInput) bool {
	kind, remote := expected.remote()
	if kind != "cidr" || expected.Direction != rule.Direction || expected.Protocol != rule.Protocol {
		return false
	}
	if rule.Direction == "ingress" && (rule.SourceType != "cidr" || rule.Source != remote) {
		return false
	}
	if rule.Direction == "egress" && (rule.DestinationType != "cidr" || rule.Destination != remote) {
		return false
	}
	// Synced native entries can report the service port as portRange.
	return rule.DestinationPortRange == expected.DestinationPortRange && rule.PortRange == "" || rule.DestinationPortRange == "" && rule.PortRange == expected.DestinationPortRange
}
