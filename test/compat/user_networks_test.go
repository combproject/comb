package compat_test

import (
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/combproject/comb/test/compat/harness"
)

// TestListNetworksDefaults verifies the predefined networks (bridge/host/none)
// are always reported by GET /networks (feature 008, FR-008-001).
func TestListNetworksDefaults(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "networks", "GET /networks", "FR-008-001")

	resp := d.Do(t, http.MethodGet, "/networks", nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b.Fail(fmt.Sprintf("status = %d, want 200", resp.StatusCode))
		t.Fatalf("list networks status %d", resp.StatusCode)
	}
	var nets []struct {
		Name   string `json:"Name"`
		Driver string `json:"Driver"`
	}
	if err := jsonDecode(resp, &nets); err != nil {
		b.Fail("decode error")
		t.Fatalf("decode: %v", err)
	}
	want := map[string]bool{"bridge": false, "host": false, "none": false}
	for _, n := range nets {
		if _, ok := want[n.Name]; ok {
			want[n.Name] = true
		}
	}
	for name, ok := range want {
		if !ok {
			b.Fail(fmt.Sprintf("predefined network %q missing", name))
			t.Fatalf("missing network %q", name)
		}
	}
	b.Pass("bridge/host/none present")
}

// TestUserDefinedNetwork exercises the full lifecycle of a user-defined bridge
// network: create, attach a container via NetworkMode, verify the container's
// IP lands in the network's subnet and is listed by inspect, then disconnect
// (feature 008, FR-008-002..005).
func TestUserDefinedNetwork(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "networks", "POST /networks/create", "FR-008-002", "FR-008-003")

	if !d.IsLive() {
		b.Env("requires a live daemon (containerd + netlink/iptables)")
		return
	}

	netName := fmt.Sprintf("combnet%d", time.Now().UnixNano()%100000)
	netID := createNetwork(t, d, netName)
	defer func() { d.Do(t, http.MethodDelete, "/networks/"+netID, nil).Body.Close() }()

	subnet := networkSubnet(t, d, netID)
	if subnet == "" {
		b.Fail("created network has no subnet")
		t.Fatalf("no subnet for %s", netName)
	}
	_, ipnet, err := net.ParseCIDR(subnet)
	if err != nil {
		b.Fail("invalid subnet " + subnet)
		t.Fatalf("parse subnet: %v", err)
	}

	id := createOnly(t, d, map[string]any{
		"Image":      netTestImage,
		"Cmd":        []string{"sleep", "15"},
		"HostConfig": map[string]any{"NetworkMode": netName},
	})
	defer removeContainer(t, d, id)
	startContainer(t, d, id)

	ip := inspectIPAddress(t, d, id)
	if ip == "" || !ipnet.Contains(net.ParseIP(ip)) {
		b.Fail(fmt.Sprintf("container IP %q not in user subnet %s", ip, subnet))
		t.Fatalf("ip %q not in %s", ip, subnet)
	}

	// The network inspect should now list the attached container.
	if !networkHasContainer(t, d, netID, id) {
		b.Fail("network inspect does not list attached container")
		t.Fatalf("container %s not listed in network %s", id, netName)
	}
	b.Pass(fmt.Sprintf("container attached to %s with IP %s", netName, ip))

	// Disconnecting a running container from the network must succeed.
	disc := harness.Check(rec, "networks", "POST /networks/{id}/connect", "FR-008-004", "FR-008-005")
	resp := d.Do(t, http.MethodPost, "/networks/"+netID+"/disconnect",
		map[string]any{"Container": id, "Force": true})
	code := resp.StatusCode
	resp.Body.Close()
	if code != http.StatusNoContent && code != http.StatusOK {
		disc.Fail(fmt.Sprintf("disconnect status = %d", code))
		t.Fatalf("disconnect status %d", code)
	}
	disc.Pass("disconnect succeeded")
}

// --- helpers ---

func createNetwork(t *testing.T, d *harness.Daemon, name string) string {
	t.Helper()
	resp := d.Do(t, http.MethodPost, "/networks/create", map[string]any{
		"Name":   name,
		"Driver": "bridge",
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create network status = %d, want 201", resp.StatusCode)
	}
	var out struct {
		ID string `json:"Id"`
	}
	if err := jsonDecode(resp, &out); err != nil || out.ID == "" {
		t.Fatalf("decode create network: %v", err)
	}
	return out.ID
}

func networkSubnet(t *testing.T, d *harness.Daemon, id string) string {
	t.Helper()
	resp := d.Do(t, http.MethodGet, "/networks/"+id, nil)
	defer resp.Body.Close()
	var detail struct {
		IPAM struct {
			Config []struct {
				Subnet string `json:"Subnet"`
			} `json:"Config"`
		} `json:"IPAM"`
	}
	if err := jsonDecode(resp, &detail); err != nil {
		t.Fatalf("decode network inspect: %v", err)
	}
	if len(detail.IPAM.Config) == 0 {
		return ""
	}
	return detail.IPAM.Config[0].Subnet
}

func networkHasContainer(t *testing.T, d *harness.Daemon, id, containerID string) bool {
	t.Helper()
	resp := d.Do(t, http.MethodGet, "/networks/"+id, nil)
	defer resp.Body.Close()
	var detail struct {
		Containers map[string]struct {
			IPv4Address string `json:"IPv4Address"`
		} `json:"Containers"`
	}
	if err := jsonDecode(resp, &detail); err != nil {
		t.Fatalf("decode network inspect: %v", err)
	}
	for cid := range detail.Containers {
		if cid == containerID || (len(containerID) >= 12 && len(cid) >= 12 && cid[:12] == containerID[:12]) {
			return true
		}
	}
	return false
}
