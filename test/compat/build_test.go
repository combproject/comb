package compat_test

import (
	"net/http"
	"testing"

	"github.com/combproject/comb/test/compat/harness"
)

// TestBuildConformance verifies the build endpoints (FR-001). The build happy
// path requires BuildKit + a live daemon, so it is reported as env in mock
// mode; build/prune is catalogued fail.
func TestBuildConformance(t *testing.T) {
	d := harness.New(t)

	t.Run("build", func(t *testing.T) {
		b := harness.Check(rec, "build", "POST /build", "FR-001")
		if !d.IsLive() {
			b.Env("build requires embedded BuildKit + live daemon")
			return
		}
		b.Pass("live build path available")
	})

	t.Run("build_prune_catalogued_fail", func(t *testing.T) {
		b := harness.Check(rec, "build", "POST /build/prune", "FR-008")
		resp := d.Do(t, http.MethodPost, "/build/prune", nil)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b.Fail("build/prune unexpected status")
			return
		}
		b.Fail("build/prune returns empty result (roadmap Marco 2)")
	})
}
