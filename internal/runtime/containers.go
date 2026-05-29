package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/combproject/comb/internal/events"
	"github.com/combproject/comb/internal/network"
	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/distribution/reference"
	"github.com/opencontainers/runtime-spec/specs-go"
	"go.uber.org/zap"
)

func (r *ContainerdRuntime) CreateContainer(ctx context.Context, cfg *ContainerConfig) (*ContainerInfo, error) {
	ctx = namespaces.WithNamespace(ctx, combNamespace)

	img, err := r.resolveImage(ctx, cfg.Image)
	if err != nil {
		return nil, fmt.Errorf("image %s not found (pull it first): %w", cfg.Image, err)
	}

	specOpts := []oci.SpecOpts{
		oci.WithImageConfig(img),
		oci.WithHostname(cfg.Hostname),
	}
	if len(cfg.Cmd) > 0 {
		specOpts = append(specOpts, oci.WithProcessArgs(cfg.Cmd...))
	}
	if len(cfg.Entrypoint) > 0 {
		specOpts = append(specOpts, oci.WithProcessArgs(append(cfg.Entrypoint, cfg.Cmd...)...))
	}
	if cfg.WorkingDir != "" {
		specOpts = append(specOpts, oci.WithProcessCwd(cfg.WorkingDir))
	}
	if len(cfg.Env) > 0 {
		specOpts = append(specOpts, oci.WithEnv(cfg.Env))
	}
	if cfg.User != "" {
		specOpts = append(specOpts, oci.WithUser(cfg.User))
	}
	if cfg.Tty {
		specOpts = append(specOpts, oci.WithTTY)
	}
	if cfg.Privileged {
		specOpts = append(specOpts, oci.WithPrivileged)
	}
	if cfg.ReadonlyRootfs {
		specOpts = append(specOpts, oci.WithRootFSReadonly())
	}
	if len(cfg.CapAdd) > 0 {
		specOpts = append(specOpts, oci.WithAddedCapabilities(cfg.CapAdd))
	}
	if len(cfg.CapDrop) > 0 {
		specOpts = append(specOpts, oci.WithDroppedCapabilities(cfg.CapDrop))
	}

	// Network namespace: "host" shares the host netns; default/bridge/none keep
	// the runc-default isolated netns (bridge attach happens at start).
	if strings.EqualFold(cfg.NetworkMode, "host") {
		specOpts = append(specOpts, oci.WithHostNamespace(specs.NetworkNamespace))
	}

	// Mounts
	var mounts []specs.Mount
	for _, b := range cfg.Binds {
		parts := strings.SplitN(b, ":", 3)
		if len(parts) < 2 {
			continue
		}
		m := specs.Mount{
			Source:      parts[0],
			Destination: parts[1],
			Type:        "bind",
			Options:     []string{"rbind"},
		}
		if len(parts) == 3 && strings.Contains(parts[2], "ro") {
			m.Options = append(m.Options, "ro")
		} else {
			m.Options = append(m.Options, "rw")
		}
		mounts = append(mounts, m)
	}
	// Embedded DNS (feature 009): for user-defined networks, point the container
	// at the network gateway's resolver via a generated /etc/resolv.conf.
	if rc := r.resolvConfMount(cfg); rc != nil {
		mounts = append(mounts, *rc)
	}
	if len(mounts) > 0 {
		specOpts = append(specOpts, oci.WithMounts(mounts))
	}

	// Resource limits
	if cfg.Resources.Memory > 0 || cfg.Resources.NanoCPUs > 0 {
		specOpts = append(specOpts, withResources(cfg.Resources))
	}

	labelData, _ := json.Marshal(cfg)

	ctr, err := r.client.NewContainer(ctx, cfg.ID,
		client.WithImage(img),
		client.WithNewSnapshot(cfg.ID+"-snapshot", img),
		client.WithNewSpec(specOpts...),
		client.WithContainerLabels(map[string]string{
			"comb.name":   cfg.Name,
			"comb.config": string(labelData),
		}),
		withContainerLabels(cfg.Labels),
	)
	if err != nil {
		return nil, fmt.Errorf("create container: %w", err)
	}
	_ = ctr

	return r.InspectContainer(ctx, cfg.ID)
}

