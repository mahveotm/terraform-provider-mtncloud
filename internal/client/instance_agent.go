package client

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"time"
)

// Decode optional evidence separately so a malformed flag cannot prevent
// refresh or cleanup of the owning instance.
type agentServer struct {
	Interfaces             []instanceInterface
	ID                     int64
	InternalIP, ExternalIP string
	AgentInstalled         json.RawMessage
	AgentVersion           json.RawMessage
	LastAgentUpdate        json.RawMessage
}

type AgentObservation struct {
	Status, Source, Version, LastUpdate string
}

var versionPattern = regexp.MustCompile(`^[vV]?[0-9][0-9A-Za-z.+_-]{0,63}$`)

func (s agentServer) observation(source string) AgentObservation {
	result := AgentObservation{Status: "unverified"}
	var version string
	if json.Unmarshal(s.AgentVersion, &version) == nil && versionPattern.MatchString(version) {
		result.Version = version
	}
	var stamp time.Time
	if json.Unmarshal(s.LastAgentUpdate, &stamp) == nil && !stamp.IsZero() {
		result.LastUpdate = stamp.UTC().Format(time.RFC3339Nano)
	}
	var installed Flag
	if json.Unmarshal(s.AgentInstalled, &installed) == nil {
		result.Status = "not_installed"
		if installed {
			result.Status = "installed"
		}
	}
	if result.Status != "unverified" || result.Version != "" || result.LastUpdate != "" {
		result.Source = source
	}
	return result
}

// ObserveAgent reads evidence once per refresh, never inside the readiness
// polling loop. A running VM and a requested agent are not installation proof.
func (c *Client) ObserveAgent(ctx context.Context, vm *Instance, requested bool) (AgentObservation, error) {
	result := AgentObservation{Status: "unverified"}
	if len(vm.Containers) > 1 || vm.multipleServers {
		return result, nil
	}
	server := vm.server
	result = server.observation("instance")
	if result.Status != "unverified" {
		return result, nil
	}
	if !requested {
		if result.Source == "" {
			result.Status = "not_requested"
		}
		return result, nil
	}
	if vm.Status != "running" && vm.Status != "stopped" && vm.Status != "suspended" && vm.Status != "warning" {
		return result, nil
	}
	ctx, cancel := context.WithTimeout(ctx, optionalReadTimeout)
	defer cancel()
	// A customer may see the container but not the server endpoint. Prefer
	// that record even when the instance already provided a server ID.
	if len(vm.Containers) == 1 && vm.Containers[0] > 0 {
		nested, err := c.containerServer(ctx, vm.Containers[0], vm.ID)
		if err != nil {
			if server.ID <= 0 || !optionalReadUnavailable(err) {
				return agentLookupFailure(result, err)
			}
		} else {
			if nested.ID > 0 && server.ID > 0 && server.ID != nested.ID {
				return result, fmt.Errorf("server identity mismatch")
			}
			if nested.ID > 0 {
				server.ID = nested.ID
			}
			if obs := nested.observation("container"); obs.Source != "" {
				if obs.Status != "unverified" {
					return obs, nil
				}
				result = obs
			}
		}
	}
	if server.ID <= 0 {
		return result, nil
	}
	var data struct{ Server agentServer }
	if err := c.get(ctx, fmt.Sprintf("/servers/%d", server.ID), nil, &data); err != nil {
		return agentLookupFailure(result, err)
	}
	if data.Server.ID != server.ID {
		return result, fmt.Errorf("server identity mismatch")
	}
	if obs := data.Server.observation("server"); obs.Source != "" {
		result = obs
	}
	return result, nil
}

func agentLookupFailure(obs AgentObservation, err error) (AgentObservation, error) {
	if optionalReadUnavailable(err) {
		if !IsNotFound(err) {
			obs.Status = "restricted"
		}
		return obs, nil
	}
	return obs, fmt.Errorf("agent verification failed (%s)", optionalReadIssue(err))
}

func (c *Client) containerServer(ctx context.Context, id, instanceID int64) (agentServer, error) {
	var data struct {
		Container struct {
			ID       int64
			Instance idRef
			Server   agentServer
		}
	}
	if err := c.get(ctx, fmt.Sprintf("/containers/%d", id), nil, &data); err != nil {
		return agentServer{}, err
	}
	if data.Container.ID != id || (data.Container.Instance.ID != 0 && data.Container.Instance.ID != instanceID) {
		return agentServer{}, fmt.Errorf("container identity mismatch")
	}
	return data.Container.Server, nil
}
