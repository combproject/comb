package scheduler

import (
	"context"
	"testing"

	"go.uber.org/zap"

	"github.com/combproject/comb/internal/store"
)

func TestScheduler_EligibleNode(t *testing.T) {
	s := New("node1", SpreadStrategy)

	svc := &store.ServiceSpec{ID: "svc1", Name: "web"}
	node := &store.NodeSpec{ID: "node1", State: store.NodeStateActive}

	bid, ok := s.Evaluate(svc, node, nil)
	if !ok {
		t.Fatal("expected eligible bid")
	}
	if bid.NodeID != "node1" {
		t.Fatalf("unexpected node id: %s", bid.NodeID)
	}
	if bid.Score <= 0 {
		t.Fatalf("expected positive score, got %f", bid.Score)
	}
}

func TestScheduler_DownNodeIneligible(t *testing.T) {
	s := New("node1", SpreadStrategy)
	svc := &store.ServiceSpec{ID: "svc1", Name: "web"}
	node := &store.NodeSpec{ID: "node1", State: store.NodeStateDown}

	_, ok := s.Evaluate(svc, node, nil)
	if ok {
		t.Fatal("down node should not be eligible")
	}
}

func TestScheduler_ConstraintFilters(t *testing.T) {
	s := New("node1", SpreadStrategy)
	svc := &store.ServiceSpec{
		ID:          "svc1",
		Constraints: []string{"node.labels.env==prod"},
	}
	node := &store.NodeSpec{
		ID:     "node1",
		State:  store.NodeStateActive,
		Labels: map[string]string{"env": "dev"},
	}
	_, ok := s.Evaluate(svc, node, nil)
	if ok {
		t.Fatal("node with wrong label should be filtered")
	}
}

// mockStore implements scheduler.Storer for testing Arbiter.
type mockStore struct {
	nodes    []*store.NodeSpec
	tasks    []*store.TaskPlacement
	upserted []*store.TaskPlacement
}

func (m *mockStore) IsLeader() bool                                  { return true }
func (m *mockStore) ListNodes() []*store.NodeSpec                    { return m.nodes }
func (m *mockStore) ListTasks() []*store.TaskPlacement               { return m.tasks }
func (m *mockStore) UpsertTask(t *store.TaskPlacement) error {
	m.upserted = append(m.upserted, t)
	return nil
}

func TestArbiter_PlacesAllSlots(t *testing.T) {
	st := &mockStore{
		nodes: []*store.NodeSpec{
			{ID: "n1", State: store.NodeStateActive},
			{ID: "n2", State: store.NodeStateActive},
		},
	}
	sch := New("n1", SpreadStrategy)
	log, _ := zap.NewDevelopment()
	arb := NewArbiter(st, sch, "n1", log)

	svc := &store.ServiceSpec{
		ID:       "svc1",
		Name:     "web",
		Replicas: 2,
	}
	if err := arb.PlaceService(context.Background(), svc); err != nil {
		t.Fatalf("PlaceService: %v", err)
	}
	if len(st.upserted) != 2 {
		t.Fatalf("expected 2 tasks upserted, got %d", len(st.upserted))
	}
}
