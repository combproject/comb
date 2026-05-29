# Implementation Plan: Docker API Conformance & Integration Test Pass

**Branch**: `001-docker-api-conformance` | **Date**: 2026-05-29 | **Spec**: [spec.md](./spec.md)
**Input**: `/specs/001-docker-api-conformance/spec.md`

> Note: the SpecForge `plan-template.md` shipped with this repo targets a FastAPI/Python stack. comb's real stack is **Go 1.26 · containerd · BuildKit · Hive · Docker Engine API v1.41** (per `.specforge.yaml`, `constitution.md`, `architectural-decisions.md`). This plan follows the template's section structure but uses the project's actual stack and layout.

## Summary

Teams that already rely on Docker tooling can point their existing tools at comb and have them work without changes — the same commands, scripts, and compose files behave identically. This feature delivers that confidence by (1) verifying the core API is wire-compatible with the Docker Engine API and (2) standing up an automated, repeatable conformance suite that classifies every behavior area as pass/partial/fail, blocks regressions in CI, and keeps the published compatibility documentation honest.

## Technical Context

- **Language**: Go 1.26 (`go 1.26.2`, module `github.com/combproject/comb`)
- **External contract**: Docker Engine API `v1.41` (min `1.24`) — `pkg/version` (`APIVersion=1.41`, `MinAPIVersion=1.24`)
- **HTTP layer**: `go-chi/chi v5` router (`internal/api/router.go`), middleware `StripVersionPrefix`, `APIVersion`, `Logging`; error envelope `{"message": ...}` (`internal/api/handlers/handler.go`)
- **Runtime boundary**: `runtime.Runtime` interface (`internal/runtime`) over containerd; handlers translate HTTP ↔ runtime only
- **Streaming**: `pkg/hijack` (HTTP/101 upgrade), `pkg/streamio` (multiplexed stdout/stderr), SSE for `/events`
- **Test framework**: Go `testing` (table-driven); existing API-layer tests in `test/integration/api_test.go` use `httptest` + `events.Bus`; integration build tag `-tags integration` (`make test-integration`)
- **Conformance client**: official Docker Go SDK / Engine API types (`github.com/docker/docker/client`, `.../api/types`) as the assertion client — see `research.md` (test-only dependency, justified)
- **Report/gate**: `go test -json` → categorized report (markdown + JSON); baseline file enforces no regression
- **Decisions** (`architectural-decisions.md`): caching in-memory (under test, not added); no MQ; event streaming YES (SSE, under test); background jobs reconciler (under test); auth NONE today

## Constitution Check

Mapped against `constitution.md` (v2.0.0). This feature is itself the embodiment of Principle II + Principle VII, so most gates are directly satisfied.

- [x] **API versioning and compatibility policy defined** — Principle II: target `v1.41`, min `1.24`; versioned/unversioned equivalence asserted (FR-002). No breaking change introduced.
- [x] **Endpoint contracts and error schema defined** — Docker `{"message": ...}` envelope; per-endpoint contract checks in `contracts/` + `test/compat/` (FR-001, FR-003).
- [x] **AuthN/AuthZ mapped** — Auth is a no-op today (by design, matches Docker local socket); conformance harness uses no credentials (NFR-006). No auth change in scope.
- [x] **Timeouts/retries documented** — harness uses `context.Context` with deadlines for all daemon calls (Principle IV); flaky-case quarantine policy defined (FR-011).
- [x] **Migration/rollback** — N/A: no persisted-state or wire-format change. Adds tests + docs only.
- [x] **SLOs/telemetry** — conformance report is the telemetry artifact (NFR-002); CI gate has a time budget (NFR-004).
- [x] **Test strategy includes unit/integration/contract/E2E** — Tier 1 contract tests (gating), Tier 2 upstream/E2E integration (nightly); see "Implementation Phases".

**Non-Negotiable Testing Gates** (constitution): endpoint-level positive + negative (validation/not-found/conflict/dependency-failure) coverage is the core deliverable here; determinism (fixed clocks, isolated temp dirs/sockets, mock runtime) is enforced (NFR-003); flaky tests are release blockers with a quarantine policy (FR-011).

**Result**: PASS — no violations, no unjustified deviations, no `[NEEDS CLARIFICATION]` remaining (the one open decision from the spec checklist — authoritative suite choice — is resolved in `research.md`).

## Project Structure

Conformance code lives under the existing `test/` tree and a small reusable harness package; **no production code under `internal/`/`pkg/` changes** as part of this feature (production fixes to close gaps are tracked by the roadmap, not this conformance feature).