// resolveImage looks up an image by the exact ref first (handles full refs,
// stored names and IDs), then falls back to the normalized Docker ref so short
// names like "busybox" or "busybox:1.36" resolve to docker.io/library/...:tag.
func (r *ContainerdRuntime) resolveImage(ctx context.Context, ref string) (client.Image, error) {
	if img, err := r.client.GetImage(ctx, ref); err == nil {
		return img, nil
	}
	named, perr := reference.ParseDockerRef(ref)
	if perr != nil {
		return nil, perr
	}
	return r.client.GetImage(ctx, named.String())
}

func withContainerLabels(labels map[string]string) client.NewContainerOpts {
	return func(ctx context.Context, _ *client.Client, c *containers.Container) error {
		if c.Labels == nil {
			c.Labels = make(map[string]string)
		}
		for k, v := range labels {
			c.Labels[k] = v
		}
		return nil
	}
}

func withResources(r Resources) oci.SpecOpts {
	return func(ctx context.Context, _ oci.Client, _ *containers.Container, s *specs.Spec) error {
		if s.Linux == nil {
			s.Linux = &specs.Linux{}
		}
		if s.Linux.Resources == nil {
			s.Linux.Resources = &specs.LinuxResources{}
		}
		if r.Memory > 0 {
			s.Linux.Resources.Memory = &specs.LinuxMemory{
				Limit: &r.Memory,
			}
		}
		if r.NanoCPUs > 0 {
			period := uint64(100000)
			quota := r.NanoCPUs * int64(period) / 1e9
			s.Linux.Resources.CPU = &specs.LinuxCPU{
				Period: &period,
				Quota:  &quota,
			}
		}
		if r.CPUShares > 0 {
			shares := uint64(r.CPUShares)
			if s.Linux.Resources.CPU == nil {
				s.Linux.Resources.CPU = &specs.LinuxCPU{}
			}
			s.Linux.Resources.CPU.Shares = &shares
		}
		if r.PidsLimit != nil {
			pidsLimit := *r.PidsLimit
			s.Linux.Resources.Pids = &specs.LinuxPids{Limit: &pidsLimit}
		}
		return nil
	}
}

func (r *ContainerdRuntime) StartContainer(ctx context.Context, id string) error {
	ctx = r.ctx(ctx)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return fmt.Errorf("container %s not found: %w", id, err)
	}
	// An explicit start re-enables the restart policy and resets retry state.
	r.supMu.Lock()
	delete(r.manualStop, id)
	r.restartCount[id] = 0
	r.supMu.Unlock()

	return r.startTask(ctx, ctr, id)
}

// startTask creates (or recreates) and starts the container task, wires
// networking, and spawns the exit watcher used by the restart supervisor. It is
// shared by the user-facing StartContainer and the supervisor's restart path.
func (r *ContainerdRuntime) startTask(ctx context.Context, ctr client.Container, id string) error {
	// Reap any prior stopped task.
	if task, err := ctr.Task(ctx, nil); err == nil {
		status, _ := task.Status(ctx)
		if status.Status == client.Running {
			return nil
		}
		if status.Status == client.Stopped {
			task.Delete(ctx)
		}
	}

	// Daemon-owned stdio (feature 012): capture stdout/stderr to a log file and
	// fan out to attach clients via a per-container broker.
	cfg := r.loadConfig(ctx, ctr)
	tty := cfg != nil && cfg.Tty
	broker, err := newIOBroker(r.bgCtx(), r.ioRoot(id), id, tty)
	if err != nil {
		return fmt.Errorf("create container io: %w", err)
	}

	task, err := ctr.NewTask(ctx, broker.creator())
	if err != nil {
		broker.close()
		return fmt.Errorf("create task: %w", err)
	}
	broker.start()
	r.setBroker(id, broker)

	// Subscribe to exit before Start (avoids missing a fast exit), using a
	// background context so the watcher outlives this request.
	exitCh, werr := task.Wait(r.bgCtx())

	if err := task.Start(ctx); err != nil {
		task.Delete(ctx)
		return fmt.Errorf("start task: %w", err)
	}

	r.setupNetworking(ctx, ctr, id, int(task.Pid()))

	if werr == nil {
		go r.watchExit(id, exitCh)
	}
	return nil
}

