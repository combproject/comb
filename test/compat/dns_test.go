package compat_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/combproject/comb/test/compat/harness"
)

// TestEmbeddedDNS verifies that a container on a user-defined network can reach
// a sibling by its container name via the embedded resolver (feature 009,
// FR-009-001/FR-009-002). The client exits 0 only if it resolves "web" and
// fetches its payload.
func TestEmbeddedDNS(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "networks", "embedded DNS discovery", "FR-009-001", "FR-009-002")

	if !d.IsLive() {
		b.Env("requires a live daemon (containerd + netlink/iptables)")
		return
	}

	netName := fmt.Sprintf("dnsnet%d", time.Now().UnixNano()%100000)
	netID := createNetwork(t, d, netName)
	defer func() { d.Do(t, http.MethodDelete, "/networks/"+netID, nil).Body.Close() }()

	const payload = "comb-dns-ok"
	server := fmt.Sprintf("while true; do echo -e 'HTTP/1.1 200 OK\\r\\nContent-Length: %d\\r\\n\\r\\n%s' | nc -l -p 80; done",
		len(payload), payload)

	webID := createNamedOnly(t, d, "web", map[string]any{
		"Image":        netTestImage,
		"Cmd":          []string{"sh", "-c", server},
		"HostConfig":   map[string]any{"NetworkMode": netName},
		"ExposedPorts": map[string]any{"80/tcp": map[string]any{}},
	})
	defer removeContainer(t, d, webID)
	startContainer(t, d, webID)

	// Client resolves "web" by name and fetches its payload, retrying until the
	// server is up. Exit 0 = name resolved + connected + payload matched.
	clientCmd := fmt.Sprintf("for i in $(seq 1 20); do wget -q -T 2 -O - http://web/ 2>/dev/null | grep -q %s && exit 0; sleep 0.5; done; exit 17", payload)
	clientID, code := createAndRun(t, d, map[string]any{
		"Image":      netTestImage,
		"Cmd":        []string{"sh", "-c", clientCmd},
		"HostConfig": map[string]any{"NetworkMode": netName},
	})
	defer removeContainer(t, d, clientID)

	if code != 0 {
		b.Fail(fmt.Sprintf("client exit = %d (want 0); DNS name resolution failed", code))
		t.Errorf("embedded DNS failed: client exit = %d", code)
		return
	}
	b.Pass("container resolved sibling by name via embedded DNS")
}

// createNamedOnly creates a container with the given name (no start, no wait).
func createNamedOnly(t *testing.T, d *harness.Daemon, name string, body map[string]any) string {
	t.Helper()
	resp := d.Do(t, http.MethodPost, "/containers/create?name="+name, body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create %s status = %d, want 201", name, resp.StatusCode)
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := jsonDecode(resp, &created); err != nil || created.ID == "" {
		t.Fatalf("decode create response: %v", err)
	}
	return created.ID
}
