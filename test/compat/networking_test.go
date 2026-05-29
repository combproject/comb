package compat_test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/combproject/comb/test/compat/harness"
)

const netTestImage = "docker.io/library/busybox:latest"

// TestNetworkModeApplied verifies that a container started with the default
// (bridge) network mode receives a real IP on comb's bridge subnet
// (172.18.0.0/16) reported via inspect (feature 006, FR-006-001/FR-006-003).
func TestNetworkModeApplied(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "containers", "NetworkMode applied", "FR-006-001", "FR-006-003")

	if !d.IsLive() {
		b.Env("requires a live daemon (containerd + netlink/iptables)")
		return
	}

	// Keep the container alive long enough to inspect its network settings.
	id := createOnly(t, d, map[string]any{
		"Image": netTestImage,
		"Cmd":   []string{"sleep", "10"},
	})
	defer removeContainer(t, d, id)
	startContainer(t, d, id)

	ip := inspectIPAddress(t, d, id)
	if ip == "" {
		b.Fail("container has no IPAddress in NetworkSettings")
		t.Fatalf("no IP assigned")
	}
	parsed := net.ParseIP(ip)
	_, subnet, _ := net.ParseCIDR("172.18.0.0/16")
	if parsed == nil || !subnet.Contains(parsed) {
		b.Fail(fmt.Sprintf("IPAddress %q not in bridge subnet 172.18.0.0/16", ip))
		t.Errorf("unexpected IP %q", ip)
		return
	}
	b.Pass(fmt.Sprintf("container attached to bridge with IP %s", ip))
}

// TestPortPublishing verifies that -p host:container makes a container's
// listening port reachable on the host loopback (feature 006, FR-006-002).
func TestPortPublishing(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "containers", "PortBindings applied", "FR-006-002")

	if !d.IsLive() {
		b.Env("requires a live daemon (containerd + netlink/iptables)")
		return
	}

	hostPort := 18080 + int(time.Now().UnixNano()%1000)
	const payload = "comb-net-ok"
	// httpd-less: use nc from busybox to serve a single response on :80.
	script := fmt.Sprintf("while true; do echo -e 'HTTP/1.1 200 OK\\r\\nContent-Length: %d\\r\\n\\r\\n%s' | nc -l -p 80; done",
		len(payload), payload)

	id := createOnly(t, d, map[string]any{
		"Image": netTestImage,
		"Cmd":   []string{"sh", "-c", script},
		"HostConfig": map[string]any{
			"PortBindings": map[string]any{
				"80/tcp": []map[string]string{{"HostPort": fmt.Sprintf("%d", hostPort)}},
			},
		},
		"ExposedPorts": map[string]any{"80/tcp": map[string]any{}},
	})
	defer removeContainer(t, d, id)
	startContainer(t, d, id)

	// Give the container a moment to start listening + rules to apply.
	var lastErr error
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		body, err := httpGet(fmt.Sprintf("http://127.0.0.1:%d/", hostPort))
		if err == nil {
			if body == payload {
				b.Pass(fmt.Sprintf("published port %d reachable; got %q", hostPort, body))
				return
			}
			lastErr = fmt.Errorf("unexpected body %q", body)
		} else {
			lastErr = err
		}
		time.Sleep(400 * time.Millisecond)
	}
	b.Fail(fmt.Sprintf("published port %d not reachable: %v", hostPort, lastErr))
	t.Errorf("port publishing failed: %v", lastErr)
}

// --- helpers ---

func createOnly(t *testing.T, d *harness.Daemon, body map[string]any) string {
	t.Helper()
	resp := d.Do(t, http.MethodPost, "/containers/create", body)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, want 201", resp.StatusCode)
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := jsonDecode(resp, &created); err != nil || created.ID == "" {
		t.Fatalf("decode create response: %v", err)
	}
	return created.ID
}

func startContainer(t *testing.T, d *harness.Daemon, id string) {
	t.Helper()
	resp := d.Do(t, http.MethodPost, "/containers/"+id+"/start", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Fatalf("start status = %d", resp.StatusCode)
	}
}

func inspectIPAddress(t *testing.T, d *harness.Daemon, id string) string {
	t.Helper()
	resp := d.Do(t, http.MethodGet, "/containers/"+id+"/json", nil)
	defer resp.Body.Close()
	var detail struct {
		NetworkSettings struct {
			IPAddress string `json:"IPAddress"`
		} `json:"NetworkSettings"`
	}
	if err := jsonDecode(resp, &detail); err != nil {
		t.Fatalf("decode inspect: %v", err)
	}
	return detail.NetworkSettings.IPAddress
}

func httpGet(url string) (string, error) {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}
