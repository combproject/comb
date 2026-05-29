package scheduler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"time"

	"go.uber.org/zap"

	"github.com/combproject/comb/internal/store"
)

const bidTimeout = 150 * time.Millisecond

// Arbiter runs on the Raft leader and commits task placements to Raft.
// In Phase 3 it scores all known nodes locally; Phase 4 will add gossip-based
// distributed bidding.
type Arbiter struct {
	store    Storer
	localSch *Scheduler
	nodeID   string
	log      *zap.Logger
}

// Storer is the subset of the Raft store used by the arbiter.
type Storer interface {
	IsLeader() bool
	ListNodes() []*store.NodeSpec
	ListTasks() []*store.TaskPlacement
	UpsertTask(*store.TaskPlacement) error
}

// NewArbiter creates an Arbiter.
func NewArbiter(st Storer, sch *Scheduler, nodeID string, log *zap.Logger) *Arbiter {
	return &Arbiter{store: st, localSch: sch, nodeID: nodeID, log: log}
}

// PlaceService decides node assignments for all pending replicas of svc and
// writes TaskPlacement records to Raft.
func (a *Arbiter) PlaceService(ctx context.Context, svc *store.ServiceSpec) error {
	if !a.store.IsLeader() {
		return fmt.Errorf("not the Raft leader")
	}

	existing := make(map[uint64]bool)
	for _, t := range a.store.ListTasks() {
		if t.ServiceID == svc.ID &&
			(t.State == store.TaskStatePending || t.State == store.TaskStateAssigned || t.State == store.TaskStateRunning) {
			existing[t.Slot] = true
		}
	}

	var needed []uint64
	for slot := uint64(0); slot < svc.Replicas; slot++ {
		if !existing[slot] {
			needed = append(needed, slot)
		}
	}
	if len(needed) == 0 {
		return nil
	}

	nodes := a.store.ListNodes()
	allTasks := a.store.ListTasks()

	for _, slot := range needed {
		winner, err := a.pickNode(ctx, svc, slot, nodes, allTasks)
		if err != nil {
			a.log.Warn("scheduler: no eligible node for slot",
				zap.String("service", svc.ID), zap.Uint64("slot", slot), zap.Error(err))
			continue
		}

		task := &store.TaskPlacement{
			ID:          newID(),
			ServiceID:   svc.ID,
			ServiceName: svc.Name,
			NodeID:      winner,
			Slot:        slot,
			State:       store.TaskStatePending,
		}
		if err := a.store.UpsertTask(task); err != nil {
			return fmt.Errorf("upsert task: %w", err)
		}
		a.log.Info("scheduler: placed task",
			zap.String("service", svc.Name), zap.Uint64("slot", slot), zap.String("node", winner))
	}
	return nil
}

// pickNode selects the best node for a single task slot by scoring all active
// nodes that pass constraints. Bids from remote nodes are requested via gossip
// but for simplicity in Phase 3 we score all known nodes locally.
func (a *Arbiter) pickNode(
	_ context.Context,
	svc *store.ServiceSpec,
	slot uint64,
	nodes []*store.NodeSpec,
	allTasks []*store.TaskPlacement,
) (string, error) {
	type candidate struct {
		nodeID string
		score  float64
	}
	var candidates []candidate

	for _, n := range nodes {
		if n.State != store.NodeStateActive {
			continue
		}
		if !nodePassesConstraints(n, svc.Constraints) {
			continue
		}
		if violatesAntiAffinity(n.ID, svc.ID, allTasks) {
			continue
		}
		s := score(n, allTasks, svc.Resources.Reservations, SpreadStrategy)
		candidates = append(candidates, candidate{nodeID: n.ID, score: s})
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("no eligible nodes for slot %d", slot)
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].score > candidates[j].score
	})
	return candidates[0].nodeID, nil
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b) //nolint:errcheck
	return hex.EncodeToString(b)
}
