package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestAccessReviewIncludesUntrackedUser(t *testing.T) {
	reads := map[string]string{
		"/api/whoami": `{"user":{"id":9,"account":{"id":41}}}`,
		"/api/roles":  `{"meta":{"total":2},"roles":[{"id":3},{"id":5}]}`,
		"/api/users":  `{"meta":{"total":2},"users":[{"id":9},{"id":10}]}`,
		"/api/users/9": `{"user":{"id":9,"accountId":41,"account":{"id":41},"enabled":true,"roles":[{"id":3}],
			"access":{"features":[{"code":"admin-users","access":"read"}]}}}`,
		"/api/users/10": `{"user":{"id":10,"accountId":41,"account":{"id":41},"enabled":true,"roles":[{"id":5},{"id":3}],
			"access":{"features":[{"code":"admin-users","access":"full"},{"code":"operations-approvals","access":"full"}]}}}`,
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/api/users/10" && req.URL.Query().Get("includeAccess") != "true" {
			t.Error("effective permissions were not requested")
		}
		fmt.Fprint(w, reads[req.URL.Path])
	}))
	defer srv.Close()
	c := govClient(t, srv.URL)
	c.httpClient.Transport = srv.Client().Transport
	r, err := c.ReviewAccess(t.Context(), AccessReviewPolicy{
		TenantID: 41, ExpectedUserIDs: []int64{9},
		IncompatibleRolePairs: [][2]int64{{5, 3}},
		ForbiddenFeaturePairs: [][2]FeatureGrant{{{"admin-users", "full"}, {"operations-approvals", "full"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.Complete || !slices.Equal(r.Unresolved, []string{"user:9:missing_feature:operations-approvals"}) ||
		!slices.Equal(r.Conflicts, []string{"user:10:forbidden_features:admin-users=full:operations-approvals=full", "user:10:incompatible_roles:3:5"}) {
		t.Fatalf("unexpected findings: %+v", r)
	}
}
