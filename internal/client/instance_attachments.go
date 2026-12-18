package client

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// Resize replaces whole collections. Read the live server's card IDs (the
// top-level interfaces can have null IDs) and retain every existing attachment.
type attachmentDetails struct {
	ID      int64
	Status  string
	Plan    idRef
	Volumes []struct {
		ID          int64
		Name        string
		Size        int64
		RootVolume  Flag
		StorageType int64
		DatastoreID any
	}
	ContainerDetails []struct {
		Server struct {
			Interfaces []struct {
				ID               int64
				Network          idRef
				PrimaryInterface Flag
			}
		}
	}
}

type InstanceAttachments struct {
	allowGrowth bool
	Primary     int64
	Networks    []int64
	Disks       []InstanceVolume
}

func (d attachmentDetails) additions(planID int64, before, after InstanceAttachments) (map[string]any, error) {
	if planID <= 0 || d.Plan.ID != planID || d.Status != "running" || len(d.ContainerDetails) != 1 || before.Primary <= 0 || before.Primary != after.Primary {
		return nil, fmt.Errorf("refresh first: additions require one running server with unchanged plan and primary network")
	}
	payload := map[string]any{"instance": map[string]any{"id": d.ID, "plan": idRef{ID: planID}}, "deleteOriginalVolumes": false}
	var volumes, interfaces []map[string]any
	roots, primary := 0, 0
	pending := slices.Clone(after.Disks)
	volumeIDs := make(map[int64]bool)
	for _, v := range d.Volumes {
		if volumeIDs[v.ID] || v.ID <= 0 || v.Size <= 0 || v.StorageType != 11 || v.DatastoreID == nil || v.Name == "" {
			return nil, fmt.Errorf("incomplete or unsupported disk details; refusing resize")
		}
		volumeIDs[v.ID] = true
		if v.RootVolume {
			roots++
		} else {
			disk := InstanceVolume{Name: v.Name, SizeGB: v.Size}
			i := slices.Index(pending, disk)
			if i < 0 && after.allowGrowth {
				i = slices.IndexFunc(pending, func(v InstanceVolume) bool { return v.Name == disk.Name && v.SizeGB > disk.SizeGB })
				if i >= 0 {
					v.Size = pending[i].SizeGB
				}
			}
			if i < 0 || !slices.Contains(before.Disks, disk) {
				return nil, fmt.Errorf("disk inventory changed; refresh before adding disks")
			}
			pending = slices.Delete(pending, i, i+1)
		}
		volumes = append(volumes, map[string]any{"id": v.ID, "name": v.Name, "size": v.Size, "rootVolume": bool(v.RootVolume), "storageType": v.StorageType, "datastoreId": v.DatastoreID})
	}
	if roots != 1 || len(volumes) != len(before.Disks)+1 {
		return nil, fmt.Errorf("root or data disk inventory changed; refusing resize")
	}
	for _, disk := range pending {
		volumes = append(volumes, map[string]any{"id": -1, "name": disk.Name, "size": disk.SizeGB, "rootVolume": false, "storageType": 11, "datastoreId": "auto"})
	}
	payload["volumes"] = volumes
	networks := slices.Clone(after.Networks)
	cardIDs := make(map[int64]bool)
	for _, card := range d.ContainerDetails[0].Server.Interfaces {
		id := card.Network.ID
		if cardIDs[card.ID] || id <= 0 || card.ID <= 0 {
			return nil, fmt.Errorf("missing or repeated network interface identity")
		}
		cardIDs[card.ID] = true
		if card.PrimaryInterface && id == before.Primary {
			primary++
		} else {
			i := slices.Index(networks, id)
			if bool(card.PrimaryInterface) || i < 0 || !slices.Contains(before.Networks, id) {
				return nil, fmt.Errorf("network inventory changed; refresh before adding interfaces")
			}
			networks = slices.Delete(networks, i, i+1)
		}
		entry := map[string]any{"id": card.ID, "network": map[string]string{"id": fmt.Sprintf("network-%d", id)}}
		// MTN uses the first card as primary during resize.
		if card.PrimaryInterface {
			interfaces = slices.Insert(interfaces, 0, entry)
		} else {
			interfaces = append(interfaces, entry)
		}
	}
	if primary != 1 || len(interfaces) != len(before.Networks)+1 {
		return nil, fmt.Errorf("primary or secondary interface inventory changed; refusing resize")
	}
	if len(networks) == 0 && len(pending) == 0 {
		return nil, fmt.Errorf("no attachment additions to submit")
	}
	if len(networks) > 0 {
		for _, id := range networks {
			interfaces = append(interfaces, map[string]any{"network": map[string]string{"id": fmt.Sprintf("network-%d", id)}})
		}
		payload["networkInterfaces"] = interfaces
	}
	return payload, nil
}

func (c *Client) AddInstanceAttachments(ctx context.Context, id, planID int64, before, after InstanceAttachments) error {
	check := func() error {
		vm, err := c.getInstance(ctx, id)
		if err != nil {
			return err
		}
		pl, err := c.placementPolicy.instance(vm)
		if err != nil {
			return err
		}
		return c.verifyNetworks(ctx, pl, after.Primary, after.Networks)
	}
	var response struct{ Instance attachmentDetails }
	path := fmt.Sprintf("/instances/%d", id)
	if err := c.get(ctx, path, map[string]string{"details": "true"}, &response); err != nil {
		return err
	}
	if response.Instance.ID != id {
		return fmt.Errorf("incorrect instance ID in resize details")
	}
	payload, err := response.Instance.additions(planID, before, after)
	if err != nil {
		return err
	}
	if err := c.doChecked(ctx, http.MethodPut, path+"/resize", nil, payload, nil, check); err != nil {
		return err
	}
	for {
		vm, err := c.pollInstance(ctx, id)
		if err != nil {
			return err
		}
		if failedStatus(vm.Status) {
			return fmt.Errorf("instance %d failed during attachment update: %s", id, c.InstanceFailure(ctx, vm))
		}
		if vm.Status == "running" && vm.Plan.ID == planID && vm.NetworkID == after.Primary && sameAttachments(vm.DataVolumes, after.Disks) && sameAttachments(vm.AdditionalNetworkIDs, after.Networks) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("attachment update unconfirmed; verify disks and interfaces before retrying: %w", ctx.Err())
		case <-time.After(5 * time.Second):
		}
	}
}

func sameAttachments[T comparable](actual, want []T) bool {
	if len(actual) != len(want) {
		return false
	}
	for _, w := range want {
		if !slices.Contains(actual, w) {
			return false
		}
	}
	return true
}

func (c *Client) GrowInstanceDisks(ctx context.Context, id, plan int64, before, after InstanceAttachments) error {
	after.allowGrowth = true
	return c.AddInstanceAttachments(ctx, id, plan, before, after)
}
