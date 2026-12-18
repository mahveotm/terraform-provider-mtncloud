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
	cloudIngress  = regexp.MustCompile(`^ingress (IPv[46]) (TCP|UDP) ([0-9-]+) from ([^ ]+) \(([^ ]+)(?: (.+))?\)$`)
)

func ValidateCloudRule(in SecurityGroupRuleInput) error {
	if in.Direction != "ingress" || in.Policy != "accept" || in.DestinationType != "instance" || in.Destination != "" || in.Priority != nil || (in.PortRange != "" && in.PortRange != "1-65535") {
		return fmt.Errorf("enabled rules require ingress, accept, an instance destination, no priority and unrestricted source ports")
	}
	if in.Protocol != "tcp" && in.Protocol != "udp" {
		return fmt.Errorf("enabled rules require tcp or udp")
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
	prefix, err := netip.ParsePrefix(in.Source)
	if in.SourceType != "cidr" || err != nil || prefix.Masked().String() != in.Source || prefix.Addr().Is4In6() {
		return fmt.Errorf("enabled rules require source_type = cidr and a canonical network prefix in source")
	}
	if in.Ethertype != "" && in.Ethertype != ruleFamily(in.Source) {
		return fmt.Errorf("ethertype must match source CIDR")
	}
	if !cloudName.MatchString(in.Name) || strings.TrimSpace(in.Name) != in.Name {
		return fmt.Errorf("use up to 200 letters, digits, spaces or ._/- in the rule name without surrounding whitespace")
	}
	return nil
}

func ruleFamily(source string) string {
	if strings.Contains(source, ":") {
		return "IPv6"
	}
	return "IPv4"
}

func (g *SecurityGroup) ruleForm(action string) (map[string]any, error) {
	if len(g.Locations) != 1 || !cloudUUID.MatchString(g.ExternalID) || g.Locations[0].ExternalID != g.ExternalID || g.Locations[0].Status != "available" || g.Locations[0].ZonePool.ID <= 0 {
		return nil, fmt.Errorf("security group %d needs one available cloud location with a matching external ID and project", g.ID)
	}
	return map[string]any{"sgrAction": action, "sgrProject": strconv.FormatInt(g.Locations[0].ZonePool.ID, 10), "sgrGroup": g.ExternalID}, nil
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

// A unique description prevents adoption of an existing equivalent rule.
// A short ID on its own is insufficient proof of ownership for removal.
func matchCloudRule(rules map[string]string, tag string) (*CloudRule, error) {
	var found *CloudRule
	for prefix, line := range rules {
		if !strings.Contains(line, tag) {
			continue
		}
		m := cloudIngress.FindStringSubmatch(line)
		if found != nil || m == nil || m[5] != tag {
			return nil, fmt.Errorf("ambiguous or unrecognized managed rule")
		}
		in := SecurityGroupRuleInput{Name: m[6], Direction: "ingress", Policy: "accept", Protocol: strings.ToLower(m[2]), PortRange: "1-65535", DestinationPortRange: m[3], SourceType: "cidr", Source: m[4], DestinationType: "instance", Ethertype: m[1]}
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
	in.Ethertype = ruleFamily(in.Source)
	form["sgrDirection1"], form["sgrEthertype1"] = in.Direction, strings.ToLower(in.Ethertype)
	form["sgrProtocol1"], form["sgrPorts1"] = in.Protocol, in.DestinationPortRange
	form["sgrRemoteType1"], form["sgrRemoteCidr1"] = in.SourceType, in.Source
	form["sgrDescription1"], form["sgrMore1"] = strings.TrimSpace(tag+" "+in.Name), false
	order, err := c.SubmitCatalogOrder(ctx, CatalogOrderRequest{Code: "sgr-rules", Values: form})
	if err != nil {
		return nil, err
	}
	result := &CloudRule{ID: fmt.Sprintf("catalog-%d-%x", order, nonce), Input: in}
	rules, err := c.ruleResult(ctx, order, g.Name)
	if err != nil {
		return result, fmt.Errorf("verify catalog item %d: %w", order, err)
	}
	found, err := matchCloudRule(rules, tag)
	if err != nil || found == nil || found.Input.Name != in.Name || found.Input.Protocol != in.Protocol || found.Input.DestinationPortRange != in.DestinationPortRange || found.Input.Source != in.Source {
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
	rule, err := matchCloudRule(rules, fmt.Sprintf("tf-%d-%s", g.ID, parts[2]))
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
func (g *SecurityGroup) SyncedCloudRule(id, external string) (uuid string, removed bool) {
	if cloudUUID.MatchString(external) {
		for _, rule := range g.Rules {
			if rule.ExternalID == external {
				return external, false
			}
		}
		return "", g.Rules != nil
	}
	parts := cloudIdentity.FindStringSubmatch(id)
	if len(external) != 8 || parts == nil {
		return "", false
	}
	tag := fmt.Sprintf("tf-%d-%s", g.ID, parts[2])
	for _, rule := range g.Rules {
		if cloudUUID.MatchString(rule.ExternalID) && strings.HasPrefix(rule.ExternalID, external) && (rule.Name == tag || strings.HasPrefix(rule.Name, tag+" ")) {
			return rule.ExternalID, false
		}
	}
	return "", false
}
