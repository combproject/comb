package runtime

import (
	"context"
	"fmt"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"go.uber.org/zap"
)

const combNamespace = "comb"

// ContainerdRuntime implements Runtime using containerd.
type ContainerdRuntime struct {
	client *client.Client
	log    *zap.Logger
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
	return &ContainerdRuntime{client: c, log: log}, nil
}

func (r *ContainerdRuntime) ctx(ctx context.Context) context.Context {
	return namespaces.WithNamespace(ctx, combNamespace)
}

func (r *ContainerdRuntime) Close() error {
	return r.client.Close()
}
