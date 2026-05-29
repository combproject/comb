package network

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestParseResolvConf(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "resolv.conf")
	content := "# comment\n" +
		"nameserver 127.0.0.53\n" + // loopback stub: must be skipped
		"nameserver 8.8.4.4\n" +
		"search example.com\n" +
		"nameserver 1.0.0.1\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	got := parseResolvConf(path)
	want := []string{"8.8.4.4:53", "1.0.0.1:53"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("upstream[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestLookupScopedPerNetwork(t *testing.T) {
	m := &Manager{
		nets:      map[string]*netDef{},
		byName:    map[string]string{},
		endpoints: map[string][]*Endpoint{},
	}
	m.endpoints["c1"] = []*Endpoint{{
		ContainerID: "c1", NetworkID: "netA", IP: net.ParseIP("172.19.0.2"), Names: []string{"web", "c1abcdef0123"},
	}}
	m.endpoints["c2"] = []*Endpoint{{
		ContainerID: "c2", NetworkID: "netB", IP: net.ParseIP("172.20.0.2"), Names: []string{"web"},
	}}

	if ip, ok := m.lookup("netA", "web."); !ok || ip.String() != "172.19.0.2" {
		t.Errorf("lookup web on netA = %v,%v; want 172.19.0.2", ip, ok)
	}
	if ip, ok := m.lookup("netA", "c1abcdef0123"); !ok || ip.String() != "172.19.0.2" {
		t.Errorf("lookup by short id on netA = %v,%v", ip, ok)
	}
	// Same name on a different network resolves to that network's container.
	if ip, ok := m.lookup("netB", "web"); !ok || ip.String() != "172.20.0.2" {
		t.Errorf("lookup web on netB = %v,%v; want 172.20.0.2", ip, ok)
	}
	// Unknown name does not resolve.
	if _, ok := m.lookup("netA", "missing"); ok {
		t.Errorf("unexpected resolution for missing name")
	}
}

func TestSanitizeNames(t *testing.T) {
	got := sanitizeNames([]string{"/Web", "web", "  ", "C1", "c1"})
	want := []string{"web", "c1"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("name[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
