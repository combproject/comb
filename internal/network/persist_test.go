package network

import (
	"encoding/json"
	"net"
	"os"
	"testing"
	"time"

	"go.uber.org/zap"
)

// TestPersistLockedRoundTrip verifies that persistLocked writes only
// user-defined bridge networks (not the predefined ones) in a reloadable shape.
func TestPersistLockedRoundTrip(t *testing.T) {
	dir := t.TempDir()
	m := &Manager{
		nets:      map[string]*netDef{},
		byName:    map[string]string{},
		endpoints: map[string][]*Endpoint{},
		stateDir:  dir,
		log:       zap.NewNop(),
	}

	_, ipnet, _ := net.ParseCIDR("172.19.5.0/24")
	m.nets["bridge"] = &netDef{id: "bridge", name: "bridge", driver: "bridge", bridge: "comb0", ipnet: ipnet, gateway: net.ParseIP("172.18.0.1")}
	m.nets["host"] = &netDef{id: "host", name: "host", driver: "host"}
	user := &netDef{
		id: "abc123def456", name: "mynet", driver: "bridge", bridge: "br-abc123def456",
		ipnet: ipnet, gateway: net.ParseIP("172.19.5.1").To4(),
		labels: map[string]string{"k": "v"}, created: time.Now(),
	}
	m.nets[user.id] = user

	m.persistLocked()

	data, err := os.ReadFile(m.networksFile())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	var saved []persistedNet
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(saved) != 1 {
		t.Fatalf("persisted %d networks, want 1 (user-defined only): %+v", len(saved), saved)
	}
	got := saved[0]
	if got.Name != "mynet" || got.Subnet != "172.19.5.0/24" || got.Gateway != "172.19.5.1" {
		t.Errorf("unexpected persisted net: %+v", got)
	}
	if got.Labels["k"] != "v" {
		t.Errorf("labels not persisted: %+v", got.Labels)
	}
}

// TestLoadPersistedMissingFileIsSafe verifies a missing state file is a no-op.
func TestLoadPersistedMissingFileIsSafe(t *testing.T) {
	m := &Manager{
		nets:     map[string]*netDef{},
		byName:   map[string]string{},
		stateDir: t.TempDir(),
		log:      zap.NewNop(),
	}
	m.loadPersistedLocked() // must not panic
	if len(m.nets) != 0 {
		t.Errorf("expected no networks, got %d", len(m.nets))
	}
}
