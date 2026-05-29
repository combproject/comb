package runtime

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/combproject/comb/internal/events"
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
	bus    *events.Bus // optional; set via SetEventBus

	// Restart-policy supervisor state (feature 007). manualStop marks
	// containers the user explicitly stopped/removed so the supervisor leaves
	// them alone; restartCount caps on-failure retries.
	supMu        sync.Mutex
	manualStop   map[string]bool
	restartCount map[string]int
}

// NewContainerdRuntime connects to containerd at socketPath. dataDir is where
// persistent state (e.g. user-defined networks) is stored.
func NewContainerdRuntime(ctx context.Context, socketPath, dataDir string, log *zap.Logger) (*ContainerdRuntime, error) {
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

	rt := &ContainerdRuntime{
		client:       c,
		log:          log,
		manualStop:   map[string]bool{},
		restartCount: map[string]int{},
	}

	// Best-effort default bridge setup; networking is disabled (not fatal) if
	// the host environment does not permit it.
	netStateDir := ""
	if dataDir != "" {
		netStateDir = dataDir + "/network"
	}
	if nm, nerr := network.NewManager(log, netStateDir); nerr != nil {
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

// SetEventBus attaches the event bus so the restart supervisor can publish
// die/start events on container exits and restarts.
func (r *ContainerdRuntime) SetEventBus(bus *events.Bus) { r.bus = bus }

// bgCtx returns a background, namespaced context for supervisor goroutines that
// must outlive individual API requests.
func (r *ContainerdRuntime) bgCtx() context.Context {
	return namespaces.WithNamespace(context.Background(), combNamespace)
}

func (r *ContainerdRuntime) Close() error {
	return r.client.Close()
}