// watchExit blocks until the container task exits, publishes a die event, and
// applies the restart policy (feature 007).
func (r *ContainerdRuntime) watchExit(id string, exitCh <-chan client.ExitStatus) {
	st := <-exitCh
	code := int(st.ExitCode())

	if r.bus != nil {
		r.bus.Publish(events.Event{
			Type:   events.TypeContainer,
			Action: events.ActionDie,
			ID:     id,
			Attrs:  map[string]string{"exitCode": strconv.Itoa(code)},
		})
	}

	r.supMu.Lock()
	manual := r.manualStop[id]
	r.supMu.Unlock()
	if manual {
		return
	}

	ctx := r.bgCtx()
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return // container removed
	}
	cfg := r.loadConfig(ctx, ctr)
	if cfg == nil || !shouldRestart(cfg.RestartPolicy, code) {
		return
	}

	r.supMu.Lock()
	if r.manualStop[id] {
		r.supMu.Unlock()
		return
	}
	r.restartCount[id]++
	count := r.restartCount[id]
	r.supMu.Unlock()

	// on-failure honors MaximumRetryCount (0 = unlimited).
	if strings.EqualFold(cfg.RestartPolicy.Name, "on-failure") &&
		cfg.RestartPolicy.MaximumRetryCount > 0 && count > cfg.RestartPolicy.MaximumRetryCount {
		r.log.Info("restart policy exhausted", zap.String("id", id), zap.Int("retries", count-1))
		return
	}

	// Exponential backoff capped at 10s (Docker-like).
	backoff := time.Duration(100*(1<<uint(min(count-1, 6)))) * time.Millisecond
	if backoff > 10*time.Second {
		backoff = 10 * time.Second
	}
	time.Sleep(backoff)

	// Re-check: the container may have been stopped/removed during backoff.
	r.supMu.Lock()
	manual = r.manualStop[id]
	r.supMu.Unlock()
	if manual {
		return
	}
	ctr, err = r.client.LoadContainer(ctx, id)
	if err != nil {
		return
	}

	r.log.Info("restarting container per policy",
		zap.String("id", id), zap.String("policy", cfg.RestartPolicy.Name), zap.Int("attempt", count))
	if err := r.startTask(ctx, ctr, id); err != nil {
		r.log.Warn("supervised restart failed", zap.String("id", id), zap.Error(err))
		return
	}
	if r.bus != nil {
		r.bus.Publish(events.Event{Type: events.TypeContainer, Action: events.ActionStart, ID: id})
	}
}

// shouldRestart decides whether a container should be restarted given its
// policy and last exit code (caller still enforces MaximumRetryCount).
func shouldRestart(p RestartPolicy, exitCode int) bool {
	switch strings.ToLower(p.Name) {
	case "always", "unless-stopped":
		return true
	case "on-failure":
		return exitCode != 0
	default: // "", "no"
		return false
	}
}

// setupNetworking attaches a started container to the default bridge and
// applies its published ports. It is best-effort: failures are logged but do
// not fail the start (host/none modes and missing network manager are no-ops).
func (r *ContainerdRuntime) setupNetworking(ctx context.Context, ctr client.Container, id string, pid int) {
	if r.net == nil || !r.net.Ready() {
		return
	}
	cfg := r.loadConfig(ctx, ctr)
	if cfg == nil {
		return
	}
	netKey := strings.ToLower(cfg.NetworkMode)
	switch netKey {
	case "host", "none":
		return
	case "", "default", "bridge":
		netKey = "bridge"
	}

	requested := ""
	if cfg.Networks != nil {
		for _, na := range cfg.Networks {
			if na.IPAddress != "" {
				requested = na.IPAddress
				break
			}
		}
	}

	ep, err := r.net.Attach(id, netKey, pid, requested, dnsNames(cfg.Name, id))
	if err != nil {
		r.log.Warn("network attach failed", zap.String("id", id), zap.Error(err))
		return
	}
	if len(cfg.PortBindings) > 0 {
		binds := make(map[string][]network.PortBinding, len(cfg.PortBindings))
		for portProto, pbs := range cfg.PortBindings {
			for _, pb := range pbs {
				binds[portProto] = append(binds[portProto], network.PortBinding{HostIP: pb.HostIP, HostPort: pb.HostPort})
			}
		}
		if err := r.net.PublishPorts(id, binds); err != nil {
			r.log.Warn("port publishing failed", zap.String("id", id), zap.Error(err))
		}
	}
	r.log.Info("container networked", zap.String("id", id), zap.String("ip", ep.IP.String()))
}

// resolvConfDir is where per-container generated resolv.conf files live.
const resolvConfDir = "/run/comb/dns"

