# Data Model: Docker API Conformance & Integration Test Pass

**Input**: `/specs/001-docker-api-conformance/spec.md`
**Persistence**: NONE (no database, no migration). The only "data" is the in-memory conformance result graph, serialized to JSON/Markdown artifacts and a checked-in baseline file.

> This feature stores no daemon state. There are **no tables, no schema migrations, and no changes to containerd or Raft state.** Per `architectural-decisions.md`, file storage here is limited to test artifacts (`baseline.json`, generated report) under the repo `test/` tree.

## 1. Domain Model

| Entity | Purpose | Owner | Invariants |
|---|---|---|---|
| `BehaviorResult` | One observable Docker API behavior under test (operation + condition) and its measured outcome | `test/compat/harness` | `id` unique; `status ∈ {pass, partial, fail, env}`; maps to ≥1 FR/NFR; carries `expected` and `observed` |
| `ConformanceReport` | Aggregate of all `BehaviorResult`s for one run, grouped by domain area, with totals | `test/compat/harness` | totals == sum of grouped results; has `apiVersion`, `mode`, `generatedAt` |
| `CatalogueEntry` | Expected status for an endpoint/behavior, seeded from `COMPATIBILITY.md` | `test/compat/harness` | every `router.go` route has ≥1 entry; `expected ∈ {pass, partial, fail}` |
| `Baseline` | Last accepted per-area status used for regression gating | `test/conformance` / repo | persisted as `baseline.json`; regression = `pass → (partial|fail)` vs. baseline |

State of a behavior status: `env` (environment/setup error — backend unavailable) is **never** counted as a conformance failure (FR-012); only `fail`/`partial` relative to `expected` and `baseline` affect the gate.

## 2. Type Definitions (Go, test-only)

These live under `test/compat/harness` (illustrative — final names settled in `/specforge.tasks`):

```go
type Status string

const (
    StatusPass    Status = "pass"
    StatusPartial Status = "partial"
    StatusFail    Status = "fail"
    StatusEnv     Status = "env" // environment/setup error, excluded from gate
)

type BehaviorResult struct {
    ID        string   `json:"id"`        // e.g. "containers.create.happy"
    Area      string   `json:"area"`      // e.g. "containers"
    Operation string   `json:"operation"` // e.g. "POST /containers/create"
    Maps      []string `json:"maps"`      // FR/NFR + TS ids, e.g. ["FR-001","TS-US01-001"]
    Expected  Status   `json:"expected"`  // from CatalogueEntry
    Observed  Status   `json:"observed"`  // measured this run
    Detail    string   `json:"detail"`    // observed vs expected explanation
}

type ConformanceReport struct {
    APIVersion  string                    `json:"apiVersion"`  // "1.41"
    Mode        string                    `json:"mode"`        // "mock" | "live"
    GeneratedAt string                    `json:"generatedAt"` // RFC3339 (fixed clock in tests)
    Areas       map[string][]BehaviorResult `json:"areas"`
    Totals      map[Status]int            `json:"totals"`
}

type CatalogueEntry struct {
    Area      string `json:"area"`
    Operation string `json:"operation"`
    Expected  Status `json:"expected"`
    Note      string `json:"note"`
}
```

## 3. Artifacts (file outputs, not DB)

| File | Format | Produced by | Consumed by |
|---|---|---|---|
| `report.json` | JSON `ConformanceReport` | harness reporter | release attach, baseline diff |
| `report.md` | Markdown table per area | harness reporter | humans, PR comment |
| `test/conformance/baseline.json` | JSON area→status + quarantine list | maintainer (reviewed) | `hack/conformance.sh` gate |

## 4. Determinism & Concurrency

- Time-sensitive fields (`generatedAt`, any timestamps in compared payloads) use a **fixed/injected clock** in tests (NFR-003).
- Each test uses an **isolated temp dir and socket** (`t.TempDir()`, unique socket path) — no shared mutable global state.
- Tier 1 tests are independent and may run with `t.Parallel()` where the fixture is per-test; the reporter aggregates via `go test -json` output, not shared in-process state.

## 5. Regression Gate Logic

```text
for each area A:
    cur  = max-severity observed status in current report for A
    base = baseline status for A
    if base == pass and cur in {partial, fail}:   -> REGRESSION (fail the gate)
    if cur env:                                    -> ignore for gate (report only)
    if cur better than base (e.g. fail->pass):     -> allowed; prompt baseline update
```

Promotions (fail/partial → pass) require a reviewed `baseline.json` update so improvements are recorded and locked in (prevents silent re-regression).

## 6. Validation & Compliance

- `Maps` on every `BehaviorResult` MUST reference a real FR/NFR or `TS-*` id (traceability gate; mirrors `checklists/requirements.md`).
- No PII, no secrets, no credentials in any artifact (NFR-006); registry interactions use public/mocked sources only.
- Reports are build artifacts; no retention obligation beyond CI/release attachment.
```
