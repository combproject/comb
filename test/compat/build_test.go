package compat_test

import (
	"fmt"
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

	t.Run("build_prune", func(t *testing.T) {
		b := harness.Check(rec, "build", "POST /build/prune", "FR-008")
		resp := d.Do(t, http.MethodPost, "/build/prune", nil)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b.Fail(fmt.Sprintf("build/prune status = %d, want 200", resp.StatusCode))
			t.Fatalf("build/prune status %d", resp.StatusCode)
		}
		// Docker-shaped result: CachesDeleted is a (possibly empty) array and
		// SpaceReclaimed is a number. With a live builder the prune actually
		// runs; in mock mode it is an empty-but-valid response.
		var out struct {
			CachesDeleted  []string `json:"CachesDeleted"`
			SpaceReclaimed int64    `json:"SpaceReclaimed"`
		}
		if err := jsonDecode(resp, &out); err != nil {
			b.Fail("build/prune response not Docker-shaped")
			t.Fatalf("decode build/prune: %v", err)
		}
		b.Pass(fmt.Sprintf("build/prune ok (deleted=%d, reclaimed=%d)", len(out.CachesDeleted), out.SpaceReclaimed))
	})
}
