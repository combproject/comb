//go:build conformance

package conformance_test

import (
	"os"
	"os/exec"
	"testing"
)

// TestComposeUpDown brings a small multi-service stack (supported runtime
// features only) up and down via the standard `docker compose` tool against a
// live combd (FR-001, TS-US03-001, SC-005).
//
// Tier 2: runs only under `-tags conformance` against a real daemon. Requires
// DOCKER_HOST pointing at combd and the `docker compose` plugin installed.
func TestComposeUpDown(t *testing.T) {
	if os.Getenv("DOCKER_HOST") == "" {
		t.Skip("DOCKER_HOST not set; Tier 2 compose smoke requires a live combd")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker CLI not available")
	}

	const file = "fixtures/compose.smoke.yaml"
	up := exec.Command("docker", "compose", "-f", file, "-p", "comb-conformance", "up", "-d")
	up.Stdout, up.Stderr = os.Stdout, os.Stderr
	if err := up.Run(); err != nil {
		t.Fatalf("compose up failed: %v", err)
	}

	t.Cleanup(func() {
		down := exec.Command("docker", "compose", "-f", file, "-p", "comb-conformance", "down", "-v")
		down.Stdout, down.Stderr = os.Stdout, os.Stderr
		_ = down.Run()
	})

	ps := exec.Command("docker", "compose", "-f", file, "-p", "comb-conformance", "ps", "-q")
	out, err := ps.Output()
	if err != nil {
		t.Fatalf("compose ps failed: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("expected at least one running service after compose up")
	}
}
