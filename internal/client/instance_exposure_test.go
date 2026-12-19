package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestExposureIncludesProjectDefault(t *testing.T) {
	// Shape observed in MTN, with synthetic IDs. A peer rule's placeholder
	// source is not a world permit, but the default IPv6 destination is.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("unexpected write %s", r.Method)
		}
		switch r.URL.Path {
		case "/api/whoami":
			fmt.Fprint(w, `{"user":{"id":9,"account":{"id":7}}}`)
		case "/api/instances/9":
			fmt.Fprint(w, `{"instance":{"id":9,"status":"running","accountId":7,"cloud":{"id":1},"config":{"resourcePoolId":"pool-3"},
				"interfaces":[{"network":{"id":8},"publicIpAddress":"192.0.2.8"}],
				"containerDetails":[{"server":{"interfaces":[{"network":{"id":8},"ipAddress":"10.0.0.8","ipv6Address":null,"publicIpAddress":null,"publicIpv6Address":null}]}}]}}`)
		case "/api/instances/9/security-groups":
			fmt.Fprint(w, `{"firewallEnabled":true,"securityGroups":[{"id":5,"accountId":7},{"id":4,"accountId":1}]}`)
		case "/api/options/zoneSecurityGroup":
			fmt.Fprint(w, `{"data":[{"id":4,"name":"default"}]}`)
		case "/api/security-groups/5":
			http.NotFound(w, r)
		case "/api/security-groups/4":
			fmt.Fprint(w, `{"securityGroup":{"id":4,"accountId":1,"active":true,"locations":[{"externalId":"00000000-0000-4000-8000-000000000001","zone":{"id":1},"zonePool":{"id":3},"status":"available"}],"rules":[
    {"id":1,"externalId":"00000000-0000-4000-8000-000000000002","ruleType":"custom","direction":"ingress","policy":"accept","protocol":"tcp","portRange":"5432","sourceType":"cidr","source":"10.0.0.0/25","destinationType":"instance"},
    {"id":2,"externalId":"00000000-0000-4000-8000-000000000003","direction":"egress","policy":"accept","protocol":"any","sourceType":"all","destinationType":"instance","destination":"::/0"},
    {"id":3,"externalId":"00000000-0000-4000-8000-000000000004","direction":"ingress","policy":"accept","protocol":"any","sourceType":"group","source":"0.0.0.0/0","sourceGroup":{"id":4}}
   ]}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c := govClient(t, srv.URL)
	c.httpClient.Transport = srv.Client().Transport
	got, err := c.ReviewInstanceExposure(t.Context(), 9, 3, true, []ExposurePermit{{Direction: "ingress", Protocol: "tcp", CIDR: "10.0.0.0/24", Ports: "5432"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.DefaultGroupID != 4 || !slices.Equal(got.Violations, []string{"public_ip", "group:4:rule:2:unexpected_permit"}) ||
		!slices.Equal(got.Unresolved, []string{"group:4:rule:3:peer_group", "group:5:unreadable"}) || len(got.Rules) != 3 || got.Rules[0].Result != "permitted" {
		t.Fatalf("unexpected exposure review: %+v", got)
	}
}
