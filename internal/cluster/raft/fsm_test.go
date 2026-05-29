package raft

import (
	"encoding/json"
	"testing"

	hraft "github.com/hashicorp/raft"

	"github.com/combproject/comb/internal/store"
)

func applyCmd(t *testing.T, fsm *FSM, op CommandType, payload interface{}) {
	t.Helper()
	p, _ := json.Marshal(payload)
	data, _ := json.Marshal(Command{Op: op, Payload: p})
	fsm.Apply(&hraft.Log{Data: data})
}

func TestFSM_UpsertRemoveNode(t *testing.T) {
	f := NewFSM()

	node := &store.NodeSpec{ID: "n1", Hostname: "host1", State: store.NodeStateActive}
	applyCmd(t, f, CmdUpsertNode, node)

	st := f.State()
	if _, ok := st.Nodes["n1"]; !ok {
		t.Fatal("node n1 not found after upsert")
	}

	applyCmd(t, f, CmdRemoveNode, "n1")
	st = f.State()
	if _, ok := st.Nodes["n1"]; ok {
		t.Fatal("node n1 still present after remove")
	}
}

func TestFSM_UpsertService_RemovesCascadesToTasks(t *testing.T) {
	f := NewFSM()

	svc := &store.ServiceSpec{ID: "svc1", Name: "web"}
	applyCmd(t, f, CmdUpsertService, svc)

	task := &store.TaskPlacement{ID: "t1", ServiceID: "svc1", NodeID: "n1", State: store.TaskStateRunning}
	applyCmd(t, f, CmdUpsertTask, task)

	// Remove service → tasks for that service should also be purged.
	applyCmd(t, f, CmdRemoveService, "svc1")
	st := f.State()
	if _, ok := st.Services["svc1"]; ok {
		t.Fatal("service still present after remove")
	}
	if _, ok := st.Tasks["t1"]; ok {
		t.Fatal("task still present after service remove")
	}
}

func TestFSM_SnapshotRestore(t *testing.T) {
	f := NewFSM()

	node := &store.NodeSpec{ID: "n1", State: store.NodeStateActive}
	applyCmd(t, f, CmdUpsertNode, node)

	snap, err := f.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	f2 := NewFSM()
	sink := &memSink{}
	if err := snap.Persist(sink); err != nil {
		t.Fatalf("persist: %v", err)
	}
	if err := f2.Restore(sink); err != nil {
		t.Fatalf("restore: %v", err)
	}

	st2 := f2.State()
	if _, ok := st2.Nodes["n1"]; !ok {
		t.Fatal("node n1 not found after restore")
	}
}

func TestFSM_WatchNotifies(t *testing.T) {
	f := NewFSM()
	ch := f.Watch()

	node := &store.NodeSpec{ID: "n1", State: store.NodeStateActive}
	applyCmd(t, f, CmdUpsertNode, node)

	select {
	case <-ch:
	default:
		t.Fatal("Watch channel not closed after state change")
	}
}

// memSink implements hraft.SnapshotSink + io.ReadCloser for testing.
type memSink struct {
	data []byte
	pos  int
}

func (s *memSink) Write(p []byte) (int, error) { s.data = append(s.data, p...); return len(p), nil }
func (s *memSink) Close() error                { return nil }
func (s *memSink) Cancel() error               { return nil }
func (s *memSink) ID() string                  { return "mem" }
func (s *memSink) Read(p []byte) (int, error) {
	if s.pos >= len(s.data) {
		return 0, nil
	}
	n := copy(p, s.data[s.pos:])
	s.pos += n
	return n, nil
}
