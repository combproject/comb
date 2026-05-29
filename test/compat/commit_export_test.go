package compat_test

import (
	"archive/tar"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/combproject/comb/test/compat/harness"
)

// TestCommitContainer verifies that POST /commit produces a real image whose
// filesystem includes the changes made inside the source container (feature
// 005). Verification: a marker written into the source container's rootfs is
// readable from a container started off the committed image (exit-code probe).
func TestCommitContainer(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "images", "POST /commit", "FR-005-001", "FR-005-002")

	if !d.IsLive() {
		b.Env("requires a live daemon (containerd)")
		return
	}

	const marker = "combCOMMIT42"
	srcID, code := createAndRun(t, d, map[string]any{
		"Image": volTestImage,
		"Cmd":   []string{"sh", "-c", "echo " + marker + " > /committed.txt"},
	})
	defer removeContainer(t, d, srcID)
	if code != 0 {
		b.Fail(fmt.Sprintf("source container exited %d (expected 0)", code))
		t.Fatalf("source exit = %d", code)
	}

	repo := fmt.Sprintf("comb-commit-test-%d", time.Now().UnixNano())
	const tag = "snap"
	resp := d.Do(t, http.MethodPost, "/commit?container="+srcID+"&repo="+repo+"&tag="+tag, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b.Fail(fmt.Sprintf("commit status = %d (want 201)", resp.StatusCode))
		t.Fatalf("commit status = %d", resp.StatusCode)
	}
	var committed struct {
		ID string `json:"Id"`
	}
	if err := jsonDecode(resp, &committed); err != nil || !strings.HasPrefix(committed.ID, "sha256:") {
		b.Fail(fmt.Sprintf("commit returned id %q (want sha256:...)", committed.ID))
		t.Fatalf("decode commit response: %v (id=%q)", err, committed.ID)
	}

	newID, ncode := createAndRun(t, d, map[string]any{
		"Image": repo + ":" + tag,
		"Cmd":   []string{"sh", "-c", "grep -q " + marker + " /committed.txt && exit 42 || exit 13"},
	})
	defer removeContainer(t, d, newID)
	if ncode != 42 {
		b.Fail(fmt.Sprintf("container from committed image exit = %d (want 42)", ncode))
		t.Errorf("committed image missing container changes: exit = %d", ncode)
		return
	}
	b.Pass("committed image carries container filesystem changes")
}

// TestExportContainer verifies that GET /containers/{id}/export streams a tar
// archive of the container rootfs containing changes made inside it (feature
// 005).
func TestExportContainer(t *testing.T) {
	d := harness.New(t)
	b := harness.Check(rec, "containers", "GET /containers/{id}/export", "FR-005-003")

	if !d.IsLive() {
		b.Env("requires a live daemon (containerd)")
		return
	}

	const fname = "exported_marker.txt"
	id, code := createAndRun(t, d, map[string]any{
		"Image": volTestImage,
		"Cmd":   []string{"sh", "-c", "echo hi > /" + fname},
	})
	defer removeContainer(t, d, id)
	if code != 0 {
		b.Fail(fmt.Sprintf("source container exited %d (expected 0)", code))
		t.Fatalf("source exit = %d", code)
	}

	resp := d.Do(t, http.MethodGet, "/containers/"+id+"/export", nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b.Fail(fmt.Sprintf("export status = %d (want 200)", resp.StatusCode))
		t.Fatalf("export status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/x-tar" {
		b.Fail(fmt.Sprintf("export content-type = %q (want application/x-tar)", ct))
		t.Fatalf("content-type = %q", ct)
	}

	tr := tar.NewReader(resp.Body)
	found := false
	entries := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			b.Fail(fmt.Sprintf("read tar: %v", err))
			t.Fatalf("read tar: %v", err)
		}
		entries++
		name := strings.TrimPrefix(hdr.Name, "./")
		if name == fname {
			found = true
		}
	}
	if entries == 0 {
		b.Fail("export tar was empty")
		t.Fatalf("export tar was empty")
	}
	if !found {
		b.Fail(fmt.Sprintf("export tar missing %q (%d entries)", fname, entries))
		t.Errorf("export tar missing %q", fname)
		return
	}
	b.Pass(fmt.Sprintf("export tar contains rootfs changes (%d entries)", entries))
}
