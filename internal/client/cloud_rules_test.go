package client

import "testing"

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
	rule, err := matchCloudRule(rules, tag)
	if err != nil || rule == nil || rule.Prefix != "1234abcd" || rule.Input.Name != "https" || rule.Input.Source != "203.0.113.10/32" {
		t.Fatalf("managed rule = %+v, %v", rule, err)
	}
	rule.Input.PortRange = "443"
	if ValidateCloudRule(rule.Input) == nil {
		t.Fatal("accepted source filter the workflow would discard")
	}
	rules["5678abcd"] = rules["1234abcd"]
	if _, err := matchCloudRule(rules, tag); err == nil {
		t.Fatal("ambiguous ownership")
	}
}
