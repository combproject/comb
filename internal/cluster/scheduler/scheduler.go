// Package scheduler implements per-node bid computation for the Hive scheduler.
package scheduler

import (
	"math/rand"
	"time"

	"github.com/combproject/comb/internal/store"
)

// Bid is the placement offer produced by a single node.
type Bid struct {
	NodeID string
	Score  float64
}

// Scheduler produces bids for task placement on the local node.
type Scheduler struct {
	nodeID   string
	strategy Strategy
	rng      *rand.Rand
}

// New creates a Scheduler for the local node.
func New(nodeID string, strategy Strategy) *Scheduler {
	return &Scheduler{
		nodeID:   nodeID,
		strategy: strategy,
		rng:      rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Evaluate returns a Bid for placing one task of the given service on this node.
// Returns (Bid{}, false) if the node is ineligible.
func (s *Scheduler) Evaluate(
	svc *store.ServiceSpec,
	localNode *store.NodeSpec,
	allTasks []*store.TaskPlacement,
) (Bid, bool) {
	if localNode.State != store.NodeStateActive {
		return Bid{}, false
	}
	if !nodePassesConstraints(localNode, svc.Constraints) {
		return Bid{}, false
	}

	base := score(localNode, allTasks, svc.Resources.Reservations, s.strategy)
	// Add small random jitter to break ties.
	jitter := s.rng.Float64() * 0.01
	return Bid{NodeID: s.nodeID, Score: base + jitter}, true
}
