package compat_test

import (
	"testing"

	"github.com/combproject/comb/test/compat/harness"
)

// TestCatalogueIsConsistent asserts every catalogue entry has a valid expected
// status and a non-empty area/operation (T008 acceptance). It guards against
// drift between the catalogue and the documented compatibility surface.
func TestCatalogueIsConsistent(t *testing.T) {
	valid := map[harness.Status]bool{
		harness.StatusPass:    true,
		harness.StatusPartial: true,
		harness.StatusFail:    true,
	}
	seen := map[string]bool{}
	for _, e := range harness.Catalogue() {
		if e.Area == "" || e.Operation == "" {
			t.Errorf("catalogue entry has empty area/operation: %+v", e)
		}
		if !valid[e.Expected] {
			t.Errorf("catalogue entry %s/%s has invalid expected status %q", e.Area, e.Operation, e.Expected)
		}
		key := e.Area + "|" + e.Operation
		if seen[key] {
			t.Errorf("duplicate catalogue entry: %s", key)
		}
		seen[key] = true
	}
	if len(seen) == 0 {
		t.Fatal("catalogue is empty")
	}
}
