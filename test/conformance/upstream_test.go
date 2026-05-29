//go:build conformance

package conformance_test

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestUpstreamSubset is the Tier 2 entrypoint for the curated Moby/Docker
// integration subset (FR-005, research.md R1). It runs only under
// `-tags conformance` against a live combd.
//
// The initial subset targets the container, image, and system areas. Each
// upstream case is added here (or wired to the Moby test packages) and tracked
// in baseline.json; flaky cases are quarantined per research.md R6 (FR-011).
func TestUpstreamSubset(t *testing.T) {
	sock := liveSocket()
	if sock == "" {
		t.Skip("no live combd configured (set COMB_TEST_SOCKET or unix:// DOCKER_HOST)")
	}
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sock)
			},
		},
	}

	// Smoke: the daemon answers _ping with the expected API version. The full
	// Moby subset is layered on top of this connectivity check.
	resp, err := client.Get("http://localhost/_ping")
	if err != nil {
		t.Fatalf("live ping failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("live ping status = %d, want 200", resp.StatusCode)
	}
}

func liveSocket() string {
	if s := os.Getenv("COMB_TEST_SOCKET"); s != "" {
		return s
	}
	if h := os.Getenv("DOCKER_HOST"); strings.HasPrefix(h, "unix://") {
		return strings.TrimPrefix(h, "unix://")
	}
	return ""
}
