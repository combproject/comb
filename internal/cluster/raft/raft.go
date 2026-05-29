// Package raft wraps hashicorp/raft to provide Hive cluster consensus.
package raft

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	hraft "github.com/hashicorp/raft"
	raftboltdb "github.com/hashicorp/raft-boltdb/v2"
	"go.uber.org/zap"
)

// Config contains parameters for starting the Raft node.
type Config struct {
	NodeID    string
	DataDir   string
	BindAddr  string // host:port for Raft TCP transport
	Bootstrap bool   // true → single-node bootstrap (first node)
}

// Node is a running Raft consensus participant.
type Node struct {
	*Store
	log *zap.Logger
}

// NewNode starts a Raft node.  Call Bootstrap() or Join() after peers are ready.
func NewNode(cfg Config, log *zap.Logger) (*Node, error) {
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return nil, fmt.Errorf("raft data dir: %w", err)
	}

	// TCP transport
	addr, err := net.ResolveTCPAddr("tcp", cfg.BindAddr)
	if err != nil {
		return nil, fmt.Errorf("resolve raft addr %s: %w", cfg.BindAddr, err)
	}
	transport, err := hraft.NewTCPTransport(cfg.BindAddr, addr, 3, 10*time.Second, nil)
	if err != nil {
		return nil, fmt.Errorf("raft transport: %w", err)
	}

	// Log store (BoltDB)
	boltPath := filepath.Join(cfg.DataDir, "raft.db")
	logStore, err := raftboltdb.NewBoltStore(boltPath)
	if err != nil {
		return nil, fmt.Errorf("raft bolt store: %w", err)
	}

	// Stable store shares the same BoltDB
	stableStore := logStore

	// Snapshot store
	snapDir := filepath.Join(cfg.DataDir, "snapshots")
	snapStore, err := hraft.NewFileSnapshotStore(snapDir, 2, nil)
	if err != nil {
		return nil, fmt.Errorf("raft snapshot store: %w", err)
	}

	// Configuration
	rc := hraft.DefaultConfig()
	rc.LocalID = hraft.ServerID(cfg.NodeID)
	rc.HeartbeatTimeout = 500 * time.Millisecond
	rc.ElectionTimeout = 500 * time.Millisecond
	rc.CommitTimeout = 50 * time.Millisecond
	rc.Logger = newHCLogAdapter(log)

	fsm := NewFSM()

	r, err := hraft.NewRaft(rc, fsm, logStore, stableStore, snapStore, transport)
	if err != nil {
		return nil, fmt.Errorf("new raft: %w", err)
	}

	if cfg.Bootstrap {
		cfg := hraft.Configuration{
			Servers: []hraft.Server{{
				ID:      rc.LocalID,
				Address: transport.LocalAddr(),
			}},
		}
		f := r.BootstrapCluster(cfg)
		if err := f.Error(); err != nil && err != hraft.ErrCantBootstrap {
			return nil, fmt.Errorf("bootstrap raft: %w", err)
		}
	}

	log.Info("Raft node started", zap.String("node_id", string(rc.LocalID)),
		zap.String("addr", cfg.BindAddr))

	return &Node{Store: newStore(r, fsm), log: log}, nil
}

// AddVoter adds a new peer to the cluster.  Must be called on the leader.
func (n *Node) AddVoter(id, addr string) error {
	f := n.raft.AddVoter(hraft.ServerID(id), hraft.ServerAddress(addr), 0, 10*time.Second)
	return f.Error()
}

// RemoveServer removes a peer.  Must be called on the leader.
func (n *Node) RemoveServer(id string) error {
	f := n.raft.RemoveServer(hraft.ServerID(id), 0, 10*time.Second)
	return f.Error()
}

// Shutdown gracefully stops the Raft node.
func (n *Node) Shutdown() error {
	return n.raft.Shutdown().Error()
}

// WaitForLeader blocks until a leader is elected or the timeout expires.
func (n *Node) WaitForLeader(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if l, _ := n.raft.LeaderWithID(); l != "" {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for Raft leader")
}
