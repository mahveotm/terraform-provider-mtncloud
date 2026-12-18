package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCatalogOrderValidationAndSubmission(t *testing.T) {
	var posts atomic.Int32
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/catalog-item-types":
			fmt.Fprint(w, `{"catalogItemTypes":[{"id":5,"name":"Current","code":"demo","enabled":true,"context":"instance","type":"workflow"}]}`)
		case "GET /api/catalog/types/5":
			fmt.Fprint(w, `{"catalogItemType":{"id":5,"form":{"fieldGroups":[{"options":[
 {"fieldName":"password","type":"password","verifyPattern":"^secret-","requireOnCode":"enabled"},
 {"fieldName":"size","type":"number","minVal":1,"maxVal":5,"defaultValue":"2","visibleOnCode":"enabled:on"},
 {"fieldName":"enabled","type":"checkbox","defaultValue":true}
 ]}]}}}`)
		case "POST /api/catalog/orders":
			if posts.Add(1) == 2 {
				fmt.Fprint(w, `{"order":{"items":[]}}`)
				return
			}
			var in struct {
				Order struct {
					Items []struct {
						Type    struct{ Name string }
						Context string
						Targets []struct{ ID string }
						Config  struct {
							Enabled, Password string
							Size              int
						}
					}
				}
			}
			if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Order.Items) != 1 {
				t.Error("invalid order")
				return
			}
			item := in.Order.Items[0]
			if item.Type.Name != "Current" || item.Context != "instance" || len(item.Targets) != 1 || item.Targets[0].ID != "42" || item.Config.Size != 2 || item.Config.Enabled != "on" || item.Config.Password != "secret-test" {
				t.Error("incorrect target or form values")
			}
			fmt.Fprint(w, `{"order":{"items":[{"id":17}]}}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	})
	defer closeServer()
	req := CatalogOrderRequest{Code: "demo", InstanceID: 42, Values: map[string]any{}}
	if _, err := c.SubmitCatalogOrder(t.Context(), req); err == nil || !strings.Contains(err.Error(), "required field") {
		t.Fatalf("conditional password: %v", err)
	}
	req.Values["password"] = "secret-test"
	req.Values["size"] = 6
	if _, err := c.SubmitCatalogOrder(t.Context(), req); err == nil || !strings.Contains(err.Error(), "maximum") {
		t.Fatalf("size limit: %v", err)
	}
	delete(req.Values, "size")
	req.disallowDefaults = []string{"size"}
	if _, err := c.SubmitCatalogOrder(t.Context(), req); err == nil || !strings.Contains(err.Error(), "unexpected default") || posts.Load() != 0 {
		t.Fatalf("unsafe default should block submission: %v", err)
	}
	req.disallowDefaults = nil
	if id, err := c.SubmitCatalogOrder(t.Context(), req); err != nil || id != 17 {
		t.Fatalf("expected inventory item 17, got %d, %v", id, err)
	}
	if posts.Load() != 1 {
		t.Fatalf("got %d submissions, want one", posts.Load())
	}
	if _, err := c.SubmitCatalogOrder(t.Context(), req); !errors.Is(err, ErrCatalogOutcomeUnknown) || posts.Load() != 2 {
		t.Fatalf("missing receipt should stop without replay: %v", err)
	}
}

func TestCatalogExecutionFailure(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"item":{"id":7,"status":"ORDERED","execution":{"status":"failed"}}}`)
	})
	defer closeServer()
	if _, err := c.WaitForCatalogExecution(t.Context(), 7); err == nil || !strings.Contains(err.Error(), "failed") {
		t.Fatalf("expected workflow failure, got %v", err)
	}
}

// Boost Cache regression with synthetic IDs and amount: the item stayed ORDERED while the
// underlying provisioning request failed. Never copy task output to state.
func TestCatalogPricePolicyFailure(t *testing.T) {
	var reads atomic.Int32
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/catalog/items/91":
			fmt.Fprint(w, `{"item":{"id":91,"status":"ORDERED","execution":{"id":92,"status":"error"}}}`)
		case "GET /api/job-executions/92":
			if reads.Add(1) > 1 {
				http.Error(w, "secret", http.StatusForbidden)
				return
			}
			fmt.Fprint(w, `{"jobExecution":{"id":92,"process":{"events":[
 {"status":"success","output":"exceed price policy limits by NGN999.00"},
 {"status":"failed","output":"secret: exceed price policy limits by NGN123,456.78","error":"API request failed with HTTP status 400."},
 {"status":"pending"}]}}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	})
	defer closeServer()
	item, err := c.WaitForCatalogExecution(t.Context(), 91)
	if item == nil || err == nil || !strings.Contains(err.Error(), "91, execution 92") ||
		!strings.Contains(err.Error(), "over the limit") || !strings.Contains(err.Error(), "NGN 123,456.78") ||
		strings.Contains(err.Error(), "secret") {
		t.Fatalf("unexpected price diagnostic: %v", err)
	}
	if err = c.CatalogOrderFailure(t.Context(), item); err == nil || !strings.Contains(err.Error(), "92") || !strings.Contains(err.Error(), "unavailable") || strings.Contains(err.Error(), "secret") {
		t.Fatalf("expected safe fallback when execution is restricted: %v", err)
	}
}

func TestCatalogWaitInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"item":{"id":8,"status":"ORDERED","execution":{"status":"success"}}}`)
	})
	defer closeServer()
	check, err := c.waitCatalog(ctx, 8, func(context.Context) (bool, error) {
		cancel()
		return false, nil
	})
	if check.done || !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "item 8") {
		t.Fatalf("lost receipt on cancellation: %+v %v", check, err)
	}
}
