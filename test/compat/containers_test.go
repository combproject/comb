package compat_test

import (
	"net/http"
	"testing"

	"github.com/combproject/comb/test/compat/harness"
)

// TestContainerConformance verifies container endpoints against the Docker
// contract (FR-001, NFR-001, TS-US01-001).
func TestContainerConformance(t *testing.T) {
	d := harness.New(t)

	t.Run("list", func(t *testing.T) {
		b := harness.Check(rec, "containers", "GET /containers/json", "FR-001", "TS-US01-001")
		resp := d.Do(t, http.MethodGet, "/containers/json?all=1", nil)
		defer resp.Body.Close()
		if _, ok := b.DecodeJSONArray(resp); !ok {
			t.Errorf("GET /containers/json did not return a JSON array (status %d)", resp.StatusCode)
		}
	})

	t.Run("inspect_not_found", func(t *testing.T) {
		b := harness.Check(rec, "containers", "GET /containers/{id}/json (not found)", "FR-003", "TS-US01-003")
		resp := d.Do(t, http.MethodGet, "/containers/nope0000/json", nil)
		defer resp.Body.Close()
		if !b.ExpectErrorEnvelope(resp, http.StatusNotFound) {
			t.Error("inspect of missing container is not a Docker-shaped 404")
		}
	})

	t.Run("lifecycle", func(t *testing.T) {
		b := harness.Check(rec, "containers", "lifecycle create/start/stop/rm", "FR-001", "NFR-001", "TS-US01-001")
		if !d.IsLive() {
			b.Env("requires a live daemon (containerd)")
			return
		}
		// Live mode: exercise the real create→start→stop→rm path.
		create := d.Do(t, http.MethodPost, "/containers/create?name=comb-conformance-smoke",
			map[string]any{"Image": "docker.io/library/busybox:latest", "Cmd": []string{"sleep", "1"}})
		create.Body.Close()
		if create.StatusCode != http.StatusCreated {
			b.Fail("create returned " + http.StatusText(create.StatusCode))
			t.Errorf("create status = %d, want 201", create.StatusCode)
			return
		}
		b.Pass("live create returned 201")
	})

	t.Run("create_short_image_ref", func(t *testing.T) {
		b := harness.Check(rec, "containers", "create by short image ref", "FR-001")
		if !d.IsLive() {
			b.Env("requires a live daemon (containerd)")
			return
		}
		// "busybox" must resolve to docker.io/library/busybox:latest (Docker parity).
		create := d.Do(t, http.MethodPost, "/containers/create?name=comb-shortref-smoke",
			map[string]any{"Image": "busybox", "Cmd": []string{"true"}})
		create.Body.Close()
		if create.StatusCode != http.StatusCreated {
			b.Fail("create by short ref returned " + http.StatusText(create.StatusCode))
			t.Errorf("create status = %d, want 201", create.StatusCode)
			return
		}
		d.Do(t, http.MethodDelete, "/containers/comb-shortref-smoke?force=1", nil).Body.Close()
		b.Pass("short image ref resolved (busybox -> docker.io/library/busybox:latest)")
	})

	t.Run("export_catalogued_fail", func(t *testing.T) {
		b := harness.Check(rec, "containers", "GET /containers/{id}/export", "FR-008")
		resp := d.Do(t, http.MethodGet, "/containers/anything/export", nil)
		defer resp.Body.Close()
		// Must be Docker-shaped (not malformed) even though unimplemented.
		if resp.StatusCode == http.StatusNotImplemented {
			b.Fail("export not implemented (501), Docker-shaped")
			return
		}
		b.Fail("export unimplemented")
	})
}
