package client

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MTN can accept an attach even when the primary network has no route to the pool.
// If router details are unavailable, let the attach and readback decide.
func (c *Client) checkFloatingRouter(ctx context.Context, networkID int64, pool string) error {
	if networkID <= 0 {
		return nil
	}
	routers, err := c.ListRouters(ctx)
	if err != nil {
		return nil
	}
	for _, router := range routers {
		if !slices.Contains(router.InternalNetworkIDs(), networkID) {
			continue
		}
		gateway := router.ExternalNetwork
		if strings.EqualFold(gateway.Name, pool) || (gateway.Name == "" && gateway.ID > 0) {
			return nil
		}
	}
	return fmt.Errorf("floating IP pool %q requires a router connecting primary network %d to that external network. If Terraform creates the router, add it to depends_on", pool, networkID)
}

// ProvisioningFloatingPool resolves the project's allocation pool before the
// VM exists. A router's external network ID is not a floating pool ID.
func (c *Client) ProvisioningFloatingPool(ctx context.Context, cloud, network int64, project, name string) (string, error) {
	if err := c.checkFloatingRouter(ctx, network, name); err != nil {
		return "", err
	}
	return c.floatingPool(ctx, map[string]string{"zoneId": strconv.FormatInt(cloud, 10), "resourcePoolId": project}, name)
}

func (c *Client) floatingPool(ctx context.Context, query map[string]string, name string) (string, error) {
	var options struct {
		Data []struct {
			Name  string
			Value any
		}
	}
	if err := c.get(ctx, "/options/openStack/openstackFloatingIpOptions", query, &options); err != nil {
		return "", err
	}
	var pool string
	for _, option := range options.Data {
		code, ok := option.Value.(string)
		if !ok || !strings.HasPrefix(code, "pool-") || !strings.EqualFold(option.Name, name) {
			continue
		}
		if id, err := strconv.ParseInt(strings.TrimPrefix(code, "pool-"), 10, 64); err != nil || id <= 0 {
			continue
		}
		if pool != "" && pool != code {
			return "", fmt.Errorf("multiple floating IP pools named %q", name)
		}
		pool = code
	}
	if pool == "" {
		return "", fmt.Errorf("no floating IP pool %q in the selected scope", name)
	}
	return pool, nil
}

// SetFloatingIP releases only the address recorded by the resource. A different
// address can belong to a user or another Terraform resource.
func (c *Client) SetFloatingIP(ctx context.Context, vm *Instance, previousIP, pool string) (*Instance, error) {
	if len(vm.Containers) != 1 || vm.Containers[0] <= 0 {
		return nil, fmt.Errorf("instance %d needs exactly one server to manage a floating IP", vm.ID)
	}
	if vm.ExternalIP != previousIP {
		return nil, fmt.Errorf("instance %d has an unexpected external IP, refusing to change it", vm.ID)
	}
	container := vm.Containers[0]
	action := "detach-floating-ip"
	payload := map[string]any{}
	if pool != "" {
		if previousIP != "" {
			return nil, fmt.Errorf("release the previous floating IP before attaching another")
		}
		if err := c.checkFloatingRouter(ctx, vm.NetworkID, pool); err != nil {
			return nil, err
		}
		code, err := c.floatingPool(ctx, map[string]string{"containerId": strconv.FormatInt(container, 10)}, pool)
		if err != nil {
			return nil, err
		}
		payload["config"] = map[string]string{"osExternalNetworkId": code}
		action = "attach-floating-ip"
	} else if previousIP == "" {
		return vm, nil
	}
	// The container endpoint changes whichever address is currently bound.
	// Verify ownership again after any rate limit or session renewal.
	check := func() error {
		current, err := c.GetInstance(ctx, vm.ID)
		if err != nil {
			return err
		}
		if len(current.Containers) != 1 || current.Containers[0] != container {
			return fmt.Errorf("instance %d changed servers, refusing to change its floating IP", vm.ID)
		}
		if current.ExternalIP != previousIP {
			return fmt.Errorf("instance %d has an unexpected external IP, refusing to change it", vm.ID)
		}
		return nil
	}
	if err := c.doWithChecks(ctx, http.MethodPut, fmt.Sprintf("/containers/%d/%s", container, action), nil, payload, nil, nil, check); err != nil {
		return nil, err
	}
	for {
		got, err := c.pollInstance(ctx, vm.ID)
		if err != nil {
			return nil, fmt.Errorf("MTN accepted %s but confirmation failed. Check the address on container %d before retrying: %w", action, container, err)
		}
		if got.Status == "failed" || got.Status == "error" {
			return nil, fmt.Errorf("instance %d entered %s", vm.ID, got.Status)
		}
		if (got.ExternalIP != "") == (pool != "") {
			return got, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("MTN accepted %s for instance %d but did not confirm the change. Check the address on container %d before retrying: %w", action, vm.ID, container, ctx.Err())
		case <-time.After(10 * time.Second):
		}
	}
}
