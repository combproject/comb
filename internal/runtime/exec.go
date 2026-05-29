package runtime

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/opencontainers/runtime-spec/specs-go"
	"go.uber.org/zap"
)

// execStore tracks exec instances in memory.
type execStore struct {
	mu    sync.RWMutex
	execs map[string]*execEntry
}

type execEntry struct {
	id          string
	containerID string
	cfg         *ExecConfig
	running     bool
	exitCode    int32
	pid         uint32
	createdAt   time.Time
}

var globalExecStore = &execStore{execs: make(map[string]*execEntry)}

func (r *ContainerdRuntime) CreateExec(ctx context.Context, cfg *ExecConfig) (*ExecInfo, error) {
	ctx = namespaces.WithNamespace(ctx, combNamespace)

	ctr, err := r.client.LoadContainer(ctx, cfg.ContainerID)
	if err != nil {
		return nil, fmt.Errorf("container %s not found: %w", cfg.ContainerID, err)
	}
	_, err = ctr.Task(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("container %s is not running: %w", cfg.ContainerID, err)
	}

	execID := fmt.Sprintf("exec-%d", time.Now().UnixNano())
	entry := &execEntry{
		id:          execID,
		containerID: cfg.ContainerID,
		cfg:         cfg,
		createdAt:   time.Now(),
	}

	globalExecStore.mu.Lock()
	globalExecStore.execs[execID] = entry
	globalExecStore.mu.Unlock()

	return &ExecInfo{
		ID:          execID,
		ContainerID: cfg.ContainerID,
	}, nil
}

func (r *ContainerdRuntime) StartExec(ctx context.Context, execID string, stdin io.Reader, stdout, stderr io.Writer) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)

	globalExecStore.mu.RLock()
	entry, ok := globalExecStore.execs[execID]
	globalExecStore.mu.RUnlock()
	if !ok {
		return fmt.Errorf("exec %s not found", execID)
	}

	ctr, err := r.client.LoadContainer(ctx, entry.containerID)
	if err != nil {
		return err
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return fmt.Errorf("container %s is not running", entry.containerID)
	}

	cfg := entry.cfg
	spec := &specs.Process{
		Terminal: cfg.Tty,
		Args:     cfg.Cmd,
		Env:      cfg.Env,
	}
	if cfg.WorkingDir != "" {
		spec.Cwd = cfg.WorkingDir
	}

	var ioCreator cio.Creator
	if cfg.Tty {
		ioCreator = cio.NewCreator(cio.WithStreams(stdin, stdout, stdout))
	} else {
		ioCreator = cio.NewCreator(cio.WithStreams(stdin, stdout, stderr))
	}

	process, err := task.Exec(ctx, execID, spec, ioCreator)
	if err != nil {
		return fmt.Errorf("exec create: %w", err)
	}

	globalExecStore.mu.Lock()
	entry.pid = process.Pid()
	entry.running = true
	globalExecStore.mu.Unlock()

	if err := process.Start(ctx); err != nil {
		return fmt.Errorf("exec start: %w", err)
	}

	if cfg.Detach {
		return nil
	}

	waitCh, err := process.Wait(ctx)
	if err != nil {
		return err
	}

	select {
	case e := <-waitCh:
		globalExecStore.mu.Lock()
		entry.running = false
		entry.exitCode = int32(e.ExitCode())
		globalExecStore.mu.Unlock()
		process.Delete(ctx)
	case <-ctx.Done():
		process.Kill(ctx, 9)
		process.Delete(ctx)
	}
	return nil
}

func (r *ContainerdRuntime) InspectExec(ctx context.Context, execID string) (*ExecInfo, error) {
	globalExecStore.mu.RLock()
	entry, ok := globalExecStore.execs[execID]
	globalExecStore.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("exec %s not found", execID)
	}
	return &ExecInfo{
		ID:          entry.id,
		ContainerID: entry.containerID,
		Running:     entry.running,
		ExitCode:    entry.exitCode,
		Pid:         int(entry.pid),
	}, nil
}

func (r *ContainerdRuntime) ResizeExecTTY(ctx context.Context, execID string, height, width uint) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)

	globalExecStore.mu.RLock()
	entry, ok := globalExecStore.execs[execID]
	globalExecStore.mu.RUnlock()
	if !ok {
		return fmt.Errorf("exec %s not found", execID)
	}

	ctr, err := r.client.LoadContainer(ctx, entry.containerID)
	if err != nil {
		return err
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return err
	}
	process, err := task.LoadProcess(ctx, execID, nil)
	if err != nil {
		return err
	}
	return process.Resize(ctx, uint32(width), uint32(height))
}

var _ = zap.String