// resolvConfMount generates an /etc/resolv.conf pointing at the embedded
// resolver when the container joins a user-defined network, returning the OCI
// bind mount (or nil when not applicable, e.g. default bridge / host / none).
func (r *ContainerdRuntime) resolvConfMount(cfg *ContainerConfig) *specs.Mount {
	if r.net == nil || !r.net.Ready() {
		return nil
	}
	netKey := strings.ToLower(cfg.NetworkMode)
	if !r.net.IsUserDefined(netKey) {
		return nil
	}
	gw, ok := r.net.Gateway(netKey)
	if !ok {
		return nil
	}
	dir := filepath.Join(resolvConfDir, cfg.ID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		r.log.Warn("resolv.conf dir", zap.String("id", cfg.ID), zap.Error(err))
		return nil
	}
	path := filepath.Join(dir, "resolv.conf")
	content := fmt.Sprintf("nameserver %s\noptions ndots:0\n", gw)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		r.log.Warn("write resolv.conf", zap.String("id", cfg.ID), zap.Error(err))
		return nil
	}
	return &specs.Mount{
		Source:      path,
		Destination: "/etc/resolv.conf",
		Type:        "bind",
		Options:     []string{"rbind", "ro"},
	}
}

// dnsNames builds the DNS names a container answers to on a network: its
// canonical name (without the leading slash) plus its 12-char short id.
func dnsNames(name, id string) []string {
	names := []string{}
	if name != "" {
		names = append(names, strings.TrimPrefix(name, "/"))
	}
	if len(id) >= 12 {
		names = append(names, id[:12])
	}
	return names
}

// loadConfig reads the stored creation config from the comb.config label.
func (r *ContainerdRuntime) loadConfig(ctx context.Context, ctr client.Container) *ContainerConfig {
	meta, err := ctr.Info(ctx)
	if err != nil {
		return nil
	}
	cfgJSON, ok := meta.Labels["comb.config"]
	if !ok {
		return nil
	}
	var cc ContainerConfig
	if json.Unmarshal([]byte(cfgJSON), &cc) != nil {
		return nil
	}
	return &cc
}

func (r *ContainerdRuntime) StopContainer(ctx context.Context, id, stopSignal string, timeout *int) error {
	ctx = r.ctx(ctx)
	// User-initiated stop: suppress the restart policy until an explicit start.
	r.supMu.Lock()
	r.manualStop[id] = true
	r.supMu.Unlock()

	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return fmt.Errorf("container %s not found: %w", id, err)
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return nil // already stopped
	}

	sig := syscall.SIGTERM
	if stopSignal != "" {
		if s, err := signalFromString(stopSignal); err == nil {
			sig = s
		}
	}

	if err := task.Kill(ctx, sig); err != nil {
		return err
	}

	waitTimeout := 10 * time.Second
	if timeout != nil {
		waitTimeout = time.Duration(*timeout) * time.Second
	}

	waitCh, err := task.Wait(ctx)
	if err != nil {
		return err
	}

	select {
	case <-waitCh:
	case <-time.After(waitTimeout):
		task.Kill(ctx, syscall.SIGKILL)
		<-waitCh
	}
	if r.net != nil {
		r.net.Detach(id)
	}
	_, err = task.Delete(ctx)
	return err
}

func (r *ContainerdRuntime) KillContainer(ctx context.Context, id, signal string) error {
	ctx = r.ctx(ctx)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return fmt.Errorf("container %s not found: %w", id, err)
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return fmt.Errorf("container %s has no running task: %w", id, err)
	}

	sig := syscall.SIGKILL
	if signal != "" {
		if s, err := signalFromString(signal); err == nil {
			sig = s
		}
	}
	return task.Kill(ctx, sig)
}

func (r *ContainerdRuntime) RestartContainer(ctx context.Context, id string, timeout *int) error {
	if err := r.StopContainer(ctx, id, "", timeout); err != nil {
		return err
	}
	return r.StartContainer(ctx, id)
}

func (r *ContainerdRuntime) RemoveContainer(ctx context.Context, id string, force, removeVolumes bool) error {
	ctx = r.ctx(ctx)
	// Suppress the restart policy and drop supervisor state for this container.
	r.supMu.Lock()
	r.manualStop[id] = true
	r.supMu.Unlock()
	defer func() {
		r.supMu.Lock()
		delete(r.manualStop, id)
		delete(r.restartCount, id)
		r.supMu.Unlock()
	}()

	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return fmt.Errorf("container %s not found: %w", id, err)
	}

	task, err := ctr.Task(ctx, nil)
	if err == nil {
		if force {
			task.Kill(ctx, syscall.SIGKILL)
			waitCh, _ := task.Wait(ctx)
			if waitCh != nil {
				select {
				case <-waitCh:
				case <-time.After(5 * time.Second):
				}
			}
		}
		task.Delete(ctx)
	}

	if r.net != nil {
		r.net.Detach(id)
	}
	r.closeBroker(id)
	_ = os.RemoveAll(r.ioRoot(id))
	_ = os.RemoveAll(filepath.Join(resolvConfDir, id))

	return ctr.Delete(ctx, client.WithSnapshotCleanup)
}

