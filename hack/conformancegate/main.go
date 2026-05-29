// Command conformancegate compares a conformance report against the accepted
// baseline and fails (exit 1) on any regression in a previously-passing
// behavior. Known gaps catalogued as fail/partial stay green; "env" results are
// ignored (FR-006, FR-011, FR-012). See specs/001-docker-api-conformance.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
)

type report struct {
	Areas map[string][]struct {
		ID       string `json:"id"`
		Observed string `json:"observed"`
	} `json:"areas"`
}

type baseline struct {
	Behaviors  map[string]string `json:"behaviors"`
	Quarantine []string          `json:"quarantine"`
}

func main() {
	reportPath := flag.String("report", "report.json", "path to report.json")
	baselinePath := flag.String("baseline", "test/conformance/baseline.json", "path to baseline.json")
	flag.Parse()

	var rep report
	if err := readJSON(*reportPath, &rep); err != nil {
		fmt.Fprintf(os.Stderr, "gate: %v\n", err)
		os.Exit(2)
	}
	var base baseline
	if err := readJSON(*baselinePath, &base); err != nil {
		fmt.Fprintf(os.Stderr, "gate: %v\n", err)
		os.Exit(2)
	}

	quarantined := map[string]bool{}
	for _, q := range base.Quarantine {
		quarantined[q] = true
	}

	observed := map[string]string{}
	for _, behaviors := range rep.Areas {
		for _, b := range behaviors {
			observed[b.ID] = b.Observed
		}
	}

	var regressions, improvements, newBehaviors []string
	for id, obs := range observed {
		if quarantined[id] || obs == "env" {
			continue
		}
		want, known := base.Behaviors[id]
		if !known {
			if obs != "pass" {
				newBehaviors = append(newBehaviors, fmt.Sprintf("%s (observed %s)", id, obs))
			}
			continue
		}
		if want == "pass" && (obs == "partial" || obs == "fail") {
			regressions = append(regressions, fmt.Sprintf("%s: baseline=pass observed=%s", id, obs))
		}
		if (want == "fail" || want == "partial") && obs == "pass" {
			improvements = append(improvements, fmt.Sprintf("%s: baseline=%s observed=pass", id, want))
		}
	}
	sort.Strings(regressions)
	sort.Strings(improvements)
	sort.Strings(newBehaviors)

	for _, i := range improvements {
		fmt.Printf("IMPROVEMENT %s — update baseline.json to lock it in\n", i)
	}
	for _, n := range newBehaviors {
		fmt.Printf("NEW (uncatalogued, non-pass) %s — add to baseline.json\n", n)
	}
	if len(regressions) > 0 {
		fmt.Println("GATE: FAIL — conformance regressions detected:")
		for _, r := range regressions {
			fmt.Printf("  - %s\n", r)
		}
		os.Exit(1)
	}
	fmt.Println("GATE: OK (no regression vs baseline)")
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}
