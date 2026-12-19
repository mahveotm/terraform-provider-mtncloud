package client

import (
	"encoding/json"
	"testing"
)

func TestManagedCloudRule(t *testing.T) {
	const tag = "tf-42-0123456789abcdef01234567"
	const header = "Rules of 'web' in the cloud: 2\n"
	const line = "  - [1234abcd] ingress IPv4 TCP 443 from 203.0.113.10/32 (" + tag + " https)\n"
	if _, err := parseCloudRules(header+line, "web"); err == nil {
		t.Fatal("accepted truncated inventory")
	}
	rules, err := parseCloudRules(header+line+"  - [5678abcd] ingress IPv4 TCP 443 from 203.0.113.10/32 (existing)\n", "web")
	if err != nil {
		t.Fatal(err)
	}
	rule, err := matchCloudRule(rules, tag, nil)
	if err != nil || rule == nil || rule.Prefix != "1234abcd" || rule.Input.Name != "https" || rule.Input.Source != "203.0.113.10/32" {
		t.Fatalf("managed rule = %+v, %v", rule, err)
	}
	rule.Input.PortRange = "443"
	if ValidateCloudRule(rule.Input) == nil {
		t.Fatal("accepted source filter the workflow would discard")
	}
	rules["5678abcd"] = rules["1234abcd"]
	if _, err := matchCloudRule(rules, tag, nil); err == nil {
		t.Fatal("ambiguous ownership")
	}
}

func TestCloudRuleRemoteIdentity(t *testing.T) {
	const peer = "01234567-89ab-cdef-0123-456789abcdef"
	const tag = "tf-42-0123456789abcdef01234567"
	rules := map[string]string{"1234abcd": "egress IPv6 ICMPv6 to group peer (" + tag + ")"}
	if _, err := matchCloudRule(rules, tag, nil); err == nil {
		t.Fatal("accepted unverified remote group")
	}
	rule, err := matchCloudRule(rules, tag, map[string]string{"peer": peer})
	if err != nil || rule == nil || rule.Input.Destination != peer || rule.Input.SourceType != "instance" || rule.Input.Protocol != "icmp" || rule.Input.Ethertype != "IPv6" {
		t.Fatalf("rule = %+v, %v", rule, err)
	}
	rule.Input.DestinationPortRange = "80"
	if ValidateCloudRule(rule.Input) == nil {
		t.Fatal("accepted a port restriction ICMP cannot enforce")
	}
}

func TestCloudRuleSyncWithoutDescription(t *testing.T) {
	const id = "catalog-123-0123456789abcdef01234567"
	const uuid = "01234567-89ab-cdef-0123-456789abcdef"
	native := SecurityGroupRule{ExternalID: uuid, Direction: "ingress", Protocol: "udp", PortRange: "53", SourceType: "cidr", Source: "203.0.113.1/32"}
	g := SecurityGroup{ID: 42, Rules: []SecurityGroupRule{native}}
	in := SecurityGroupRuleInput{Direction: "ingress", Protocol: "udp", DestinationPortRange: "53", SourceType: "cidr", Source: "203.0.113.1/32"}
	if got, _, err := g.SyncedCloudRule(id, uuid[:8], in); got != uuid || err != nil {
		t.Fatal("did not recognize synchronized UDP rule")
	}
	g.Rules[0].PortRange = "54"
	if got, removed, _ := g.SyncedCloudRule(id, uuid[:8], in); got != "" || removed {
		t.Fatal("accepted unrelated rule with same prefix")
	}

	if _, _, err := g.SyncedCloudRule(id, uuid, in); err == nil {
		t.Fatal("accepted a changed UDP port after synchronization")
	}
	g.Rules = []SecurityGroupRule{}
	if err := json.Unmarshal([]byte(`{"locations":[{"externalId":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa","status":"available"}]}`), &g); err != nil {
		t.Fatal(err)
	}
	if _, removed, _ := g.SyncedCloudRule(id, uuid, in); removed {
		t.Fatal("treated an empty native inventory as proof of deletion")
	}
}