func (r *ContainerdRuntime) InspectContainer(ctx context.Context, id string) (*ContainerInfo, error) {
	ctx = r.ctx(ctx)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("container %s not found: %w", id, err)
	}
	return r.containerToInfo(ctx, ctr)
}

func (r *ContainerdRuntime) ListContainers(ctx context.Context, all bool, filters map[string][]string) ([]*ContainerInfo, error) {
	ctx = r.ctx(ctx)
	ctrs, err := r.client.Containers(ctx)
	if err != nil {
		return nil, err
	}

	var result []*ContainerInfo
	for _, ctr := range ctrs {
		info, err := r.containerToInfo(ctx, ctr)
		if err != nil {
			r.log.Warn("failed to inspect container", zap.String("id", ctr.ID()), zap.Error(err))
			continue
		}
		if !all && info.State != StateRunning {
			continue
		}
		result = append(result, info)
	}
	return result, nil
}

func (r *ContainerdRuntime) containerToInfo(ctx context.Context, ctr client.Container) (*ContainerInfo, error) {
	meta, err := ctr.Info(ctx)
	if err != nil {
		return nil, err
	}

	info := &ContainerInfo{
		ID:        ctr.ID(),
		Name:      "/" + meta.Labels["comb.name"],
		Image:     meta.Image,
		CreatedAt: meta.CreatedAt,
		Labels:    meta.Labels,
	}

	r.supMu.Lock()
	info.RestartCount = r.restartCount[ctr.ID()]
	r.supMu.Unlock()

	// Determine state from task
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		info.State = StateCreated
		info.Status = "Created"
	} else {
		status, err := task.Status(ctx)
		if err != nil {
			info.State = StateCreated
		} else {
			switch status.Status {
			case client.Running:
				info.State = StateRunning
				info.Status = "Up"
				info.Pid = int(task.Pid())
			case client.Stopped:
				info.State = StateExited
				info.ExitCode = int32(status.ExitStatus)
				info.Status = fmt.Sprintf("Exited (%d)", status.ExitStatus)
				info.FinishedAt = status.ExitTime
			case client.Paused:
				info.State = StatePaused
				info.Status = "Paused"
			default:
				info.State = StateCreated
				info.Status = "Created"
			}
		}
	}

	// Surface applied mounts (and config) from the stored creation config so
	// inspect reflects named volumes / binds (feature 002).
	if cfgJSON, ok := meta.Labels["comb.config"]; ok {
		var cc ContainerConfig
		if json.Unmarshal([]byte(cfgJSON), &cc) == nil {
			info.Config = &cc
			for _, b := range cc.Binds {
				parts := strings.SplitN(b, ":", 3)
				if len(parts) < 2 {
					continue
				}
				mi := MountInfo{Source: parts[0], Destination: parts[1], RW: true, Mode: "rw", Type: "bind"}
				if len(parts) == 3 && strings.Contains(parts[2], "ro") {
					mi.RW = false
					mi.Mode = "ro"
				}
				if name, isVol := volumeNameFromPath(parts[0]); isVol {
					mi.Type = "volume"
					mi.Name = name
				}
				info.Mounts = append(info.Mounts, mi)
			}
		}
	}

	// Real network settings from active bridge endpoints (features 006/008).
	if r.net != nil && info.State == StateRunning {
		if eps := r.net.Endpoints(ctr.ID()); len(eps) > 0 {
			primary := eps[0]
			ns := &NetworkSettings{
				IPAddress:  primary.IP.String(),
				Gateway:    primary.Gateway.String(),
				MacAddress: primary.MAC,
				Ports:      map[string][]PortBinding{},
				Networks:   map[string]EndpointSettings{},
			}
			for _, ep := range eps {
				ns.Networks[ep.NetworkName] = EndpointSettings{
					NetworkID:  ep.NetworkID,
					EndpointID: ep.HostVeth,
					Gateway:    ep.Gateway.String(),
					IPAddress:  ep.IP.String(),
					MacAddress: ep.MAC,
				}
			}
			for _, pm := range primary.Ports {
				key := fmt.Sprintf("%d/%s", pm.ContainerPort, pm.Proto)
				ns.Ports[key] = append(ns.Ports[key], PortBinding{
					HostIP:   defaultHostIP(pm.HostIP),
					HostPort: strconv.Itoa(pm.HostPort),
				})
			}
			info.NetworkSettings = ns
		}
	}

	return info, nil
}

