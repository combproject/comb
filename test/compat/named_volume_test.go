package compat_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/combproject/comb/test/compat/harness"
)

const volTestImage = "docker.io/library/busybox:latest"

// TestNamedVolumeMount verifies that a named volume mounted into a container is
// actually applied: data written by one container is readable by a second
// container mounting the same volume (feature 002, FR-002/FR-003).
//
// Verification uses exit codes via /wait (log capture is a separate gap): the
// reader exits 42 only if it can read the marker the writer left on the shared
// volume.
func TestNamedVolumeMount(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "containers", "named volume mount applied", "FR-008", "FR-009", "TS-EC-003")

	if !d.IsLive() {
		b.Env("requires a live daemon (containerd)")
		return
	}

	vol := fmt.Sprintf("conf-vol-%d", time.Now().UnixNano())
	const marker = "combPERSIST42"
	mounts := []map[string]any{{"Type": "volume", "Source": vol, "Target": "/data"}}

	writerID, writerCode := createAndRun(t, d, map[string]any{
		"Image":      volTestImage,
		"Cmd":        []string{"sh", "-c", "echo " + marker + " > /data/marker"},
		"HostConfig": map[string]any{"Mounts": mounts},
	})
	defer removeContainer(t, d, writerID)
	if writerCode != 0 {
		b.Fail(fmt.Sprintf("writer container exited %d (expected 0)", writerCode))
		t.Fatalf("writer exit = %d", writerCode)
	}

	readerID, readerCode := createAndRun(t, d, map[string]any{
		"Image":      volTestImage,
		"Cmd":        []string{"sh", "-c", "grep -q " + marker + " /data/marker && exit 42 || exit 13"},
		"HostConfig": map[string]any{"Mounts": mounts},
	})
	defer removeContainer(t, d, readerID)

	if readerCode != 42 {
		b.Fail(fmt.Sprintf("reader exit = %d (want 42); named volume not shared", readerCode))
		t.Errorf("named volume not applied: reader exit = %d", readerCode)
		return
	}
	b.Pass("named volume shared across containers (data persisted via exit-code probe)")
}

// createAndRun creates a container, starts it, waits for exit, and returns the
// container id and its exit code.
func createAndRun(t *testing.T, d *harness.Daemon, body map[string]any) (string, int) {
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

	start := d.Do(t, http.MethodPost, "/containers/"+created.ID+"/start", nil)
	start.Body.Close()
	if start.StatusCode != http.StatusNoContent && start.StatusCode != http.StatusOK {
		t.Fatalf("start status = %d", start.StatusCode)
	}

	wait := d.Do(t, http.MethodPost, "/containers/"+created.ID+"/wait", nil)
	defer wait.Body.Close()
	var res struct {
		StatusCode int `json:"StatusCode"`
	}
	if err := jsonDecode(wait, &res); err != nil {
		t.Fatalf("decode wait response: %v", err)
	}
	return created.ID, res.StatusCode
}

func removeContainer(t *testing.T, d *harness.Daemon, id string) {
	t.Helper()
	resp := d.Do(t, http.MethodDelete, "/containers/"+id+"?force=1", nil)
	resp.Body.Close()
}
