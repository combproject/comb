// Package gossip wraps hashicorp/memberlist to provide SWIM-based node
// discovery and failure detection for the Hive cluster.
package gossip

import (
	"encoding/json"
	"fmt"
	"net"
	"sync"

	"github.com/hashicorp/memberlist"
	"go.uber.org/zap"
)

// NodeMeta is broadcast to every cluster member via memberlist metadata.
type NodeMeta struct {
	NodeID  string            `json:"id"`
	APIAddr string            `json:"api_addr"`
	Labels  map[string]string `json:"labels,omitempty"`
	// Resource headroom (updated periodically by the scheduler).
	FreeCPUMilli int64 `json:"free_cpu_milli"`
	FreeMemBytes int64 `json:"free_mem_bytes"`
}

// Event is emitted on the cluster event bus when node membership changes.
type Event struct {
	Kind   EventKind
	NodeID string
	Meta   NodeMeta
}

// EventKind classifies the membership change.
type EventKind uint8

const (
	EventJoin  EventKind = iota
	EventLeave           // graceful leave
	EventFail            // failure-detected leave
	EventUpdate          // metadata update
)

// Gossip manages the memberlist instance.
type Gossip struct {
	ml      *memberlist.Memberlist
	meta    NodeMeta
	metaMu  sync.RWMutex
	subs    []chan<- Event
	subsMu  sync.Mutex
	log     *zap.Logger
}

// Config contains parameters for starting the gossip layer.
type Config struct {
	NodeID      string
	BindAddr    string // host:port
	AdvertiseAddr string // optional: public-facing addr if behind NAT
	Meta        NodeMeta
}

// New starts a memberlist instance.  Call Join() to connect to existing peers.
func New(cfg Config, log *zap.Logger) (*Gossip, error) {
	g := &Gossip{meta: cfg.Meta, log: log}

	host, portStr, err := net.SplitHostPort(cfg.BindAddr)
	if err != nil {
		return nil, fmt.Errorf("gossip bind addr: %w", err)
	}
	var port int
	fmt.Sscanf(portStr, "%d", &port)

	mlCfg := memberlist.DefaultLANConfig()
	mlCfg.Name = cfg.NodeID
	mlCfg.BindAddr = host
	mlCfg.BindPort = port
	if cfg.AdvertiseAddr != "" {
		ah, ap, err := net.SplitHostPort(cfg.AdvertiseAddr)
		if err == nil {
			mlCfg.AdvertiseAddr = ah
			fmt.Sscanf(ap, "%d", &mlCfg.AdvertisePort)
		}
	}
	mlCfg.Delegate = g
	mlCfg.Events = &eventDelegate{g: g}
	mlCfg.Logger = newStdLogger(log)

	ml, err := memberlist.Create(mlCfg)
	if err != nil {
		return nil, fmt.Errorf("memberlist create: %w", err)
	}
	g.ml = ml

	log.Info("Gossip started", zap.String("node_id", cfg.NodeID),
		zap.String("addr", cfg.BindAddr))
	return g, nil
}

// Join contacts seed addresses to enter an existing cluster.
func (g *Gossip) Join(seeds []string) error {
	if len(seeds) == 0 {
		return nil
	}
	n, err := g.ml.Join(seeds)
	if err != nil {
		return fmt.Errorf("gossip join: %w", err)
	}
	g.log.Info("Gossip joined cluster", zap.Int("peers", n))
	return nil
}

// UpdateMeta replaces the local node metadata and triggers a memberlist push.
func (g *Gossip) UpdateMeta(meta NodeMeta) error {
	g.metaMu.Lock()
	g.meta = meta
	g.metaMu.Unlock()
	return g.ml.UpdateNode(0)
}

// Members returns the current live member list.
func (g *Gossip) Members() []*memberlist.Node { return g.ml.Members() }

// Subscribe returns a channel that receives cluster events.
// The channel is buffered (32); slow consumers will miss events.
func (g *Gossip) Subscribe() <-chan Event {
	ch := make(chan Event, 32)
	g.subsMu.Lock()
	g.subs = append(g.subs, ch)
	g.subsMu.Unlock()
	return ch
}

// NodeMetaFor decodes the NodeMeta from a memberlist.Node.
func NodeMetaFor(n *memberlist.Node) (NodeMeta, error) {
	var m NodeMeta
	if len(n.Meta) == 0 {
		return m, nil
	}
	return m, json.Unmarshal(n.Meta, &m)
}

// Leave gracefully departs the cluster.
func (g *Gossip) Leave() error { return g.ml.Leave(0) }

// Shutdown stops the gossip layer.
func (g *Gossip) Shutdown() error { return g.ml.Shutdown() }

// ─── memberlist.Delegate ─────────────────────────────────────────────────────

// NodeMeta serialises our NodeMeta into the memberlist metadata slot.
func (g *Gossip) NodeMeta(limit int) []byte {
	g.metaMu.RLock()
	defer g.metaMu.RUnlock()
	data, _ := json.Marshal(g.meta)
	if len(data) > limit {
		return data[:limit]
	}
	return data
}

func (g *Gossip) NotifyMsg([]byte)                          {}
func (g *Gossip) GetBroadcasts(int, int) [][]byte           { return nil }
func (g *Gossip) LocalState(bool) []byte                    { return nil }
func (g *Gossip) MergeRemoteState([]byte, bool)             {}

// ─── memberlist.EventDelegate ────────────────────────────────────────────────

type eventDelegate struct{ g *Gossip }

func (e *eventDelegate) NotifyJoin(n *memberlist.Node) {
	meta, _ := NodeMetaFor(n)
	e.g.publish(Event{Kind: EventJoin, NodeID: n.Name, Meta: meta})
}
func (e *eventDelegate) NotifyLeave(n *memberlist.Node) {
	meta, _ := NodeMetaFor(n)
	e.g.publish(Event{Kind: EventLeave, NodeID: n.Name, Meta: meta})
}
func (e *eventDelegate) NotifyUpdate(n *memberlist.Node) {
	meta, _ := NodeMetaFor(n)
	e.g.publish(Event{Kind: EventUpdate, NodeID: n.Name, Meta: meta})
}

func (g *Gossip) publish(ev Event) {
	g.subsMu.Lock()
	defer g.subsMu.Unlock()
	for _, ch := range g.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}
