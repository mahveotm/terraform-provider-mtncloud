package client

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// PlacementEnforced only enables strict placement for an explicit manifest.
// Tenant/principal checks alone work across the full provider.
func (c *Client) PlacementEnforced() bool { return c.placementPolicy != nil }

type expectedPlacementKey struct{}

// WithPlacement binds an operation to the resolved or previously observed
// tuple. Membership in a different approved project is insufficient. Keep
// this per operation so concurrent resources cannot affect each other.
func (c *Client) WithPlacement(ctx context.Context, group, cloud int64, project any) context.Context {
	if !c.PlacementEnforced() {
		return ctx
	}
	pl, _ := c.placementPolicy.scope(group, cloud, projectNumber(project))
	return context.WithValue(ctx, expectedPlacementKey{}, pl)
}

// WithStorageOrigin binds a registration to the project that owns the
// endpoint. The API exposes no independent project ID for these objects.
func (c *Client) WithStorageOrigin(ctx context.Context, endpoint string) context.Context {
	if !c.PlacementEnforced() {
		return ctx
	}
	pl, _ := c.placementPolicy.storage(endpoint)
	return context.WithValue(ctx, expectedPlacementKey{}, pl)
}

// Keep dependency failures distinct from an authoritative 404 on the managed
// resource. For example, a missing group must never erase a VM from state.
func (c *Client) verifyProject(ctx context.Context, pl *Placement) error {
	if expected, pinned := ctx.Value(expectedPlacementKey{}).(*Placement); pinned && expected != pl {
		return fmt.Errorf("observed placement differs from the requested or previously recorded project, group or cloud")
	}
	group, err := c.GetGroup(ctx, pl.GroupID)
	if err != nil {
		return fmt.Errorf("cannot verify placement group %d (%s)", pl.GroupID, optionalReadIssue(err))
	}
	if group.ID != pl.GroupID || !slices.Contains(group.CloudIDs, pl.CloudID) ||
		len(group.Zones) != 0 && !slices.ContainsFunc(group.Zones, func(z ZoneRef) bool { return z.ID == pl.CloudID }) {
		return fmt.Errorf("cannot confirm cloud %d in placement group %d", pl.CloudID, pl.GroupID)
	}
	pools, err := c.ListResourcePools(ctx, pl.CloudID, pl.GroupID)
	if err != nil {
		return fmt.Errorf("cannot verify placement project %d (%s)", pl.ProjectID, optionalReadIssue(err))
	}
	matches := 0
	for _, pool := range pools {
		if pool.ID == pl.ProjectID || projectNumber(pool.Code) == pl.ProjectID {
			if pool.ID != pl.ProjectID || pool.Code != "" && projectNumber(pool.Code) != pool.ID {
				return fmt.Errorf("conflicting codes for placement project %d", pl.ProjectID)
			}
			matches++
		}
	}
	if matches != 1 {
		return fmt.Errorf("cannot confirm unique placement project %d in cloud %d", pl.ProjectID, pl.CloudID)
	}
	return nil
}

func (c *Client) verifyNetworks(ctx context.Context, pl *Placement, primary int64, secondary []int64) error {
	if err := c.verifyProject(ctx, pl); err != nil {
		return err
	}
	for _, id := range append([]int64{primary}, secondary...) {
		if id <= 0 {
			return fmt.Errorf("placement requires a positive network ID")
		}
		network, err := c.getNetwork(ctx, id)
		if err != nil {
			return fmt.Errorf("cannot verify placement of network %d (%s)", id, optionalReadIssue(err))
		}
		actual, err := c.placementPolicy.network(network)
		if err != nil {
			return err
		}
		if actual != pl {
			return fmt.Errorf("network %d is outside placement project %d", id, pl.ProjectID)
		}
	}
	return nil
}

// Explicit CIDR approval is needed to allocate a new network whose ID is
// not known yet. An approved network ID never authorizes a different subnet.
func (c *Client) CheckNetworkPlacement(ctx context.Context, in NetworkInput) error {
	if !c.PlacementEnforced() {
		return nil
	}
	if in.ResourcePoolID == nil {
		return fmt.Errorf("placement requires a project for new networks")
	}
	pl, err := c.placementPolicy.scope(in.GroupID, in.CloudID, *in.ResourcePoolID)
	if err != nil {
		return err
	}
	if !slices.Contains(pl.NetworkCIDRs, in.CIDR) {
		return fmt.Errorf("creating a network requires an exact approved network_cidrs entry for project %d", pl.ProjectID)
	}
	return c.verifyProject(ctx, pl)
}

