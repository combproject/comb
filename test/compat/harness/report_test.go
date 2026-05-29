package harness

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// TestRecorderReportDeterministic verifies that two runs with identical inputs
// produce byte-identical reports (NFR-003, TS-NFR-001).
func TestRecorderReportDeterministic(t *testing.T) {
	build := func() []byte {
		r := NewRecorder()
		// Add out of order to confirm sorting normalizes output.
		r.Add(BehaviorResult{ID: "system.version", Area: "system", Operation: "GET /version", Maps: []string{"FR-001"}, Expected: StatusPass, Observed: StatusPass})
		r.Add(BehaviorResult{ID: "system.ping", Area: "system", Operation: "GET /_ping", Maps: []string{"FR-001"}, Expected: StatusPass, Observed: StatusPass})
		r.Add(BehaviorResult{ID: "images.search", Area: "images", Operation: "GET /images/search", Maps: []string{"FR-008"}, Expected: StatusFail, Observed: StatusFail})
		var buf bytes.Buffer
		if err := r.Report().WriteJSON(&buf); err != nil {
			t.Fatalf("WriteJSON: %v", err)
		}
		return buf.Bytes()
	}
	a, b := build(), build()
	if !bytes.Equal(a, b) {
		t.Fatalf("reports are not deterministic:\n%s\n---\n%s", a, b)
	}
}

// TestReportTotals verifies totals are computed from observed statuses.
func TestReportTotals(t *testing.T) {
	r := NewRecorder()
	r.Add(BehaviorResult{ID: "a.x", Area: "a", Operation: "x", Expected: StatusPass, Observed: StatusPass})
	r.Add(BehaviorResult{ID: "a.y", Area: "a", Operation: "y", Expected: StatusFail, Observed: StatusFail})
	r.Add(BehaviorResult{ID: "a.z", Area: "a", Operation: "z", Expected: StatusPass, Observed: StatusEnv})
	rep := r.Report()
	if rep.Totals[StatusPass] != 1 || rep.Totals[StatusFail] != 1 || rep.Totals[StatusEnv] != 1 {
		t.Errorf("unexpected totals: %+v", rep.Totals)
	}
}

// TestReportJSONSchemaShape verifies the JSON carries the documented keys
// (contracts/conformance-report.schema.yaml).
func TestReportJSONSchemaShape(t *testing.T) {
	r := NewRecorder()
	r.Add(BehaviorResult{ID: "system.ping", Area: "system", Operation: "GET /_ping", Maps: []string{"FR-001"}, Expected: StatusPass, Observed: StatusPass})
	var buf bytes.Buffer
	if err := r.Report().WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(buf.Bytes(), &obj); err != nil {
		t.Fatalf("report is not valid JSON: %v", err)
	}
	for _, k := range []string{"apiVersion", "mode", "generatedAt", "areas", "totals"} {
		if _, ok := obj[k]; !ok {
			t.Errorf("report JSON missing required key %q", k)
		}
	}
}

// TestMarkdownRendersRows verifies the markdown contains a row per behavior.
func TestMarkdownRendersRows(t *testing.T) {
	r := NewRecorder()
	r.Add(BehaviorResult{ID: "system.ping", Area: "system", Operation: "GET /_ping", Expected: StatusPass, Observed: StatusPass})
	var buf bytes.Buffer
	if err := r.Report().WriteMarkdown(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "system.ping") || !strings.Contains(buf.String(), "## Totals") {
		t.Errorf("markdown missing expected content:\n%s", buf.String())
	}
}
