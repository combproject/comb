package runtime

import (
	"context"
	"fmt"

	"github.com/combproject/comb/internal/network"
)

// CreateNetwork provisions a user-defined bridge network (feature 008).
func (r *ContainerdRuntime) CreateNetwork(ctx context.Context, req CreateNetworkRequest) (string, error) {
	if r.net == nil || !r.net.Ready() {
		return "", fmt.Errorf("container networking is not available")
	}
	return r.net.CreateNetwork(network.CreateNetworkOptions{
		Name:       req.Name,
		Driver:     req.Driver,
		Subnet:     req.Subnet,
		Gateway:    req.Gateway,
		Internal:   req.Internal,
		Attachable: req.Attachable,
		Options:    req.Options,
		Labels:     req.Labels,
	})
}

func (r *ContainerdRuntime) ListNetworks(ctx context.Context) ([]NetworkSummary, error) {
	if r.net == nil {
		return []NetworkSummary{}, nil
	}
	infos := r.net.ListNetworks()
	out := make([]NetworkSummary, 0, len(infos))
	for i := range infos {
		out = append(out, networkSummary(infos[i]))
	}
	return out, nil
}

func (r *ContainerdRuntime) InspectNetwork(ctx context.Context, key string) (*NetworkSummary, error) {
	if r.net == nil {
		return nil, fmt.Errorf("network %s not found", key)
	}
	info, err := r.net.InspectNetwork(key)
	if err != nil {
		return nil, err
	}
	s := networkSummary(*info)
	return &s, nil
}

func (r *ContainerdRuntime) RemoveNetwork(ctx context.Context, key string) error {
	if r.net == nil {
		return fmt.Errorf("network %s not found", key)
	}
	return r.net.RemoveNetwork(key)
}

// ConnectNetwork attaches a running container to an additional network.
func (r *ContainerdRuntime) ConnectNetwork(ctx context.Context, netKey, containerID, ipv4 string) error {
	if r.net == nil || !r.net.Ready() {
		return fmt.Errorf("container networking is not available")
	}
	rctx := r.ctx(ctx)
	ctr, err := r.client.LoadContainer(rctx, containerID)
	if err != nil {
		return fmt.Errorf("container %s not found: %w", containerID, err)
	}
	task, err := ctr.Task(rctx, nil)
	if err != nil {
		return fmt.Errorf("container %s is not running (connect requires a running container): %w", containerID, err)
	}
	name := containerID
	if cfg := r.loadConfig(rctx, ctr); cfg != nil && cfg.Name != "" {
		name = cfg.Name
	}
	_, err = r.net.Attach(containerID, netKey, int(task.Pid()), ipv4, dnsNames(name, containerID))
	return err
}

func (r *ContainerdRuntime) DisconnectNetwork(ctx context.Context, netKey, containerID string, force bool) error {
	if r.net == nil {
		return fmt.Errorf("container networking is not available")
	}
	err := r.net.DetachNetwork(containerID, netKey)
	if err != nil && force {
		return nil
	}
	return err
}

func networkSummary(in network.NetworkInfo) NetworkSummary {
	containers := make(map[string]NetworkEndpoint, len(in.Containers))
	for cid, c := range in.Containers {
		containers[cid] = NetworkEndpoint{
			Name:        c.Name,
			EndpointID:  c.EndpointID,
			IPv4Address: c.IPv4Address,
			MacAddress:  c.MacAddress,
		}
	}
	return NetworkSummary{
		ID:         in.ID,
		Name:       in.Name,
		Driver:     in.Driver,
		Scope:      in.Scope,
		Subnet:     in.Subnet,
		Gateway:    in.Gateway,
		Internal:   in.Internal,
		Attachable: in.Attachable,
		Options:    in.Options,
		Labels:     in.Labels,
		Created:    in.Created,
		Containers: containers,
	}
}