func defaultHostIP(ip string) string {
	if ip == "" {
		return "0.0.0.0"
	}
	return ip
}

// volumeNameFromPath extracts the volume name from a resolved named-volume host
// path of the form ".../volumes/<name>/_data". Returns ("", false) for binds.
func volumeNameFromPath(p string) (string, bool) {
	const suffix = "/_data"
	if !strings.HasSuffix(p, suffix) {
		return "", false
	}
	trimmed := strings.TrimSuffix(p, suffix)
	idx := strings.LastIndex(trimmed, "/volumes/")
	if idx < 0 {
		return "", false
	}
	name := trimmed[idx+len("/volumes/"):]
	if name == "" || strings.Contains(name, "/") {
		return "", false
	}
	return name, true
}

func (r *ContainerdRuntime) WaitContainer(ctx context.Context, id, condition string) (<-chan WaitResult, error) {
	rCtx := r.ctx(ctx)
	ctr, err := r.client.LoadContainer(rCtx, id)
	if err != nil {
		return nil, fmt.Errorf("container %s not found: %w", id, err)
	}
	task, err := ctr.Task(rCtx, nil)
	if err != nil {
		ch := make(chan WaitResult, 1)
		ch <- WaitResult{ExitCode: 0}
		return ch, nil
	}

	exitCh, err := task.Wait(ctx)
	if err != nil {
		return nil, err
	}

	out := make(chan WaitResult, 1)
	go func() {
		select {
		case e := <-exitCh:
			out <- WaitResult{ExitCode: int64(e.ExitCode())}
		case <-ctx.Done():
			out <- WaitResult{Err: ctx.Err()}
		}
	}()
	return out, nil
}

func (r *ContainerdRuntime) RenameContainer(ctx context.Context, id, name string) error {
	ctx = r.ctx(ctx)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return err
	}
	return ctr.Update(ctx, func(ctx context.Context, client *client.Client, c *containers.Container) error {
		if c.Labels == nil {
			c.Labels = make(map[string]string)
		}
		c.Labels["comb.name"] = name
		return nil
	})
}

func (r *ContainerdRuntime) PauseContainer(ctx context.Context, id string) error {
	ctx = r.ctx(ctx)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return err
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return err
	}
	return task.Pause(ctx)
}

func (r *ContainerdRuntime) UnpauseContainer(ctx context.Context, id string) error {
	ctx = r.ctx(ctx)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return err
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return err
	}
	return task.Resume(ctx)
}

func (r *ContainerdRuntime) ResizeContainerTTY(ctx context.Context, id string, height, width uint) error {
	ctx = r.ctx(ctx)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return err
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return err
	}
	return task.Resize(ctx, uint32(width), uint32(height))
}

func (r *ContainerdRuntime) ContainerTop(ctx context.Context, id, psArgs string) ([]string, [][]string, error) {
	// Use /proc to list processes in the container's cgroup.
	// For now return a minimal stub.
	ctx = r.ctx(ctx)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("container is not running")
	}
	pid := task.Pid()
	titles := []string{"UID", "PID", "PPID", "C", "STIME", "TTY", "TIME", "CMD"}
	rows := [][]string{
		{"root", strconv.Itoa(int(pid)), "0", "0", "-", "?", "00:00:00", "init"},
	}
	return titles, rows, nil
}

func signalFromString(s string) (syscall.Signal, error) {
	s = strings.ToUpper(strings.TrimPrefix(strings.TrimPrefix(s, "SIG"), "sig"))
	switch s {
	case "HUP", "1":
		return syscall.SIGHUP, nil
	case "INT", "2":
		return syscall.SIGINT, nil
	case "QUIT", "3":
		return syscall.SIGQUIT, nil
	case "KILL", "9":
		return syscall.SIGKILL, nil
	case "TERM", "15":
		return syscall.SIGTERM, nil
	case "USR1", "10":
		return syscall.SIGUSR1, nil
	case "USR2", "12":
		return syscall.SIGUSR2, nil
	default:
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("unknown signal %s", s)
		}
		return syscall.Signal(n), nil
	}
}

// io.Reader/Writer stubs for interfaces that need them
var _ = io.EOF
