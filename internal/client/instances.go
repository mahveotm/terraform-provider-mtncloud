package client

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Instance struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Status          string    `json:"status"`
	StatusMsg       string    `json:"statusMessage"`
	IPAddress       string    `json:"ipAddress"`
	ExternalIP      string    `json:"externalIp"`
	NetworkID       int64     `json:"-"` // Primary private network from interfaces.
	Cloud           ObjectRef `json:"cloud"`
	Site            ObjectRef `json:"site"`
	Group           ObjectRef `json:"group"`
	InstanceType    ObjectRef `json:"instanceType"`
	Type            string    `json:"type"`
	Description     string    `json:"description"`
	Environment     string    `json:"environment"`
	InstanceContext *string   `json:"instanceContext"`
	Tags            []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"tags"`
	Plan   ObjectRef `json:"plan"`
	Layout ObjectRef `json:"layout"`
	Labels []string  `json:"labels"`
	Config struct {
		ResourcePoolID   any    `json:"resourcePoolId"`
		AvailabilityZone string `json:"availabilityZone"`
		CreateUser       *Flag  `json:"createUser"`
		NoAgent          *Flag  `json:"noAgent"`
	} `json:"config"`
}

type CreateInstanceInput struct {
	Name                string
	CloudID             int64
	NetworkID           int64
	SecurityGroupIDs    []int64
	RootVolumeBytes     int64
	Type                string
	GroupID             int64
	LayoutID            int64
	PlanID              int64
	ResourcePoolID      string
	Description         string
	Environment         string
	Labels              []string
	Tags                map[string]string
	AvailabilityZone    string
	OSExternalNetworkID string
	CreateUser          bool
	InstallAgent        bool
	WorkflowID          *int64
	ShutdownDays        *int64
	ExpireDays          *int64
	CreateBackup        *bool
}

type UpdateInstanceInput struct {
	Description, Environment *string
	Labels                   []string
	Tags                     map[string]string
}

func (c *Client) ProvisionInstance(ctx context.Context, input CreateInstanceInput) (*Instance, error) {
	if input.NetworkID <= 0 {
		return nil, fmt.Errorf("network_id is required to provision an instance")
	}
	if input.CloudID <= 0 || input.GroupID <= 0 || input.LayoutID <= 0 || input.PlanID <= 0 || input.ResourcePoolID == "" || len(input.SecurityGroupIDs) == 0 {
		return nil, fmt.Errorf("provisioning requires a cloud, group, layout, plan, project and security group")
	}
	// Plan storage is reported in bytes. OpenStack expects a whole GiB size.
	const gib = 1 << 30
	if input.RootVolumeBytes < gib || input.RootVolumeBytes%gib != 0 {
		return nil, fmt.Errorf("invalid root volume size %d bytes for plan %d", input.RootVolumeBytes, input.PlanID)
	}
	instancePayload := map[string]any{
		"name": input.Name, "type": input.Type,
		"instanceType": map[string]string{"code": input.Type},
		"site":         map[string]int64{"id": input.GroupID},
		"layout":       map[string]int64{"id": input.LayoutID},
		"plan":         map[string]int64{"id": input.PlanID},
	}
	configPayload := map[string]any{
		"resourcePoolId": input.ResourcePoolID,
		"createUser":     input.CreateUser,
		"noAgent":        !input.InstallAgent,
	}
	payload := map[string]any{
		"instance": instancePayload,
		"config":   configPayload,
		"zoneId":   input.CloudID, "layoutSize": 1, "copies": 1,
		"securityGroups": idObjects(input.SecurityGroupIDs),
	}
	// Leave IP assignment to the selected network.
	payload["networkInterfaces"] = []map[string]any{{
		"network":          map[string]string{"id": fmt.Sprintf("network-%d", input.NetworkID)},
		"primaryInterface": true,
	}}
	payload["volumes"] = []map[string]any{{
		"id": -1, "name": "root", "rootVolume": true,
		"size": input.RootVolumeBytes / gib, "storageType": 11, "datastoreId": "auto",
	}}
	if len(input.Tags) > 0 {
		payload["tags"] = mapTags(input.Tags)
	}
	if len(input.Labels) > 0 {
		instancePayload["labels"] = input.Labels
	}
	if input.Description != "" {
		instancePayload["description"] = input.Description
	}
	if input.Environment != "" {
		instancePayload["instanceContext"] = input.Environment
	}
	if input.AvailabilityZone != "" {
		configPayload["availabilityZone"] = input.AvailabilityZone
	}
	if input.OSExternalNetworkID != "" {
		configPayload["osExternalNetworkId"] = input.OSExternalNetworkID
	}
	if input.WorkflowID != nil {
		instancePayload["workflow"] = map[string]any{"id": *input.WorkflowID}
	}
	if input.ShutdownDays != nil {
		instancePayload["shutdownDays"] = *input.ShutdownDays
	}
	if input.ExpireDays != nil {
		instancePayload["expireDays"] = *input.ExpireDays
	}
	if input.CreateBackup != nil {
		instancePayload["createBackup"] = *input.CreateBackup
	}

	var response struct {
		Instance struct {
			ID         int64
			Status     string
			IPAddress  string
			ExternalIP string
		} `json:"instance"`
	}
	if err := c.post(ctx, "/instances", payload, &response); err != nil {
		return nil, err
	}
	if response.Instance.ID <= 0 {
		return nil, fmt.Errorf("create response missing instance ID")
	}
	return &Instance{ID: response.Instance.ID, Status: response.Instance.Status, IPAddress: response.Instance.IPAddress, ExternalIP: response.Instance.ExternalIP}, nil
}

type InstanceDetail struct {
	Instance
	Interfaces []struct {
		Network idRef `json:"network"`
		Primary Flag  `json:"primaryInterface"`
	} `json:"interfaces"`
}

func (c *Client) GetInstance(ctx context.Context, id int64) (*Instance, error) {
	var response struct {
		Detail InstanceDetail `json:"instance"`
	}
	if err := c.get(ctx, fmt.Sprintf("/instances/%d", id), nil, &response); err != nil {
		return nil, err
	}
	vm := &response.Detail.Instance
	if vm.ID != id || id <= 0 {
		return nil, fmt.Errorf("expected instance %d, got ID %d", id, vm.ID)
	}
	return response.Detail.Normalize(), nil
}

func (detail *InstanceDetail) Normalize() *Instance {
	vm := &detail.Instance
	if vm.Group.ID == 0 && vm.Group.Name == "" {
		vm.Group = vm.Site
	}
	if vm.InstanceContext != nil {
		vm.Environment = *vm.InstanceContext
	}
	if vm.InstanceType.Code != "" {
		vm.Type = vm.InstanceType.Code
	}

	for _, nic := range detail.Interfaces {
		if nic.Primary || len(detail.Interfaces) == 1 {
			vm.NetworkID = nic.Network.ID
		}
	}
	return vm
}

func (c *Client) UpdateInstance(ctx context.Context, id int64, input UpdateInstanceInput) error {
	instancePayload := map[string]any{}
	if input.Description != nil {
		instancePayload["description"] = *input.Description
	}
	if input.Labels != nil {
		instancePayload["labels"] = input.Labels
	}
	if input.Environment != nil {
		instancePayload["instanceContext"] = *input.Environment
	}
	if input.Tags != nil {
		instancePayload["tags"] = mapTags(input.Tags)
	}
	if len(instancePayload) == 0 {
		return nil
	}
	return c.put(ctx, fmt.Sprintf("/instances/%d", id), map[string]any{"instance": instancePayload}, nil)
}

func (c *Client) ResizeInstance(ctx context.Context, id, planID int64) error {
	payload := map[string]any{"instance": map[string]any{"plan": map[string]any{"id": planID}}}
	var response map[string]any
	return c.put(ctx, fmt.Sprintf("/instances/%d/resize", id), payload, &response)
}

func (c *Client) DeleteInstance(ctx context.Context, id int64) error {
	return c.delete(ctx, fmt.Sprintf("/instances/%d", id), map[string]string{"force": "on"})
}

func (c *Client) WaitForInstanceStatus(ctx context.Context, id int64, target string, interval time.Duration) (*Instance, error) {
	return c.waitForInstance(ctx, id, strings.ToLower(target), 0, interval)
}

func (c *Client) WaitForInstancePlan(ctx context.Context, id, planID int64) error {
	_, err := c.waitForInstance(ctx, id, "running", planID, 5*time.Second)
	return err
}

func (c *Client) waitForInstance(ctx context.Context, id int64, target string, planID int64, interval time.Duration) (*Instance, error) {
	if interval == 0 {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		instance, err := c.GetInstance(ctx, id)
		if err != nil {
			return nil, err
		}
		status := strings.ToLower(instance.Status)
		if status == target && (planID == 0 || instance.Plan.ID == planID) {
			return instance, nil
		}
		if status == "failed" || status == "error" {
			return nil, &APIError{StatusCode: 500, Message: fmt.Sprintf("instance %d entered %s state: %s", id, status, c.failureDetail(ctx, id, instance.StatusMsg))}
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

// failureDetail enriches a failed-instance message with the most recent process
// history events, falling back to the status message alone on any error.
func (c *Client) failureDetail(ctx context.Context, id int64, statusMsg string) string {
	detail := strings.TrimSpace(statusMsg)
	events, err := c.GetInstanceHistory(ctx, id)
	if err == nil && len(events) > 0 {
		start := len(events) - 2
		if start < 0 {
			start = 0
		}
		recent := strings.Join(events[start:], "; ")
		if detail == "" {
			detail = recent
		} else {
			detail = detail + " (" + recent + ")"
		}
	}
	if detail == "" {
		return "no status message provided"
	}
	return detail
}

// GetInstanceHistory returns human-readable messages from the instance's process
// history, newest last. Only processes carrying an error/status message are kept.
func (c *Client) GetInstanceHistory(ctx context.Context, id int64) ([]string, error) {
	var response struct {
		Processes []struct {
			DisplayName string `json:"displayName"`
			ProcessType struct {
				Name string `json:"name"`
			} `json:"processType"`
			Status        string `json:"status"`
			StatusMessage string `json:"statusMessage"`
			Error         string `json:"error"`
		} `json:"processes"`
	}
	if err := c.get(ctx, fmt.Sprintf("/instances/%d/history", id), nil, &response); err != nil {
		return nil, err
	}
	messages := make([]string, 0, len(response.Processes))
	for _, process := range response.Processes {
		detail := process.Error
		if detail == "" {
			detail = process.StatusMessage
		}
		if strings.TrimSpace(detail) == "" {
			continue
		}
		name := process.DisplayName
		if name == "" {
			name = process.ProcessType.Name
		}
		if name == "" {
			name = process.Status
		}
		messages = append(messages, strings.TrimSpace(name+": "+detail))
	}
	return messages, nil
}

func NormalizeResourcePoolID(value string) string {
	text := strings.TrimSpace(value)
	if _, err := strconv.ParseInt(text, 10, 64); err == nil {
		return "pool-" + text
	}
	return text
}

func mapTags(tags map[string]string) []map[string]string {
	mapped := make([]map[string]string, 0, len(tags))
	for key, value := range tags {
		mapped = append(mapped, map[string]string{"name": key, "value": value})
	}
	return mapped
}
