package client

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// MTN exposes the network load balancer editor via the public lboperate.terraform
// task. A task execution is not proof of success: inspect its executeTask event.
type lbReply struct {
	Success       bool
	Retryable     bool
	Action, Error string
	AlreadyGone   bool
	Piece         struct {
		ID   string
		Tags []string
	}
	Result struct {
		FloatingIP      *PublicIP  `json:"floatingip"`
		FloatingIPPools []LBIPPool `json:"floatingIpPools"`
		LoadBalancer    *LBObject
		LoadBalancers   []lbObjectID
		Total           *int
		CanManage       bool
		Steps           []struct {
			Kind, ID         string
			Created, Applied bool
		}
	}
}
type lbObjectID struct {
	ID       string
	Floating string `json:"vip_floating"`
	Known    bool   `json:"vip_floating_known"`
}

type lbJob struct {
	ID      int64
	Status  string
	Process struct {
		Events []struct {
			ProcessType struct{ Code string }
			Output      string
		}
	}
}

func (c *Client) lbTask(ctx context.Context) (int64, error) {
	if id := c.lbTaskID.Load(); id != 0 {
		return id, nil
	}
	type lbTask struct {
		ID               int64
		Visibility, Code string
		TaskType         struct{ Code string }
	}
	tasks, err := listInventory(c, ctx, "/tasks", "tasks", func(t *lbTask) int64 { return t.ID })
	if err != nil {
		return 0, fmt.Errorf("finding load balancer task: %w", err)
	}
	var id int64
	for _, t := range tasks {
		if t.Code == "lboperate.terraform" && t.Visibility == "public" && t.TaskType.Code == "octaviaLbOperations" {
			if id != 0 {
				return 0, fmt.Errorf("ambiguous load balancer operations task")
			}
			id = t.ID
		}
	}
	if id <= 0 {
		return 0, fmt.Errorf("role must have access to the lboperate.terraform task")
	}
	c.lbTaskID.Store(id)
	return id, nil
}

func (r lbReply) consoleTimeout() bool {
	text := strings.ToLower(r.Error)
	return strings.Contains(text, "console did not answer in time") || strings.Contains(text, "nothing was read or changed") || (r.Action == "" && strings.Contains(text, "signal") && strings.Contains(text, "timeout"))
}

func (c *Client) runLB(ctx context.Context, action string, options map[string]any) (lbReply, error) {
	// A console timeout can end a read with an empty action. Never replay
	// writes here, even if a timeout leaves the outcome uncertain.
	for attempt := 0; ; attempt++ {
		reply, err := c.runLBOnce(ctx, action, options)
		if err == nil || attempt >= 2 || (action != "read" && action != "list") || (!reply.Retryable && !reply.consoleTimeout()) {
			return reply, err
		}
		select {
		case <-ctx.Done():
			return reply, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

func (c *Client) runLBOnce(ctx context.Context, action string, options map[string]any) (lbReply, error) {
	var reply lbReply
	task, err := c.lbTask(ctx)
	if err != nil {
		return reply, err
	}
	options["action"] = action
	payload := map[string]any{"job": map[string]any{"name": "tf-lb-" + action + "-" + rand.Text()[:8], "targetType": "appliance", "customOptions": options}}
	started, err := createObj[lbJob](c, ctx, fmt.Sprintf("/tasks/%d/execute", task), "jobExecution", payload)
	if err != nil {
		return reply, fmt.Errorf("starting load balancer %s: %w", action, err)
	}
	if started.ID <= 0 {
		return reply, fmt.Errorf("load balancer %s returned no job ID", action)
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	for attempt := 0; ; attempt++ {
		job, err := getByID[lbJob](c, ctx, fmt.Sprintf("/job-executions/%d", started.ID), "jobExecution")
		if err != nil && (!IsNotFound(err) || attempt >= 6) {
			return reply, fmt.Errorf("checking job %d: %w", started.ID, err)
		}
		if job != nil {
			if job.ID != started.ID {
				return reply, fmt.Errorf("unexpected response for job %d", started.ID)
			}
			switch job.Status {
			case "new", "queued", "pending", "running", "":
			default:
				for _, event := range job.Process.Events {
					if event.ProcessType.Code != "executeTask" || event.Output == "" {
						continue
					}
					if json.Unmarshal([]byte(event.Output), &reply) != nil {
						return lbReply{}, fmt.Errorf("invalid load balancer answer in job %d", job.ID)
					}
					if reply.Success && job.Status != "success" && job.Status != "complete" {
						reply.Success = false
						return reply, fmt.Errorf("load balancer job %d did not complete successfully", job.ID)
					}
					if !reply.Success {
						// The plugin may echo inputs or implementation details in its error.
						reason := "review the failed job in the MTN console"
						if reply.consoleTimeout() {
							reason = "the console timed out"
						}
						return reply, fmt.Errorf("load balancer %s refused in job %d: %s", action, job.ID, reason)
					}
					if reply.Action != action {
						return lbReply{}, fmt.Errorf("unexpected action in job %d", job.ID)
					}
					return reply, nil
				}
				return reply, fmt.Errorf("job %d ended without a load balancer answer", job.ID)
			}
		}
		select {
		case <-ctx.Done():
			return reply, fmt.Errorf("waiting for job %d: %w", started.ID, ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}
