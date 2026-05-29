package compat_test

import (
	"os"
	"strings"
	"testing"
)

// TestCompatibilityDocReconciles guards FR-007 (TS-US02-003): the published
// docs/COMPATIBILITY.md must not claim a known-gap capability as fully working
// (✅). Each known-fail capability line must carry a partial (🟡) or
// stub/absent (⛔) marker, matching the conformance catalogue.
func TestCompatibilityDocReconciles(t *testing.T) {
	data, err := os.ReadFile("../../docs/COMPATIBILITY.md")
	if err != nil {
		t.Fatalf("read COMPATIBILITY.md: %v", err)
	}
	lines := strings.Split(string(data), "\n")

	// Capability substrings that the catalogue marks fail/partial and that MUST
	// NOT be documented as a clean ✅.
	knownGaps := []string{
		"attach via WebSocket",
		"commit",
		"export",
		"search",
		"system/df",
		"port publishing",
		"restart policy",
		"network mode",
		"distribution inspect",
		"build prune",
	}

	for _, gap := range knownGaps {
		found := false
		for _, line := range lines {
			low := strings.ToLower(line)
			if !strings.Contains(low, strings.ToLower(gap)) {
				continue
			}
			found = true
			// The line must reflect a gap, not a clean pass.
			if strings.Contains(line, "✅") && !strings.Contains(line, "🟡") && !strings.Contains(line, "⛔") {
				t.Errorf("COMPATIBILITY.md marks known gap %q as ✅ (must be 🟡/⛔): %s", gap, strings.TrimSpace(line))
			}
		}
		if !found {
			t.Errorf("COMPATIBILITY.md does not document known gap %q (docs out of sync with catalogue)", gap)
		}
	}
}
