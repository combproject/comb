package network

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"
)

// persistedNet is the on-disk representation of a user-defined network.
type persistedNet struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Driver   string            `json:"driver"`
	Bridge   string            `json:"bridge"`
	Subnet   string            `json:"subnet"`
	Gateway  string            `json:"gateway"`
	Internal bool              `json:"internal"`
	Options  map[string]string `json:"options,omitempty"`
	Labels   map[string]string `json:"labels,omitempty"`
	Created  time.Time         `json:"created"`
}

func (m *Manager) networksFile() string {
	return filepath.Join(m.stateDir, "networks.json")
}

// persistLocked writes the user-defined networks to disk (caller holds m.mu).
func (m *Manager) persistLocked() {
	if m.stateDir == "" {
		return
	}
	var out []persistedNet
	for _, nd := range m.nets {
		if nd.id == defaultNetworkID || nd.bridge == "" {
			continue // skip predefined / non-bridge networks
		}
		out = append(out, persistedNet{
			ID:       nd.id,
			Name:     nd.name,
			Driver:   nd.driver,
			Bridge:   nd.bridge,
			Subnet:   nd.ipnet.String(),
			Gateway:  nd.gateway.String(),
			Internal: nd.internal,
			Options:  nd.options,
			Labels:   nd.labels,
			Created:  nd.created,
		})
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		m.log.Warn("marshal networks state", zap.Error(err))
		return
	}
	if err := os.MkdirAll(m.stateDir, 0755); err != nil {
		m.log.Warn("create network state dir", zap.Error(err))
		return
	}
	tmp := m.networksFile() + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		m.log.Warn("write networks state", zap.Error(err))
		return
	}
	if err := os.Rename(tmp, m.networksFile()); err != nil {
		m.log.Warn("rename networks state", zap.Error(err))
	}
}

// loadPersistedLocked restores user-defined networks from disk (caller holds
// m.mu). It is best-effort: a missing/corrupt file is ignored.
func (m *Manager) loadPersistedLocked() {
	if m.stateDir == "" {
		return
	}
	data, err := os.ReadFile(m.networksFile())
	if err != nil {
		return
	}
	var saved []persistedNet
	if err := json.Unmarshal(data, &saved); err != nil {
		m.log.Warn("parse networks state; ignoring", zap.Error(err))
		return
	}
	for _, p := range saved {
		if _, exists := m.nets[p.ID]; exists {
			continue
		}
		if _, exists := m.byName[p.Name]; exists {
			continue
		}
		_, ipnet, perr := net.ParseCIDR(p.Subnet)
		if perr != nil {
			m.log.Warn("restore network: bad subnet", zap.String("network", p.Name), zap.Error(perr))
			continue
		}
		nd := &netDef{
			id:       p.ID,
			name:     p.Name,
			driver:   p.Driver,
			bridge:   p.Bridge,
			ipnet:    ipnet,
			gateway:  net.ParseIP(p.Gateway).To4(),
			internal: p.Internal,
			options:  p.Options,
			labels:   p.Labels,
			created:  p.Created,
			used:     map[string]bool{},
		}
		if err := m.setupBridge(nd); err != nil {
			m.log.Warn("restore network: bridge setup failed", zap.String("network", p.Name), zap.Error(err))
			continue
		}
		if srv, derr := startDNS(m, nd); derr == nil {
			nd.dns = srv
		}
		m.nets[nd.id] = nd
		m.byName[nd.name] = nd.id
		m.log.Info("restored user network", zap.String("name", nd.name), zap.String("subnet", nd.ipnet.String()))
	}
}
