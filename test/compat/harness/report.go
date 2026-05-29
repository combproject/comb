package harness

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"sync"
)

// Status is the measured conformance status of a single behavior.
type Status string

const (
	// StatusPass means the behavior matches the Docker contract.
	StatusPass Status = "pass"
	// StatusPartial means the behavior is partially conformant (documented divergence).
	StatusPartial Status = "partial"
	// StatusFail means the behavior is non-conformant or not implemented.
	StatusFail Status = "fail"
	// StatusEnv means an environment/setup error (backend unavailable). It is
	// reported but EXCLUDED from the regression gate (FR-012).
	StatusEnv Status = "env"
)

// severity orders statuses from best to worst for "max severity" aggregation.
func (s Status) severity() int {
	switch s {
	case StatusPass:
		return 0
	case StatusEnv:
		return 1
	case StatusPartial:
		return 2
	case StatusFail:
		return 3
	default:
		return 4
	}
}

// BehaviorResult is one observable Docker API behavior under test and its
// measured outcome. See data-model.md §2.
type BehaviorResult struct {
	ID        string   `json:"id"`
	Area      string   `json:"area"`
	Operation string   `json:"operation"`
	Maps      []string `json:"maps"`
	Expected  Status   `json:"expected"`
	Observed  Status   `json:"observed"`
	Detail    string   `json:"detail,omitempty"`
}

// CatalogueEntry is the expected status for an endpoint/behavior, seeded from
// docs/COMPATIBILITY.md (research.md R5).
type CatalogueEntry struct {
	Area      string `json:"area"`
	Operation string `json:"operation"`
	Expected  Status `json:"expected"`
	Note      string `json:"note,omitempty"`
}

// ConformanceReport is the aggregate result of one suite run.
type ConformanceReport struct {
	APIVersion  string                      `json:"apiVersion"`
	Mode        string                      `json:"mode"`
	GeneratedAt string                      `json:"generatedAt"`
	Areas       map[string][]BehaviorResult `json:"areas"`
	Totals      map[Status]int              `json:"totals"`
}

// Recorder collects BehaviorResults from concurrent tests and builds a report.
type Recorder struct {
	mu      sync.Mutex
	results []BehaviorResult
	mode    string
	now     func() string
}

// NewRecorder returns an empty recorder. The clock is injectable for
// deterministic output (NFR-003); the default emits a fixed timestamp so report
// bytes are reproducible across runs.
func NewRecorder() *Recorder {
	return &Recorder{
		mode: "mock",
		now:  func() string { return "1970-01-01T00:00:00Z" },
	}
}

// SetMode records the fixture mode used for the run ("mock" or "live").
func (r *Recorder) SetMode(mode string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mode = mode
}

// SetClock overrides the timestamp source (used by tests for the live clock).
func (r *Recorder) SetClock(now func() string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.now = now
}

// Add records a behavior result.
func (r *Recorder) Add(res BehaviorResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, res)
}

// Report builds the aggregate ConformanceReport (deterministic ordering).
func (r *Recorder) Report() ConformanceReport {
	r.mu.Lock()
	defer r.mu.Unlock()

	rep := ConformanceReport{
		APIVersion:  apiVersion,
		Mode:        r.mode,
		GeneratedAt: r.now(),
		Areas:       map[string][]BehaviorResult{},
		Totals:      map[Status]int{StatusPass: 0, StatusPartial: 0, StatusFail: 0, StatusEnv: 0},
	}
	for _, res := range r.results {
		rep.Areas[res.Area] = append(rep.Areas[res.Area], res)
		rep.Totals[res.Observed]++
	}
	for area := range rep.Areas {
		sort.Slice(rep.Areas[area], func(i, j int) bool {
			return rep.Areas[area][i].ID < rep.Areas[area][j].ID
		})
	}
	return rep
}

// WriteJSON emits the report as indented JSON.
func (rep ConformanceReport) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

// WriteMarkdown emits a human-readable per-area table with a totals footer.
func (rep ConformanceReport) WriteMarkdown(w io.Writer) error {
	areas := make([]string, 0, len(rep.Areas))
	for a := range rep.Areas {
		areas = append(areas, a)
	}
	sort.Strings(areas)

	if _, err := fmt.Fprintf(w, "# Conformance Report\n\n- API version: `%s`\n- Mode: `%s`\n- Generated: `%s`\n\n",
		rep.APIVersion, rep.Mode, rep.GeneratedAt); err != nil {
		return err
	}
	for _, area := range areas {
		if _, err := fmt.Fprintf(w, "## %s\n\n| Behavior | Operation | Expected | Observed | Detail |\n|---|---|---|---|---|\n", area); err != nil {
			return err
		}
		for _, b := range rep.Areas[area] {
			if _, err := fmt.Fprintf(w, "| `%s` | %s | %s | %s | %s |\n",
				b.ID, b.Operation, b.Expected, b.Observed, b.Detail); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "## Totals\n\n| pass | partial | fail | env |\n|---|---|---|---|\n| %d | %d | %d | %d |\n",
		rep.Totals[StatusPass], rep.Totals[StatusPartial], rep.Totals[StatusFail], rep.Totals[StatusEnv])
	return err
}
