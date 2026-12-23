package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestDeletionConfirmation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()
		writes, reads := 0, 0
		err := deleteAndWait(ctx, "instance", 7, func() error {
			writes++
			return nil
		}, func() (deletionCheck, error) {
			reads++
			switch reads {
			case 1, 2: // Cleaning up a failed build.
				return deletionCheck{status: "failed"}, nil
			case 3:
				return deletionCheck{}, &APIError{StatusCode: http.StatusTooManyRequests}
			case 4:
				return deletionCheck{}, &APIError{StatusCode: http.StatusServiceUnavailable}
			case 5:
				return deletionCheck{status: "pendingRemoval"}, nil
			default:
				return deletionCheck{}, &APIError{StatusCode: http.StatusNotFound}
			}
		})
		if err != nil || writes != 1 || reads != 6 {
			t.Fatalf("writes=%d reads=%d err=%v", writes, reads, err)
		}
	})
}

func TestPendingRemovalTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		err := deleteAndWait(ctx, "network", 10, func() error {
			t.Fatal("repeated pending deletion")
			return nil
		}, func() (deletionCheck, error) {
			return deletionCheck{status: "pendingRemoval"}, nil
		})
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "pendingRemoval") {
			t.Fatalf("missing status or deadline: %v", err)
		}
	})
}

func TestInstanceDeletionFailure(t *testing.T) {
	deleted := false
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/instances/7":
			if deleted {
				fmt.Fprint(w, `{"instance":{"id":7,"status":"error"}}`)
				return
			}
			fmt.Fprint(w, `{"instance":{"id":7,"status":"running"}}`)
		case "DELETE /api/instances/7":
			deleted = true
			w.WriteHeader(http.StatusAccepted)
		case "GET /api/processes":
			fmt.Fprint(w, `{"processes":[{"instanceId":7,"status":"failed","events":[{"status":"failed","error":"disk still attached"}]}]}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	defer closeServer()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := c.DeleteInstanceAndWait(ctx, 7); err == nil || !strings.Contains(err.Error(), "disk still attached") {
		t.Fatalf("missing deletion failure: %v", err)
	}
}

const stateRefusal = "Unable to remove instance while in its current state. Please wait and try again later."

func TestProvisioningDeletionRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		reads, writes := 0, 0
		err := deleteAndWait(ctx, "instance", 7, func() error {
			writes++
			switch reads {
			case 1:
				return &APIError{StatusCode: 400, Message: stateRefusal}
			case 3:
				return nil
			default:
				t.Fatalf("unexpected DELETE after read %d", reads)
				return nil
			}
		}, func() (deletionCheck, error) {
			reads++
			switch reads {
			case 1, 2:
				return deletionCheck{status: "provisioning"}, nil
			case 3, 4:
				return deletionCheck{status: "running"}, nil
			default:
				return deletionCheck{}, &APIError{StatusCode: 404}
			}
		})
		if err != nil || writes != 2 || reads != 5 {
			t.Fatalf("writes=%d reads=%d err=%v", writes, reads, err)
		}
	})
}

func TestProvisioningDeletionDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		writes := 0
		err := deleteAndWait(ctx, "instance", 7, func() error {
			writes++
			return &APIError{StatusCode: 400, Message: stateRefusal}
		}, func() (deletionCheck, error) {
			return deletionCheck{status: "provisioning"}, nil
		})
		if writes != 1 || !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "refused deletion during provisioning") {
			t.Fatalf("writes=%d err=%v", writes, err)
		}
	})
}

func TestUnrelatedDeleteRefusals(t *testing.T) {
	refusal := &APIError{StatusCode: 400, Message: stateRefusal}
	if provisioningDeleteRefused("network", "provisioning", refusal) ||
		provisioningDeleteRefused("instance", "provisioning", fmt.Errorf("authenticate MTN Cloud request: %w", refusal)) ||
		provisioningDeleteRefused("instance", "running", refusal) ||
		provisioningDeleteRefused("instance", "provisioning", &APIError{StatusCode: 403, Message: stateRefusal}) ||
		provisioningDeleteRefused("instance", "provisioning", &APIError{StatusCode: 400, Message: "protected instance"}) {
		t.Fatal("unsafe deletion retry")
	}
}
