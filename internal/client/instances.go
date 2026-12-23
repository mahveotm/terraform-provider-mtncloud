package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Instance struct {
	ShutdownDays         int64           `json:"shutdownDays"`
	ExpireDays           int64           `json:"expireDays"`
	PowerSchedule        json.RawMessage `json:"powerSchedule"`
	StatusDate           string          `json:"statusDate"`
	server               agentServer
	multipleServers      bool
	incompleteInterfaces bool
	ID                   int64            `json:"id"`
	Name                 string           `json:"name"`
	Status               string           `json:"status"`
	StatusMsg            string           `json:"statusMessage"`
	IPAddress            string           `json:"ipAddress"`
	ExternalIP           string           `json:"externalIp"`
	NetworkID            int64            `json:"-"` // Primary private network from interfaces.
	AdditionalNetworkIDs []int64          `json:"-"`
	DataVolumes          []InstanceVolume `json:"-"`
	Containers           []int64          `json:"containers"`
	Cloud                ObjectRef        `json:"cloud"`
	Site                 ObjectRef        `json:"site"`
	Group                ObjectRef        `json:"group"`
	InstanceType         ObjectRef        `json:"instanceType"`
	Type                 string           `json:"type"`
	Description          string           `json:"description"`
	Environment          string           `json:"environment"`
	InstanceContext      *string          `json:"instanceContext"`
	Tags                 []struct {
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
	Name                 string
	CloudID              int64
	NetworkID            int64
	AdditionalNetworkIDs []int64
	DataVolumes          []InstanceVolume
	SecurityGroupIDs     []int64
	RootVolumeBytes      int64
	Type                 string
	GroupID              int64
	LayoutID             int64
	PlanID               int64
	ResourcePoolID       string
	Description          string
	Environment          string
	Labels               []string
	Tags                 map[string]string
	AvailabilityZone     string
	OSExternalNetworkID  string
	CreateUser           bool
	InstallAgent         bool
	WorkflowID           *int64
	ShutdownDays         *int64
	ExpireDays           *int64
	CreateBackup         *bool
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
	check := func() error {
		if input.OSExternalNetworkID != "" || input.WorkflowID != nil || input.CreateBackup != nil && *input.CreateBackup {
			return fmt.Errorf("placement policy cannot verify external networks, workflow or backup destinations")
		}
		pl, err := c.placementPolicy.scope(input.GroupID, input.CloudID, projectNumber(input.ResourcePoolID))
		if err != nil {
			return err
		}
		return c.verifyNetworks(ctx, pl, input.NetworkID, input.AdditionalNetworkIDs)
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
	// Leave IP assignment to each selected network.
	var interfaces []map[string]any
	for i, id := range append([]int64{input.NetworkID}, input.AdditionalNetworkIDs...) {
		interfaces = append(interfaces, map[string]any{"network": map[string]string{"id": fmt.Sprintf("network-%d", id)}, "primaryInterface": i == 0})
	}
	payload["networkInterfaces"] = interfaces
	disks := []InstanceVolume{{Name: "root", SizeGB: input.RootVolumeBytes / gib}}
	var volumes []map[string]any
	for i, disk := range append(disks, input.DataVolumes...) {
		volumes = append(volumes, map[string]any{"id": -1, "name": disk.Name, "rootVolume": i == 0, "size": disk.SizeGB, "storageType": 11, "datastoreId": "auto"})
	}
	payload["volumes"] = volumes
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
		payload["taskSetId"] = *input.WorkflowID
	}
	if input.ShutdownDays != nil {
		instancePayload["shutdownDays"] = *input.ShutdownDays
	}
	if input.ExpireDays != nil {
		instancePayload["expireDays"] = *input.ExpireDays
	}
	if c.PlacementEnforced() {
		// Never rely on a platform backup default with an unknown destination.
		instancePayload["createBackup"] = false
	} else if input.CreateBackup != nil {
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
	if err := c.doChecked(ctx, http.MethodPost, "/instances", nil, payload, &response, check); err != nil {
		return nil, err
	}
	if response.Instance.ID <= 0 {
		return nil, fmt.Errorf("create response missing instance ID")
	}
	return &Instance{ID: response.Instance.ID, Status: response.Instance.Status, IPAddress: response.Instance.IPAddress, ExternalIP: response.Instance.ExternalIP}, nil
}

type instanceInterface struct {
	// Only the exposure review interprets these nullable server NIC fields.
	// Malformed optional evidence must not prevent a legacy VM refresh.
	IPAddress, IPv6Address, PublicIPAddress, PublicIPv6Address json.RawMessage
	Network                                                    idRef `json:"network"`
	Primary                                                    *Flag `json:"primaryInterface"`
}

type InstanceDetail struct {
	Instance
	Volumes []struct {
		Name       string
		Size       int64
		RootVolume Flag
	}
	EnvironmentPrefix string
	Evars             []struct {
		Name  string
		Value any
	}
	ContainerDetails []struct {
		InternalIP string
		Server     agentServer
	}
	ConnectionInfo []struct{ IP string }
	Interfaces     []instanceInterface `json:"interfaces"`
}

// reviewInstance is for read-only reviews with a verified review session.
// Bind the returned object to the caller, project and any placement policy.
func (c *Client) reviewInstance(ctx context.Context, id, project int64, inventory *recoveryInventory) (*InstanceDetail, error) {
	path := fmt.Sprintf("/instances/%d", id)
	type detail struct {
		InstanceDetail
		AccountID int64
		Tenant    idRef
	}
	raw, err := getByID[json.RawMessage](c, ctx, path, "instance")
	if err != nil {
		return nil, fmt.Errorf("cannot read the selected instance (%s)", optionalReadIssue(err))
	}
	// The recovery review needs a second, stricter projection of the
	// same response. Keep it out of ordinary VM reads and refreshes.
	var d detail
	if json.Unmarshal(*raw, &d) != nil || inventory != nil && json.Unmarshal(*raw, inventory) != nil {
		return nil, fmt.Errorf("cannot read the selected instance (unreadable response)")
	}
	vm, err := d.checkedInstance(id, true)
	if err != nil || projectNumber(vm.Config.ResourcePoolID) != project || vm.Cloud.ID <= 0 || d.AccountID <= 0 || d.Tenant.ID != 0 && d.Tenant.ID != d.AccountID ||
		c.expectedTenantID != d.AccountID {
		return nil, fmt.Errorf("cannot verify the requested VM, tenant, cloud and project")
	}
	if c.PlacementEnforced() {
		if _, err = c.confirmInstance(ctx, vm); err != nil {
			return nil, fmt.Errorf("instance placement could not be confirmed")
		}
	}
	return &d.InstanceDetail, nil
}

func (c *Client) getInstance(ctx context.Context, id int64) (*Instance, error) {
	var response struct {
		Detail InstanceDetail `json:"instance"`
	}
	if err := c.get(ctx, fmt.Sprintf("/instances/%d", id), nil, &response); err != nil {
		return nil, err
	}
	return response.Detail.checkedInstance(id, c.PlacementEnforced())
}

func (detail *InstanceDetail) checkedInstance(id int64, verifyInterfaces bool) (*Instance, error) {
	vm := &detail.Instance
	if vm.ID != id || id <= 0 {
		return nil, fmt.Errorf("expected instance %d, got ID %d", id, vm.ID)
	}
	instance := detail.Normalize()
	if verifyInterfaces {
		// Normalize can drop a sparse secondary card or replace the primary
		// with a server observation. Check both views against the final ID set.
		observed := append([]int64{instance.NetworkID}, instance.AdditionalNetworkIDs...)
		for _, cards := range [][]instanceInterface{detail.Interfaces, instance.server.Interfaces} {
			if len(cards) == 0 {
				continue
			}
			seen := map[int64]bool{}
			for _, card := range cards {
				network := card.Network.ID
				if network <= 0 || seen[network] || !slices.Contains(observed, network) {
					instance.incompleteInterfaces = true
				}
				seen[network] = true
			}
			if len(cards) != len(observed) {
				instance.incompleteInterfaces = true
			}
		}
	}
	return instance, nil
}

func completeInterfaces(cards []instanceInterface) bool {
	primary := 0
	for _, card := range cards {
		if card.Network.ID <= 0 {
			return false
		}
		if card.Primary != nil && *card.Primary {
			primary++
		}
	}
	return primary == 1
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

	// After MTN resizes a VM the top-level primary flags can all be
	// null. The single server still identifies its actual primary NIC.
	interfaces := detail.Interfaces
	if len(detail.ContainerDetails) == 1 && !completeInterfaces(interfaces) {
		server := detail.ContainerDetails[0].Server.Interfaces
		if len(server) >= len(interfaces) && completeInterfaces(server) {
			interfaces = server
		}
	}
	if interfaces != nil {
		vm.AdditionalNetworkIDs = []int64{}
	}
	for _, nic := range interfaces {
		if (nic.Primary != nil && *nic.Primary) || len(interfaces) == 1 {
			vm.NetworkID = nic.Network.ID
		} else if nic.Network.ID > 0 {
			vm.AdditionalNetworkIDs = append(vm.AdditionalNetworkIDs, nic.Network.ID)
		}
	}
	if detail.Volumes != nil {
		vm.DataVolumes = []InstanceVolume{}
	}
	for _, v := range detail.Volumes {
		if !v.RootVolume {
			vm.DataVolumes = append(vm.DataVolumes, InstanceVolume{Name: v.Name, SizeGB: v.Size})
		}
	}
	vm.multipleServers = len(detail.ContainerDetails) > 1
	if len(detail.ContainerDetails) == 1 {
		container := detail.ContainerDetails[0]
		vm.server = container.Server
		if vm.IPAddress == "" {
			vm.IPAddress = container.InternalIP
		}
		if vm.IPAddress == "" {
			vm.IPAddress = container.Server.InternalIP
		}
	}
	if vm.IPAddress == "" {
		var candidates []string
		for _, env := range detail.Evars {
			address, ok := env.Value.(string)
			if ok && strings.HasSuffix(env.Name, "_IP") && (detail.EnvironmentPrefix == "" || env.Name == detail.EnvironmentPrefix+"_IP") {
				candidates = append(candidates, address)
			}
		}
		if len(candidates) == 1 {
			vm.IPAddress = candidates[0]
		}
	}
	if vm.ExternalIP == "" && vm.IPAddress != "" {
		if len(detail.ContainerDetails) == 1 {
			if ip := detail.ContainerDetails[0].Server.ExternalIP; ip != "" && ip != vm.IPAddress {
				vm.ExternalIP = ip
				return vm
			}
		}
		for _, connection := range detail.ConnectionInfo {
			if connection.IP != "" && connection.IP != vm.IPAddress {
				vm.ExternalIP = connection.IP
				break
			}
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
	return c.deleteInstance(ctx, id, nil)
}

func (c *Client) deleteInstance(ctx context.Context, id int64, beforeDelete func() error) error {
	var out map[string]any
	return c.doChecked(ctx, http.MethodDelete, fmt.Sprintf("/instances/%d", id), map[string]string{"force": "on"}, nil, &out, beforeDelete)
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
	started := time.Now()
	status := "unknown"
	var lastMessage string
	var agentRequested, checkedHistory bool
	var stage string
	waitError := func(err error) error {
		if target == "suspended" && ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("MTN did not confirm suspension of instance %d (last status %q). Check the console before retrying. If the image does not support suspend, use stopped: %w", id, status, err)
		}
		if ctx.Err() == context.DeadlineExceeded {
			hint := stage
			if lastMessage != "" {
				hint += " " + lastMessage + "."
			}
			if (agentRequested || stage != "") && status == "provisioning" {
				hint += " Check the primary network route and firewall access to MTN Cloud for agent registration."
			}
			return fmt.Errorf("instance %d did not reach %s (last status %q).%s Check MTN Cloud activity before retrying: %w", id, target, status, hint, err)
		}
		return err
	}

	for {
		instance, err := c.pollInstance(ctx, id)
		if err != nil {
			return nil, waitError(err)
		}
		status = strings.ToLower(instance.Status)
		lastMessage = diagnosticText(instance.StatusMsg)
		agentRequested = instance.Config.NoAgent != nil && !bool(*instance.Config.NoAgent)
		// A deadline error cannot issue a history request. Sample once near the
		// deadline while the parent context still bounds this optional read.
		if end, ok := ctx.Deadline(); ok && !checkedHistory && status == "provisioning" && target == "running" && time.Until(end) <= 30*time.Second {
			checkedHistory = true
			stage = c.agentWaitHint(ctx, id)
		}
		if (status == target || instance.PowerState() == target) && (planID == 0 || instance.Plan.ID == planID) {
			return instance, nil
		}
		// An unsupported suspend may return to running. MTN can also take
		// several minutes in "suspending", so honor the caller's timeout
		// while the operation is still in progress.
		if target == "suspended" && instance.PowerState() == "running" && time.Since(started) >= 2*time.Minute {
			return nil, fmt.Errorf("instance %d is still running after MTN accepted suspend. The image may not support suspension. Check the console or use stopped", id)
		}
		if failedStatus(status) {
			return nil, &APIError{Message: c.InstanceFailure(ctx, instance)}
		}

		select {
		case <-ctx.Done():
			return nil, waitError(ctx.Err())
		case <-ticker.C:
		}
	}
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
