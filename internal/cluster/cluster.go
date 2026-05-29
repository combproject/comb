// Package cluster implements the Hive cluster layer: gossip discovery,
// Raft consensus, gossip-driven bidding scheduler, and cross-node proxy.
package cluster

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/combproject/comb/internal/cluster/gossip"
	clraft "github.com/combproject/comb/internal/cluster/raft"
	"github.com/combproject/comb/internal/cluster/scheduler"
	"github.com/combproject/comb/internal/config"
	"github.com/combproject/comb/internal/store"
)

// Cluster is the top-level cluster object for a combd node.
type Cluster struct {
	nodeID  string
	cfg     config.ClusterConfig
	apiAddr string

	gossip  *gossip.Gossip
	raft    *clraft.Node
	store   *clraft.Store
	sched   *scheduler.Scheduler
	arbiter *scheduler.Arbiter
	log     *zap.Logger
}

// New creates and starts the cluster layer.
// nodeID is a unique identifier for this node; apiAddr is the HTTP API address
// exposed to other nodes (e.g. "192.168.1.5:2375").
func New(ctx context.Context, nodeID, apiAddr string, cfg config.ClusterConfig, log *zap.Logger) (*Cluster, error) {
	c := &Cluster{
		nodeID:  nodeID,
		cfg:     cfg,
		apiAddr: apiAddr,
		log:     log,
	}

	// ── 1. Gossip layer ───────────────────────────────────────────────
	gossipBindAddr := cfg.BindAddr
	if gossipBindAddr == "" {
		gossipBindAddr = fmt.Sprintf("0.0.0.0:%d", cfg.BindPort)
	}

	g, err := gossip.New(gossip.Config{
		NodeID:        nodeID,
		BindAddr:      gossipBindAddr,
		AdvertiseAddr: cfg.AdvertiseAddr,
		Meta: gossip.NodeMeta{
			NodeID:  nodeID,
			APIAddr: apiAddr,
		},
	}, log)
	if err != nil {
		return nil, fmt.Errorf("gossip: %w", err)
	}
	c.gossip = g

	// ── 2. Raft layer ─────────────────────────────────────────────────
	// Raft runs on BindPort+1 to avoid conflict with gossip (UDP).
	raftAddr := fmt.Sprintf("%s:%d", bindHost(cfg.BindAddr), cfg.BindPort+1)
	raftNode, err := clraft.NewNode(clraft.Config{
		NodeID:    nodeID,
		DataDir:   cfg.DataDir,
		BindAddr:  raftAddr,
		Bootstrap: len(cfg.Seeds) == 0, // bootstrap if no seeds
	}, log)
	if err != nil {
		g.Shutdown() //nolint:errcheck
		return nil, fmt.Errorf("raft: %w", err)
	}
	c.raft = raftNode
	c.store = raftNode.Store

	// ── 3. Register self in Raft state ────────────────────────────────
	if len(cfg.Seeds) == 0 {
		// Single-node bootstrap — wait for leader election then register.
		if err := raftNode.WaitForLeader(10 * time.Second); err != nil {
			return nil, fmt.Errorf("raft leader election: %w", err)
		}
		self := &store.NodeSpec{
			ID:         nodeID,
			APIAddr:    apiAddr,
			GossipAddr: gossipBindAddr,
			State:      store.NodeStateActive,
		}
		if err := c.store.UpsertNode(self); err != nil {
			return nil, fmt.Errorf("register self: %w", err)
		}
	}

	// ── 4. Scheduler ─────────────────────────────────────────────────
	c.sched = scheduler.New(nodeID, scheduler.SpreadStrategy)
	c.arbiter = scheduler.NewArbiter(c.store, c.sched, nodeID, log)

	// ── 5. Watch gossip events to sync node state ─────────────────────
	go c.watchGossip(ctx)

	log.Info("Cluster layer started",
		zap.String("node_id", nodeID),
		zap.String("api_addr", apiAddr),
		zap.String("gossip_addr", gossipBindAddr),
		zap.String("raft_addr", raftAddr))
	return c, nil
}

// Join connects to an existing cluster by dialing seed nodes.
func (c *Cluster) Join(seeds []string) error {
	// Join gossip first — this triggers the leader to add us as a Raft voter.
	if err := c.gossip.Join(seeds); err != nil {
		return fmt.Errorf("gossip join: %w", err)
	}
	// Wait for Raft leader.
	return c.raft.WaitForLeader(30 * time.Second)
}

// Store returns the Raft-backed cluster state store.
func (c *Cluster) Store() *clraft.Store { return c.store }

// NodeID returns the local node ID.
func (c *Cluster) NodeID() string { return c.nodeID }

// PlaceService schedules replicas of the given service.
// Must be called on the leader; returns an error otherwise.
func (c *Cluster) PlaceService(ctx context.Context, svc *store.ServiceSpec) error {
	return c.arbiter.PlaceService(ctx, svc)
}

// Shutdown gracefully stops all cluster subsystems.
func (c *Cluster) Shutdown() {
	c.gossip.Leave()    //nolint:errcheck
	c.gossip.Shutdown() //nolint:errcheck
	c.raft.Shutdown()   //nolint:errcheck
}

// watchGossip processes membership events and keeps Raft node state in sync.
func (c *Cluster) watchGossip(ctx context.Context) {
	ch := c.gossip.Subscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			c.handleGossipEvent(ev)
		}
	}
}

func (c *Cluster) handleGossipEvent(ev gossip.Event) {
	if !c.store.IsLeader() {
		return
	}
	switch ev.Kind {
	case gossip.EventJoin, gossip.EventUpdate:
		if ev.Meta.NodeID == "" {
			return
		}
		node := &store.NodeSpec{
			ID:         ev.Meta.NodeID,
			APIAddr:    ev.Meta.APIAddr,
			GossipAddr: ev.NodeID,
			State:      store.NodeStateActive,
		}
		if err := c.store.UpsertNode(node); err != nil {
			c.log.Warn("gossip: failed to upsert node", zap.String("id", ev.Meta.NodeID), zap.Error(err))
		}
		// If the new node is also a Raft peer, add it as a voter.
		raftAddr := fmt.Sprintf("%s:%d", bindHost(ev.Meta.APIAddr), c.cfg.BindPort+1)
		c.raft.AddVoter(ev.Meta.NodeID, raftAddr) //nolint:errcheck

	case gossip.EventLeave, gossip.EventFail:
		if ev.Meta.NodeID != "" {
			n, ok := c.store.GetNode(ev.Meta.NodeID)
			if ok {
				n.State = store.NodeStateDown
				c.store.UpsertNode(n) //nolint:errcheck
			}
		}
	}
}

// bindHost extracts the host from a host:port string, defaulting to 0.0.0.0.
func bindHost(addr string) string {
	if addr == "" {
		return "0.0.0.0"
	}
	// If it's already just a host without port, return it.
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[:i]
		}
	}
	return addr
}
