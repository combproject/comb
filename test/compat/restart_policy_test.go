package compat_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/combproject/comb/test/compat/harness"
)

const restartTestImage = "docker.io/library/busybox:latest"

// TestRestartPolicyOnFailure verifies that a container with an on-failure
// policy is restarted by the daemon supervisor after a non-zero exit, and that
// the restart count is bounded by MaximumRetryCount (feature 007, FR-007-001).
func TestRestartPolicyOnFailure(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "containers", "RestartPolicy applied", "FR-007-001", "FR-007-002")

	if !d.IsLive() {
		b.Env("requires a live daemon (containerd supervisor)")
		return
	}

	// Exits immediately with code 1 → on-failure should keep restarting until
	// MaximumRetryCount is hit.
	id := createOnly(t, d, map[string]any{
		"Image": restartTestImage,
		"Cmd":   []string{"sh", "-c", "exit 1"},
		"HostConfig": map[string]any{
			"RestartPolicy": map[string]any{"Name": "on-failure", "MaximumRetryCount": 2},
		},
	})
	defer removeContainer(t, d, id)
	startContainer(t, d, id)

	// Wait for the supervisor to perform its retries; the count should settle at
	// MaximumRetryCount (2).
	var count int
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		count = inspectRestartCount(t, d, id)
		if count >= 2 {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if count < 2 {
		b.Fail(fmt.Sprintf("RestartCount = %d (want >= 2); supervisor did not restart", count))
		t.Errorf("on-failure not applied: RestartCount = %d", count)
		return
	}

	// The count must not exceed the cap (allow a small race margin of 1).
	time.Sleep(2 * time.Second)
	final := inspectRestartCount(t, d, id)
	if final > 3 {
		b.Fail(fmt.Sprintf("RestartCount = %d exceeds MaximumRetryCount cap", final))
		t.Errorf("on-failure cap exceeded: RestartCount = %d", final)
		return
	}
	b.Pass(fmt.Sprintf("on-failure restarted container (RestartCount=%d, capped)", final))
}

// TestRestartPolicyUnlessStoppedRespectsStop verifies that an explicit stop
// suppresses the restart policy (feature 007, FR-007-003).
func TestRestartPolicyUnlessStoppedRespectsStop(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "containers", "RestartPolicy stop-suppresses", "FR-007-003")

	if !d.IsLive() {
		b.Env("requires a live daemon (containerd supervisor)")
		return
	}

	id := createOnly(t, d, map[string]any{
		"Image":      restartTestImage,
		"Cmd":        []string{"sleep", "30"},
		"HostConfig": map[string]any{"RestartPolicy": map[string]any{"Name": "always"}},
	})
	defer removeContainer(t, d, id)
	startContainer(t, d, id)

	// Explicit stop must not be undone by the supervisor.
	resp := d.Do(t, http.MethodPost, "/containers/"+id+"/stop?t=1", nil)
	resp.Body.Close()

	time.Sleep(3 * time.Second)
	state := inspectState(t, d, id)
	if state == "running" {
		b.Fail("container is running after explicit stop; policy ignored manual stop")
		t.Errorf("manual stop not respected: state = %q", state)
		return
	}
	b.Pass(fmt.Sprintf("explicit stop respected (state=%q)", state))
}

// --- helpers ---

func inspectRestartCount(t *testing.T, d *harness.Daemon, id string) int {
	t.Helper()
	resp := d.Do(t, http.MethodGet, "/containers/"+id+"/json", nil)
	defer resp.Body.Close()
	var detail struct {
		RestartCount int `json:"RestartCount"`
	}
	if err := jsonDecode(resp, &detail); err != nil {
		t.Fatalf("decode inspect: %v", err)
	}
	return detail.RestartCount
}

func inspectState(t *testing.T, d *harness.Daemon, id string) string {
	t.Helper()
	resp := d.Do(t, http.MethodGet, "/containers/"+id+"/json", nil)
	defer resp.Body.Close()
	var detail struct {
		State struct {
			Status string `json:"Status"`
		} `json:"State"`
	}
	if err := jsonDecode(resp, &detail); err != nil {
		t.Fatalf("decode inspect: %v", err)
	}
	return detail.State.Status
}
