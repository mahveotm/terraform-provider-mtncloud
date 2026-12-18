package client

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

// A monitor write only carries a pool ID. Replacing a monitor outside
// Terraform must never let the previous owner's destroy delete its successor.
func TestLBMonitorDeleteChecksOwnership(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/tasks":
			fmt.Fprint(w, `{"tasks":[{"id":1,"code":"lboperate.terraform","visibility":"public","taskType":{"code":"octaviaLbOperations"}}]}`)
		case "POST /api/tasks/1/execute":
			var req struct {
				Job struct {
					CustomOptions struct{ Action, NetworkID, LBID string }
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			opts := req.Job.CustomOptions
			if opts.Action != "read" || opts.NetworkID != "4" || opts.LBID != "lb" {
				t.Errorf("unexpected operation %+v", opts)
			}
			fmt.Fprint(w, `{"jobExecution":{"id":7}}`)
		case "GET /api/job-executions/7":
			const output = `{"success":true,"action":"read","result":{"loadbalancer":{"id":"lb","provisioning_status":"ACTIVE","pools":[{"id":"pool","healthmonitor":{"id":"replacement"}}]}}}`
			fmt.Fprintf(w, `{"jobExecution":{"id":7,"status":"complete","process":{"events":[{"processType":{"code":"executeTask"},"output":%q}]}}}`, output)
		default:
			t.Error(r.URL.Path)
			http.NotFound(w, r)
		}
	})
	defer closeServer()
	ref := LBRef{Kind: "monitor", NetworkID: 4, LoadBalancerID: "lb", PoolID: "pool", ID: "old"}
	if _, err := c.WriteLoadBalancer(t.Context(), ref, "delete", LBSpec{}); err != nil {
		t.Fatal(err)
	}
}

func TestLBMemberUpdateIncludesZeroAndFalse(t *testing.T) {
	input := LBSpec{Name: "backend", Address: "192.0.2.1", Port: 443}
	payload := input.payload("member", "update")
	if payload["weight"] != int64(0) || payload["adminStateUp"] != false || payload["address"] != nil || payload["port"] != nil {
		t.Fatalf("unexpected payload %v", payload)
	}
	if input.matches("member", &LBObject{Name: input.Name, Address: input.Address, Port: input.Port, Weight: 1, Enabled: true, enabledPresent: true, weightPresent: true}) {
		t.Fatal("stale member was accepted")
	}
}

func TestLBIncompleteSnapshot(t *testing.T) {
	var lb LBObject
	if err := json.Unmarshal([]byte(`{"pools":[{"id":"pool"},{"id":"empty","healthmonitor":null}],"members":[{},{"admin_state_up":false,"weight":0}]}`), &lb); err != nil {
		t.Fatal(err)
	}
	ref := LBRef{Kind: "monitor", PoolID: "pool", ID: "old"}
	if _, err := ref.selectObject(&lb); err == nil {
		t.Fatal("omitted monitor treated as deleted")
	}
	if err := json.Unmarshal([]byte(`{"id":"pool","provisioning_status":"ACTIVE","listeners":[],"members":[],"protocol":"TCP","lb_algorithm":"ROUND_ROBIN","admin_state_up":true}`), &lb.Pools[0]); err != nil {
		t.Fatal(err)
	}
	if obj, err := ref.selectObject(&lb); err != nil || obj != nil {
		t.Fatal("expanded pool without monitor not recognized")
	}
	ref.PoolID = "empty"
	if obj, err := ref.selectObject(&lb); err != nil || obj != nil {
		t.Fatal("explicit null not recognized")
	}
	spec := LBSpec{}
	if spec.matches("member", &lb.Members[0]) || !spec.matches("member", &lb.Members[1]) {
		t.Fatal("missing settings confused with explicit zero and false")
	}
}

func TestLBPolicyDeleteRechecksFinalIdentity(t *testing.T) {
	ref := LBRef{Kind: "l7policy", ListenerID: "listener", ID: "original"}
	route := LBRoute{Position: 1, Action: "REJECT", Rules: []LBCondition{{Type: "PATH", Compare: "STARTS_WITH", Value: "/", Enabled: true}}}
	spec := LBSpec{LBRoute: route}
	rows := []LBObject{{ID: ref.ID, LBRoute: route, Enabled: true, Status: "ACTIVE"}}
	lb := &LBObject{Listeners: []LBObject{{ID: ref.ListenerID, Policies: rows}}}
	if !ref.canDeletePolicy(lb, spec) {
		t.Fatal("original policy should be removable")
	}
	rows[0].ID = "replacement"
	if ref.canDeletePolicy(lb, spec) {
		t.Fatal("same position and rules do not prove ownership")
	}
}
