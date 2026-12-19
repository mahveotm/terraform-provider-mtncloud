package client

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// ExposurePermit is a maximum allowed destination port interval and remote
// prefix. Direction selects the source (ingress) or destination (egress).
type ExposurePermit struct {
	Direction, Protocol, CIDR, Ports string
}

type exposureRange struct {
	ExposurePermit
	prefix    netip.Prefix
	low, high int
}

func (p ExposurePermit) parse() (exposureRange, error) {
	var r exposureRange
	if p.Direction != "ingress" && p.Direction != "egress" {
		return r, fmt.Errorf("expected ingress or egress")
	}
	prefix, err := netip.ParsePrefix(p.CIDR)
	if err != nil || prefix.Addr().Is4In6() || prefix.Masked().String() != p.CIDR {
		return r, fmt.Errorf("use a canonical IPv4 or IPv6 remote CIDR")
	}
	r.ExposurePermit, r.prefix = p, prefix
	switch p.Protocol {
	case "any", "icmp":
		if p.Ports != "" {
			return r, fmt.Errorf("omit ports for any or icmp")
		}
	case "tcp", "udp":
		from, to, span := strings.Cut(p.Ports, "-")
		if !span {
			to = from
		}
		a, ea := strconv.ParseUint(from, 10, 16)
		b, eb := strconv.ParseUint(to, 10, 16)
		if ea != nil || eb != nil || a == 0 || b < a || strconv.FormatUint(a, 10) != from || strconv.FormatUint(b, 10) != to {
			return r, fmt.Errorf("specify a TCP or UDP destination port or ascending range within 1-65535")
		}
		r.low, r.high = int(a), int(b)
	default:
		return r, fmt.Errorf("expected tcp, udp, icmp or any")
	}
	return r, nil
}

func (r exposureRange) coveredBy(approved []exposureRange) bool {
	for _, a := range approved {
		if a.Direction == r.Direction && a.prefix.Bits() <= r.prefix.Bits() && a.prefix.Contains(r.prefix.Addr()) &&
			(a.Protocol == "any" || a.Protocol == r.Protocol && a.low <= r.low && a.high >= r.high) {
			return true
		}
	}
	return false
}

type exposureRule struct {
	SecurityGroupRule
	RuleType                      string
	SourceGroup, DestinationGroup *idRef
}

// MTN's synced OpenStack rows have cloud UUIDs, nullable enabled and no
// ethertype. In the observed default group, an egress row used "instance"
// with a destination CIDR, and ingress TCP carried its service in portRange.
// Never interpret a peer group's placeholder 0/0 as a CIDR permit.
func (r exposureRule) permit() (exposureRange, string) {
	var zero exposureRange
	if r.Policy != "accept" {
		return zero, "policy_unresolved"
	}
	if r.SourceGroup != nil || r.DestinationGroup != nil || r.SourceType == "group" || r.DestinationType == "group" {
		return zero, "peer_group"
	}
	if r.RuleType != "" && r.RuleType != "custom" && r.RuleType != "customRule" {
		return zero, "rule_type"
	}
	synced := cloudUUID.MatchString(r.ExternalID)
	kind, remote := r.SourceType, r.Source
	if r.Direction == "egress" {
		kind, remote = r.DestinationType, r.Destination
		if synced && kind == "instance" && r.SourceType == "all" && r.Protocol == "any" && (remote == "0.0.0.0/0" || remote == "::/0") {
			kind = "cidr"
		}
	}
	if kind != "cidr" {
		return zero, "remote_unresolved"
	}
	p := ExposurePermit{Direction: r.Direction, CIDR: remote, Protocol: strings.ToLower(r.Protocol), Ports: r.DestinationPortRange}
	family := ruleFamily(remote)
	if r.Ethertype != "" && !strings.EqualFold(family, r.Ethertype) {
		return zero, "family_mismatch"
	}
	switch p.Protocol {
	case "all":
		p.Protocol = "any"
	case "icmpv6", "ipv6-icmp":
		if family != "IPv6" {
			return zero, "family_mismatch"
		}
		p.Protocol = "icmp"
	case "tcp", "udp":
		if synced && r.RuleType == "custom" && r.PortRange != "" {
			if p.Ports != "" && p.Ports != r.PortRange {
				return zero, "ambiguous_ports"
			}
			p.Ports = r.PortRange
		}
	}
	parsed, err := p.parse()
	if err != nil {
		return zero, "unrecognized_permit"
	}
	return parsed, ""
}
