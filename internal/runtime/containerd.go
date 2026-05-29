package runtime

import (
	"context"
	"fmt"
	"time"

	"github.com/combproject/comb/internal/network"
	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"go.uber.org/zap"
)

const combNamespace = "comb"

// ContainerdRuntime implements Runtime using containerd.
type ContainerdRuntime struct {
	client *client.Client
	log    *zap.Logger
	net    *network.Manager
}

// NewContainerdRuntime connects to containerd at socketPath.
func NewContainerdRuntime(ctx context.Context, socketPath string, log *zap.Logger) (*ContainerdRuntime, error) {
	c, err := client.New(socketPath,
		client.WithDefaultNamespace(combNamespace),
		client.WithTimeout(10*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("connect to containerd at %s: %w", socketPath, err)
	}

	// Verify the connection is alive.
	tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := c.Version(tctx); err != nil {
		c.Close()
		return nil, fmt.Errorf("ping containerd: %w", err)
	}

	log.Info("connected to containerd", zap.String("socket", socketPath))

	rt := &ContainerdRuntime{client: c, log: log}

	// Best-effort default bridge setup; networking is disabled (not fatal) if
	// the host environment does not permit it.
	if nm, nerr := network.NewManager(log); nerr != nil {
		log.Warn("network manager init failed; container networking disabled", zap.Error(nerr))
	} else {
		if err := nm.Ensure(); err != nil {
			log.Warn("bridge setup failed; container networking disabled", zap.Error(err))
		} else {
			log.Info("default bridge ready", zap.String("bridge", network.DefaultBridge), zap.String("subnet", network.DefaultSubnet))
		}
		rt.net = nm
	}

	return rt, nil
}

func (r *ContainerdRuntime) ctx(ctx context.Context) context.Context {
	return namespaces.WithNamespace(ctx, combNamespace)
}

func (r *ContainerdRuntime) Close() error {
	return r.client.Close()
}
