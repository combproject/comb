package cluster

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/combproject/comb/internal/runtime"
	"github.com/combproject/comb/internal/store"
)

// StartReconciler starts a goroutine that watches the Raft FSM for task
// assignments targeting this node and starts or stops containers accordingly.
func (c *Cluster) StartReconciler(ctx context.Context, rt runtime.Runtime) {
	go c.reconcileLoop(ctx, rt)
}

func (c *Cluster) reconcileLoop(ctx context.Context, rt runtime.Runtime) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.store.FSM().Watch():
			c.reconcileOnce(ctx, rt)
		}
	}
}

func (c *Cluster) reconcileOnce(ctx context.Context, rt runtime.Runtime) {
	tasks := c.store.TasksForNode(c.nodeID)
	for _, t := range tasks {
		switch t.State {
		case store.TaskStatePending, store.TaskStateAssigned:
			if err := c.startTask(ctx, rt, t); err != nil {
				c.log.Warn("reconciler: failed to start task",
					zap.String("task", t.ID), zap.Error(err))
			}
		}
	}
}

func (c *Cluster) startTask(ctx context.Context, rt runtime.Runtime, t *store.TaskPlacement) error {
	svc, ok := c.store.GetService(t.ServiceID)
	if !ok {
		return fmt.Errorf("service %s not found", t.ServiceID)
	}

	containerName := fmt.Sprintf("%s.%d", svc.Name, t.Slot)

	cfg := runtime.ContainerConfig{
		Name:       containerName,
		Image:      svc.Image,
		Cmd:        svc.Command,
		Env:        svc.Env,
		Labels:     map[string]string{
			"comb.service.id":   svc.ID,
			"comb.service.name": svc.Name,
			"comb.task.id":      t.ID,
			"comb.task.slot":    fmt.Sprintf("%d", t.Slot),
		},
	}

	for _, m := range svc.Mounts {
		cfg.Mounts = append(cfg.Mounts, runtime.Mount{
			Type:     m.Type,
			Source:   m.Source,
			Target:   m.Target,
			ReadOnly: m.ReadOnly,
		})
	}

	info, err := rt.CreateContainer(ctx, &cfg)
	if err != nil {
		return fmt.Errorf("create container: %w", err)
	}

	if err := rt.StartContainer(ctx, info.ID); err != nil {
		return fmt.Errorf("start container: %w", err)
	}

	// Update task state in Raft.
	t.ContainerID = info.ID
	t.State = store.TaskStateRunning
	if err := c.store.UpsertTask(t); err != nil {
		c.log.Warn("reconciler: failed to update task state",
			zap.String("task", t.ID), zap.Error(err))
	}

	c.log.Info("reconciler: started container",
		zap.String("service", svc.Name), zap.Uint64("slot", t.Slot),
		zap.String("container", info.ID))
	return nil
}
