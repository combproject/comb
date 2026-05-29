package raft

import (
	"encoding/json"
	"fmt"
	"time"

	hraft "github.com/hashicorp/raft"

	"github.com/combproject/comb/internal/store"
)

const raftApplyTimeout = 5 * time.Second

// Store wraps the Raft node and FSM, exposing typed write operations.
// Reads are served directly from the FSM without going through Raft.
type Store struct {
	raft *hraft.Raft
	fsm  *FSM
}

func newStore(r *hraft.Raft, f *FSM) *Store { return &Store{raft: r, fsm: f} }

// ─── helpers ────────────────────────────────────────────────────────────────

func (s *Store) apply(op CommandType, payload interface{}) error {
	p, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	data, err := json.Marshal(Command{Op: op, Payload: p})
	if err != nil {
		return err
	}
	f := s.raft.Apply(data, raftApplyTimeout)
	if err := f.Error(); err != nil {
		return fmt.Errorf("raft apply: %w", err)
	}
	if resp := f.Response(); resp != nil {
		if e, ok := resp.(error); ok {
			return e
		}
	}
	return nil
}

// ─── Nodes ───────────────────────────────────────────────────────────────────

func (s *Store) UpsertNode(n *store.NodeSpec) error {
	n.UpdatedAt = time.Now().UTC()
	return s.apply(CmdUpsertNode, n)
}

func (s *Store) RemoveNode(id string) error { return s.apply(CmdRemoveNode, id) }

func (s *Store) GetNode(id string) (*store.NodeSpec, bool) {
	st := s.fsm.State()
	n, ok := st.Nodes[id]
	return n, ok
}

func (s *Store) ListNodes() []*store.NodeSpec {
	st := s.fsm.State()
	out := make([]*store.NodeSpec, 0, len(st.Nodes))
	for _, n := range st.Nodes {
		out = append(out, n)
	}
	return out
}

// ─── Services ────────────────────────────────────────────────────────────────

func (s *Store) UpsertService(svc *store.ServiceSpec) error {
	now := time.Now().UTC()
	svc.UpdatedAt = now
	if svc.CreatedAt.IsZero() {
		svc.CreatedAt = now
	}
	return s.apply(CmdUpsertService, svc)
}

func (s *Store) RemoveService(id string) error { return s.apply(CmdRemoveService, id) }

func (s *Store) GetService(id string) (*store.ServiceSpec, bool) {
	st := s.fsm.State()
	v, ok := st.Services[id]
	return v, ok
}

func (s *Store) ListServices() []*store.ServiceSpec {
	st := s.fsm.State()
	out := make([]*store.ServiceSpec, 0, len(st.Services))
	for _, v := range st.Services {
		out = append(out, v)
	}
	return out
}

// ─── Tasks ───────────────────────────────────────────────────────────────────

func (s *Store) UpsertTask(t *store.TaskPlacement) error {
	now := time.Now().UTC()
	t.UpdatedAt = now
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	return s.apply(CmdUpsertTask, t)
}

func (s *Store) RemoveTask(id string) error { return s.apply(CmdRemoveTask, id) }

func (s *Store) GetTask(id string) (*store.TaskPlacement, bool) {
	st := s.fsm.State()
	v, ok := st.Tasks[id]
	return v, ok
}

func (s *Store) ListTasks() []*store.TaskPlacement {
	st := s.fsm.State()
	out := make([]*store.TaskPlacement, 0, len(st.Tasks))
	for _, v := range st.Tasks {
		out = append(out, v)
	}
	return out
}

func (s *Store) TasksForService(serviceID string) []*store.TaskPlacement {
	st := s.fsm.State()
	var out []*store.TaskPlacement
	for _, t := range st.Tasks {
		if t.ServiceID == serviceID {
			out = append(out, t)
		}
	}
	return out
}

func (s *Store) TasksForNode(nodeID string) []*store.TaskPlacement {
	st := s.fsm.State()
	var out []*store.TaskPlacement
	for _, t := range st.Tasks {
		if t.NodeID == nodeID {
			out = append(out, t)
		}
	}
	return out
}

// ─── Networks ────────────────────────────────────────────────────────────────

func (s *Store) UpsertNetwork(n *store.NetworkSpec) error {
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	return s.apply(CmdUpsertNetwork, n)
}

func (s *Store) RemoveNetwork(id string) error { return s.apply(CmdRemoveNetwork, id) }

func (s *Store) GetNetwork(id string) (*store.NetworkSpec, bool) {
	st := s.fsm.State()
	v, ok := st.Networks[id]
	return v, ok
}

func (s *Store) ListNetworks() []*store.NetworkSpec {
	st := s.fsm.State()
	out := make([]*store.NetworkSpec, 0, len(st.Networks))
	for _, v := range st.Networks {
		out = append(out, v)
	}
	return out
}

// ─── IPAM ────────────────────────────────────────────────────────────────────

func (s *Store) UpsertIPAM(a *store.IPAMAllocation) error { return s.apply(CmdUpsertIPAM, a) }
func (s *Store) ReleaseIPAM(id string) error              { return s.apply(CmdReleaseIPAM, id) }

func (s *Store) ListIPAM() []*store.IPAMAllocation {
	st := s.fsm.State()
	out := make([]*store.IPAMAllocation, 0, len(st.IPAM))
	for _, v := range st.IPAM {
		out = append(out, v)
	}
	return out
}

// ─── Read-only FSM access ────────────────────────────────────────────────────

func (s *Store) FSM() *FSM         { return s.fsm }
func (s *Store) Raft() *hraft.Raft { return s.raft }
func (s *Store) IsLeader() bool    { return s.raft.State() == hraft.Leader }
func (s *Store) LeaderAddr() string {
	addr, _ := s.raft.LeaderWithID()
	return string(addr)
}