```text
test/
  compat/                      # Tier 1 — per-endpoint Docker API contract tests (gating)
    harness/                   # shared conformance harness (report model, daemon fixture, SDK client)
      report.go                # ConformanceReport / BehaviorResult model + JSON+markdown emit
      daemon.go                # spins httptest server (mock runtime) or dials a real DOCKER_HOST
      assert.go                # wire-compat assertions (status, envelope, struct decode via Docker types)
      catalogue.go             # maps domain areas/endpoints → expected status (pass/partial/fail)
    system_test.go             # _ping, version, info, system/df, events
    containers_test.go         # lifecycle, logs, exec, attach, archive, runtime-option effects
    images_test.go             # pull/list/inspect/tag/rm/prune/load/save, search/commit (partial)
    networks_test.go           # list/create/inspect/rm (in-memory), connect/disconnect (stub)
    volumes_test.go            # create/list/inspect/rm, named-volume mount effect (fail until impl)
    build_test.go              # build happy path, build prune (stub)
    version_negotiation_test.go
  integration/                 # existing httptest API tests (kept)
    api_test.go
  conformance/                 # Tier 2 — upstream/Moby subset against real combd (nightly, -tags conformance)
    README.md                  # how to run, scope, DOCKER_HOST setup
    baseline.json              # recorded pass/partial/fail baseline (regression gate input)
  cluster/                     # (existing, empty) reserved for Hive conformance

hack/
  conformance.sh               # entrypoint: run Tier 1, emit report, diff against baseline

docs/
  COMPATIBILITY.md             # kept in sync with measured report (FR-007)
```

Naming/justification (NFR-005): one `*_test.go` file per Docker domain area mirrors `internal/api/handlers/*.go`, so a changed endpoint maps directly to its conformance check.

## API and Data Plan

This feature adds **no new endpoints** and changes **no wire formats**. The "API plan" is the conformance contract over the *existing* Docker Engine API surface (`internal/api/router.go`).

- **Behavior catalogue**: every route in `router.go` is catalogued with an expected status drawn from `docs/COMPATIBILITY.md` + the Docker v1.41 spec (pass / partial / fail). The catalogue is the source of truth the suite asserts against and the baseline reconciles with.
- **Error schema**: assert Docker's `{"message": string}` envelope and HTTP status for not-found (404), validation (400), conflict (409), not-implemented (501), and dependency-failure (containerd down) per the constitution's endpoint-level gate.
- **Authorization matrix**: none (no auth today); harness sends no credentials (NFR-006).
- **Failure modes**: harness distinguishes (a) environment/setup failure (no containerd / daemon unreachable) from (b) genuine conformance failure (FR-012); only (b) fails the gate.
- **Data**: see `data-model.md` — the only "data" is the in-memory/serialized **ConformanceReport** (no DB, no migration).

## Implementation Phases

### Phase 0 - Discovery → `research.md`
- [x] Resolve authoritative-suite decision (Tier 1 in-repo contract tests gate; Tier 2 Moby subset nightly).
- [x] Choose conformance client (official Docker Go SDK / Engine API types) and justify the test-only dependency.
- [x] Decide report format (`go test -json` → JSON + markdown) and regression-baseline mechanism.
- [x] Identify which areas are expected pass vs. partial vs. fail (seeded from `COMPATIBILITY.md`).

### Phase 1 - Design → `data-model.md`, `contracts/`, `quickstart.md`
- [x] Define `ConformanceReport` / `BehaviorResult` / `Catalogue` model and JSON schema (`data-model.md`).
- [x] Define the conformance harness interface contract and the Docker error/version contract (`contracts/`).
- [x] Write `quickstart.md`: how to run Tier 1 locally, Tier 2 nightly, and read the report.

### Phase 2 - Build (deferred to `/specforge.tasks` → implementation)
- [ ] Implement `test/compat/harness` (report model, daemon fixture, SDK assertions, catalogue).
- [ ] Implement per-area contract tests (system, containers, images, networks, volumes, build, exec/attach, version negotiation).
- [ ] Implement `hack/conformance.sh` + baseline diff; wire the gate into CI.
- [ ] Add Tier 2 `test/conformance` scaffold (Moby subset, `-tags conformance`) — non-gating initially.

### Phase 3 - Verify and Rollout (deferred)
- [ ] Run Tier 1 gate in CI; record baseline; confirm regression blocking.
- [ ] Reconcile `docs/COMPATIBILITY.md` with the measured report (FR-007).
- [ ] Schedule nightly Tier 2; triage/quarantine flaky upstream cases per policy (FR-011).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Moby integration suite is heavy/flaky and needs full containerd | CI instability | Keep it Tier 2 / nightly / non-gating; gate on deterministic in-repo Tier 1 |
| Adding `github.com/docker/docker` as a dep increases graph | Build weight | Test-only import; already present indirectly via buildkit; strongest wire-compat guarantee (see research) |
| Catalogue drifts from real behavior | False confidence | Baseline diff fails on drift; `COMPATIBILITY.md` reconciliation is a gate (FR-007) |
| Known gaps (networking, named volumes, restart policy) look like failures | Noise | Catalogue marks them expected `partial`/`fail`; only *regressions vs. baseline* break the build |
```
