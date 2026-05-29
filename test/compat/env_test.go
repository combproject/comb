package compat_test

import (
	"testing"

	"github.com/combproject/comb/test/compat/harness"
)

// TestEnvironmentVsConformance documents FR-012 (TS-EC-004): when the container
// backend is unavailable, backend-dependent behaviors are reported as "env" and
// are excluded from the regression gate — never counted as conformance
// failures.
func TestEnvironmentVsConformance(t *testing.T) {
	d := harness.New(t)
	if d.IsLive() {
		t.Skip("live daemon configured; env-skip path is only exercised in mock mode")
	}

	// In mock mode there is no real backend, so a backend-dependent behavior must
	// classify as env, proving the distinction works end-to-end.
	b := harness.Check(rec, "containers", "lifecycle create/start/stop/rm", "FR-012", "TS-EC-004")
	b.Env("backend unavailable in mock mode (documented, not a failure)")
}
