package compat_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/combproject/comb/test/compat/harness"
)

// rec is the shared recorder all conformance tests register results with.
var rec = harness.NewRecorder()

// TestMain runs the suite and, when CONFORMANCE_REPORT_DIR is set, writes
// report.json + report.md aggregating every recorded BehaviorResult (FR-004,
// NFR-002). It does not change the pass/fail outcome of `go test`.
func TestMain(m *testing.M) {
	if harness.LiveConfigured() {
		rec.SetMode("live")
	}
	code := m.Run()

	if dir := os.Getenv("CONFORMANCE_REPORT_DIR"); dir != "" {
		if err := writeReports(dir); err != nil {
			fmt.Fprintf(os.Stderr, "conformance: failed to write report: %v\n", err)
		}
	}
	os.Exit(code)
}

func writeReports(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	report := rec.Report()

	jf, err := os.Create(dir + "/report.json")
	if err != nil {
		return err
	}
	defer jf.Close()
	if err := report.WriteJSON(jf); err != nil {
		return err
	}

	mf, err := os.Create(dir + "/report.md")
	if err != nil {
		return err
	}
	defer mf.Close()
	return report.WriteMarkdown(mf)
}