func (c *Client) CheckStoragePlacement(ctx context.Context, endpoint string, server *int64) error {
	if !c.PlacementEnforced() {
		return nil
	}
	if server != nil {
		return fmt.Errorf("placement cannot verify a storage_server override")
	}
	pl, err := c.placementPolicy.storage(endpoint)
	if err != nil {
		return err
	}
	return c.verifyProject(ctx, pl)
}

func (c *Client) GetInstance(ctx context.Context, id int64) (*Instance, error) {
	vm, err := c.getInstance(ctx, id)
	if err != nil || !c.PlacementEnforced() {
		return vm, err
	}
	return c.confirmInstance(ctx, vm)
}

func (c *Client) confirmInstance(ctx context.Context, vm *Instance) (*Instance, error) {
	pl, err := c.placementPolicy.instance(vm)
	if err != nil {
		return nil, err
	}
	if err := c.verifyNetworks(ctx, pl, vm.NetworkID, vm.AdditionalNetworkIDs); err != nil {
		return nil, err
	}
	return vm, nil
}

func (c *Client) GetNetwork(ctx context.Context, id int64) (*Network, error) {
	network, err := c.getNetwork(ctx, id)
	if err != nil || !c.PlacementEnforced() {
		return network, err
	}
	return c.confirmNetwork(ctx, network)
}

func (c *Client) confirmNetwork(ctx context.Context, network *Network) (*Network, error) {
	pl, err := c.placementPolicy.network(network)
	if err != nil {
		return nil, err
	}
	if err := c.verifyProject(ctx, pl); err != nil {
		return nil, err
	}
	return network, nil
}

func (c *Client) GetStorageBucket(ctx context.Context, id int64) (*StorageBucket, error) {
	bucket, err := c.getStorageBucket(ctx, id)
	if err != nil || !c.PlacementEnforced() {
		return bucket, err
	}
	if id <= 0 || bucket.ID != id {
		return nil, fmt.Errorf("cannot verify storage registration %d", id)
	}
	if bucket.StorageServer != nil {
		return nil, fmt.Errorf("placement cannot verify a storage_server override on registration %d", id)
	}
	endpoint, _ := bucket.Config["endpoint"].(string)
	if err := c.CheckStoragePlacement(ctx, endpoint, nil); err != nil {
		return nil, err
	}
	return bucket, nil
}

// Typed methods validate prospective destinations. This additional boundary
// re-reads existing targets and blocks indirect writes (catalog, workflows,
// routers, etc.) whose eventual placement cannot be established here.
func (c *Client) checkPlacementWrite(ctx context.Context, method, path string, check func() error) error {
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	if method == http.MethodPost {
		switch path {
		case "/instances", "/networks", "/storage-buckets":
			if check == nil {
				return fmt.Errorf("missing destination placement check")
			}
			return nil
		case "/credentials":
			return nil
		}
	}
	if key, ok := strings.CutPrefix(path, "/cypher/secret/"); ok && (method == http.MethodPost || method == http.MethodDelete) {
		return ValidateSecretKey(key)
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) == 2 || len(parts) == 3 {
		id, err := strconv.ParseInt(parts[1], 10, 64)
		if err == nil && id > 0 {
			modify := len(parts) == 2 && (method == http.MethodPut || method == http.MethodDelete)
			switch parts[0] {
			case "instances":
				if modify || len(parts) == 3 && (method == http.MethodPut && slices.Contains([]string{"resize", "start", "stop", "suspend", "restart"}, parts[2]) ||
					method == http.MethodPost && parts[2] == "security-groups") {
					_, err := c.GetInstance(ctx, id)
					return err
				}
			case "networks":
				if modify && (method == http.MethodDelete || check != nil) {
					_, err := c.GetNetwork(ctx, id)
					return err
				}
			case "storage-buckets":
				if modify && (method == http.MethodDelete || check != nil) {
					_, err := c.GetStorageBucket(ctx, id)
					return err
				}
			case "credentials":
				if modify {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("placement policy blocks this operation because the destination cannot be verified")
}
