package raft

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"

	hraft "github.com/hashicorp/raft"

	"github.com/combproject/comb/internal/store"
)

// CommandType tags each Raft log entry.
type CommandType uint8

const (
	CmdUpsertNode     CommandType = iota // NodeSpec
	CmdRemoveNode                        // nodeID string
	CmdUpsertService                     // ServiceSpec
	CmdRemoveService                     // serviceID string
	CmdUpsertTask                        // TaskPlacement
	CmdRemoveTask                        // taskID string
	CmdUpsertNetwork                     // NetworkSpec
	CmdRemoveNetwork                     // networkID string
	CmdUpsertIPAM                        // IPAMAllocation
	CmdReleaseIPAM                       // allocationID string
)

// Command is the entry written to the Raft log.
type Command struct {
	Op      CommandType     `json:"op"`
	Payload json.RawMessage `json:"payload"`
}

// FSM is the Raft finite state machine that holds authoritative cluster state.
type FSM struct {
	mu    sync.RWMutex
	state *store.ClusterState
	// watchers are notified on every Apply; closed and replaced each cycle.
	watchMu  sync.Mutex
	watchCh  chan struct{}
}

// NewFSM returns an initialised FSM.
func NewFSM() *FSM {
	return &FSM{
		state:  store.NewClusterState(),
		watchCh: make(chan struct{}),
	}
}

// Apply is called on every committed Raft log entry.
func (f *FSM) Apply(l *hraft.Log) interface{} {
	var cmd Command
	if err := json.Unmarshal(l.Data, &cmd); err != nil {
		return fmt.Errorf("fsm apply: decode: %w", err)
	}

	f.mu.Lock()
	err := f.applyCommand(cmd)
	f.mu.Unlock()

	if err == nil {
		f.notify()
	}
	return err
}

func (f *FSM) applyCommand(cmd Command) error {
	switch cmd.Op {
	case CmdUpsertNode:
		var v store.NodeSpec
		if err := json.Unmarshal(cmd.Payload, &v); err != nil {
			return err
		}
		f.state.Nodes[v.ID] = &v

	case CmdRemoveNode:
		var id string
		if err := json.Unmarshal(cmd.Payload, &id); err != nil {
			return err
		}
		delete(f.state.Nodes, id)

	case CmdUpsertService:
		var v store.ServiceSpec
		if err := json.Unmarshal(cmd.Payload, &v); err != nil {
			return err
		}
		f.state.Services[v.ID] = &v

	case CmdRemoveService:
		var id string
		if err := json.Unmarshal(cmd.Payload, &id); err != nil {
			return err
		}
		delete(f.state.Services, id)
		// also drop tasks for this service
		for tid, t := range f.state.Tasks {
			if t.ServiceID == id {
				delete(f.state.Tasks, tid)
			}
		}

	case CmdUpsertTask:
		var v store.TaskPlacement
		if err := json.Unmarshal(cmd.Payload, &v); err != nil {
			return err
		}
		f.state.Tasks[v.ID] = &v

	case CmdRemoveTask:
		var id string
		if err := json.Unmarshal(cmd.Payload, &id); err != nil {
			return err
		}
		delete(f.state.Tasks, id)

	case CmdUpsertNetwork:
		var v store.NetworkSpec
		if err := json.Unmarshal(cmd.Payload, &v); err != nil {
			return err
		}
		f.state.Networks[v.ID] = &v

	case CmdRemoveNetwork:
		var id string
		if err := json.Unmarshal(cmd.Payload, &id); err != nil {
			return err
		}
		delete(f.state.Networks, id)

	case CmdUpsertIPAM:
		var v store.IPAMAllocation
		if err := json.Unmarshal(cmd.Payload, &v); err != nil {
			return err
		}
		f.state.IPAM[v.ID] = &v

	case CmdReleaseIPAM:
		var id string
		if err := json.Unmarshal(cmd.Payload, &id); err != nil {
			return err
		}
		delete(f.state.IPAM, id)

	default:
		return fmt.Errorf("unknown command op: %d", cmd.Op)
	}
	return nil
}

// Snapshot returns a full serialised snapshot of current state.
func (f *FSM) Snapshot() (hraft.FSMSnapshot, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	data, err := json.Marshal(f.state)
	if err != nil {
		return nil, err
	}
	return &fsmSnapshot{data: data}, nil
}

// Restore replaces FSM state from a snapshot reader.
func (f *FSM) Restore(rc io.ReadCloser) error {
	defer rc.Close()
	var s store.ClusterState
	if err := json.NewDecoder(rc).Decode(&s); err != nil {
		return err
	}
	f.mu.Lock()
	f.state = &s
	f.mu.Unlock()
	f.notify()
	return nil
}

// State returns a read-only snapshot of the current state (copy on read).
func (f *FSM) State() *store.ClusterState {
	f.mu.RLock()
	defer f.mu.RUnlock()
	// Deep copy via JSON round-trip to keep callers independent of FSM locks.
	data, _ := json.Marshal(f.state)
	var s store.ClusterState
	json.Unmarshal(data, &s) //nolint:errcheck
	return &s
}

// Watch returns a channel that is closed whenever the state changes.
// Callers should loop: for { <-fsm.Watch(); ... }.
func (f *FSM) Watch() <-chan struct{} {
	f.watchMu.Lock()
	ch := f.watchCh
	f.watchMu.Unlock()
	return ch
}

func (f *FSM) notify() {
	f.watchMu.Lock()
	old := f.watchCh
	f.watchCh = make(chan struct{})
	f.watchMu.Unlock()
	close(old)
}

// fsmSnapshot is the hraft.FSMSnapshot implementation.
type fsmSnapshot struct{ data []byte }

func (s *fsmSnapshot) Persist(sink hraft.SnapshotSink) error {
	_, err := sink.Write(s.data)
	if err != nil {
		sink.Cancel()
		return err
	}
	return sink.Close()
}

func (s *fsmSnapshot) Release() {}
