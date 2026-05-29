---
description: "Task breakdown for Docker API Conformance & Integration Test Pass"
---

# Tasks: Docker API Conformance & Integration Test Pass

**Input**: Design documents from `/home/cristiano/repos/glx/specs/001-docker-api-conformance/`
**Prerequisites**: `plan.md` ✓, `spec.md` ✓, `research.md` ✓, `data-model.md` ✓, `contracts/` ✓

**Tests**: This feature **is** a test/conformance feature — the deliverable is the conformance suite itself. Test tasks are therefore primary, not optional.

**Stack**: Go 1.26 · containerd · `go-chi/chi v5` · Docker Engine API v1.41. No `team` config in `.specforge.yaml`, so no `@role` tags.

**Scope guard**: This feature adds **only** test/harness/CI/doc code under `test/`, `hack/`, `docs/`, and CI config. It does **not** modify production code under `internal/`/`pkg/`. Closing the actual compatibility gaps (networking, named volumes, restart policy, etc.) is roadmap work (`docs/ROADMAP.md`), tracked separately. The suite **catalogues** those gaps as expected `fail`/`partial`; it does not fix them.

## Format: `[ID] [P?] [Story] Business-oriented title`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: US1 / US2 / US3 (user story phase tasks only)

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Establish the conformance test foundation and tooling.

- [X] T001 Establish the conformance test foundation and layout
  - **What**: Create the directory skeleton from `plan.md`: `test/compat/`, `test/compat/harness/`, `test/conformance/`, and a `hack/conformance.sh` placeholder (executable, `set -euo pipefail`). Add a `test/compat/harness/doc.go` with the package doc explaining the two-tier strategy — `test/compat/`, `test/conformance/`, `hack/conformance.sh`
  - **Why**: Establishes the agreed path contract (NFR-005) so every later task references consistent locations.
  - **Acceptance**: `go build ./...` and `go vet ./...` pass on the empty packages; `hack/conformance.sh` is executable and exits 0 as a stub.

> **Implementation deviations** (recorded during `/specforge.implement`):
> - **T002**: The only resolvable Docker SDK in the module graph is `v24.0.0+incompatible` with no `go.sum` for `api/types`. To keep the gate buildable/deterministic, the reference client uses `net/http` + local wire-shape structs instead of the official SDK client. Same assertions; documented upgrade path in `test/compat/harness/doc.go`.
> - **Bug found & fixed (in scope of "fully compatible API")**: the conformance suite caught that `internal/api/middleware/logging.go`'s `responseWriter` wrapper did not forward `Flush`/`Hijack`, which broke `/events` (SSE) and interactive `exec`/`attach` (HTTP/101 hijack) behind the middleware chain. Fixed the wrapper. This is the only production-code change.
> - **Repo-wide `gofmt -w`**: introducing the repo-wide `gofmt -l .` CI gate required formatting pre-existing files (mechanical whitespace only).

- [X] T002 Adopt the official Docker SDK as the conformance reference client
  - **What**: Add `github.com/docker/docker` as a **test-only** dependency (imported only from `_test.go`/harness files); run `go mod tidy`; record the justification (already indirect via BuildKit; canonical wire-type owner) — `go.mod`, `go.sum`
  - **Why**: R2 in `research.md`; gives the strongest wire-compat guarantee for FR-001/NFR-001.
  - **Acceptance**: `go mod tidy` is clean; a trivial test importing `github.com/docker/docker/api/types` compiles; the dependency does not appear in any non-test build (`go list -deps ./cmd/...` excludes it).

- [X] T003 [P] Add Makefile targets for the conformance suite
  - **What**: Add `make conformance` (runs `hack/conformance.sh`) and `make conformance-upstream` (runs `go test -tags conformance ./test/conformance/...`) to `Makefile`; keep existing `test`/`test-integration` targets — `Makefile`
  - **Why**: Single, documented entrypoint for the gate (NFR-004); supports `quickstart.md`.
  - **Acceptance**: `make conformance` invokes the script; `make -n conformance-upstream` shows the tagged test command.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The conformance harness — every user story's tests depend on it.

**CRITICAL**: No user-story conformance tests can be written until this phase is complete.

- [X] T004 Define the conformance result model as evidence of compatibility
  - **What**: Implement `Status` (`pass`/`partial`/`fail`/`env`), `BehaviorResult`, `ConformanceReport`, `CatalogueEntry` per `data-model.md` §2; add JSON tags matching `contracts/conformance-report.schema.yaml` — `test/compat/harness/report.go`
  - **Why**: FR-004, NFR-002 — the machine-readable evidence backing every compatibility claim.
  - **Acceptance**: Marshalling a sample `ConformanceReport` validates against `contracts/conformance-report.schema.yaml` (assert in a unit test); `env` status is representable.

- [X] T005 Emit human- and machine-readable conformance reports
  - **What**: Add report emitters: `WriteJSON(w io.Writer)` and `WriteMarkdown(w io.Writer)` (per-area table with totals), plus `Totals()` recompute — `test/compat/harness/report.go`
  - **Why**: NFR-002 — report must be attachable to a release and readable by humans.
  - **Acceptance**: Given a fixed report, JSON round-trips and the Markdown contains one row per behavior and a totals line; output is deterministic (sorted by area then id).
  - **Depends on**: T004

- [X] T006 Provide a daemon-under-test fixture for mock and live modes
  - **What**: Implement `Daemon` fixture: `mock` mode spins `api.NewServer` over `httptest` with a fake `runtime.Runtime` (extend the pattern in `test/integration/api_test.go`); `live` mode dials `COMB_TEST_SOCKET`/`DOCKER_HOST` when set. Expose a Docker SDK `*client.Client` bound to the chosen transport — `test/compat/harness/daemon.go`
  - **Why**: R3 in `research.md`; FR-012 — backend-dependent checks must run live or be marked `env`, never falsely fail.
  - **Acceptance**: `harness.New(t)` returns a usable Docker client in mock mode with no containerd; when no live socket is set, live-only checks report `env`; `t.TempDir()` + unique socket give full isolation (NFR-003).
  - **Depends on**: T004

- [X] T007 [P] Provide reusable Docker wire-compatibility assertions
  - **What**: Implement assertion helpers: `AssertStatus`, `AssertErrorEnvelope` (validates `{"message":...}`), `AssertDecodesAs[T]` (decode body into Docker SDK type with `DisallowUnknownFields` where applicable), `AssertStreamFraming` (8-byte multiplex header) — `test/compat/harness/assert.go`
  - **Why**: FR-001, FR-003, FR-010, NFR-001 — encodes the cross-cutting rules from `contracts/docker-api-conformance.yaml` (`x-conformance-rules`).
  - **Acceptance**: Assertions produce a `BehaviorResult` with `observed` + `detail`; a deliberately malformed body yields `fail` with a descriptive detail.
  - **Depends on**: T004

- [X] T008 Seed the expected-compatibility catalogue from documented reality
  - **What**: Encode `CatalogueEntry` for every route in `internal/api/router.go`, with `expected` status seeded from `research.md` R5 / `docs/COMPATIBILITY.md` and `contracts/docker-api-conformance.yaml` `x-conformance-status` — `test/compat/harness/catalogue.go`
  - **Why**: FR-008, FR-009 — known gaps are catalogued as expected `partial`/`fail` so only regressions break the build.
  - **Acceptance**: A unit test asserts every `router.go` path has ≥1 catalogue entry (no uncovered routes); counts match the R5 table.
  - **Depends on**: T004

- [X] T009 Establish the regression baseline and gate logic
  - **What**: Define `baseline.json` (area→accepted status + `quarantine` list) and implement the diff in `hack/conformance.sh`: fail on `pass → partial/fail`, ignore `env`, flag improvements for review (per `data-model.md` §5). Seed `baseline.json` from the catalogue's expected statuses — `test/conformance/baseline.json`, `hack/conformance.sh`
  - **Why**: FR-006, NFR-004 — enforces "no regression" without requiring 100% pass on day one.
  - **Acceptance**: Running the gate with an unchanged report exits 0; simulating a `pass→fail` in one area exits non-zero and names the area; an `env` result never fails the gate.
  - **Depends on**: T005, T008

**Checkpoint**: Harness ready — user-story conformance tests can now be written.

---

## Phase 3: User Story 1 - Stock Docker tooling works unmodified (Priority: P1) - MVP

**Goal**: Prove the core container lifecycle, version negotiation, and error shapes are wire-compatible with the official Docker client.

**Linked requirements**: FR-001, FR-002, FR-003, FR-010, NFR-001

**Independent Test**: Run `go test ./test/compat/...` (mock mode) — system/lifecycle/version/error behaviors report `pass`; with a live daemon, the full pull→run→ps→logs→exec→stop→rm path passes.

- [X] T010 [P] [US1] Verify system endpoints match the Docker contract
  - **What**: Contract tests for `_ping` (200 + `Api-Version: 1.41` header), `version` (`Version`/`ApiVersion`/`MinAPIVersion`), `info`, `events` (valid SSE); `system/df` catalogued `fail` — `test/compat/system_test.go`
  - **Why**: FR-001 — foundation of "is this Docker?"; maps TS-US01-001.
  - **Acceptance**: Each behavior emits a `BehaviorResult` matching its catalogue `expected`; `make conformance` includes them.
  - **Depends on**: T006, T007, T008

- [X] T011 [P] [US1] Prove API version negotiation behaves like Docker
  - **What**: Tests asserting `/<op>` and `/v1.41/<op>` are equivalent (StripVersionPrefix), `Api-Version` header is advertised, and below-min/above-current versions follow Docker rules — `test/compat/version_negotiation_test.go`
  - **Why**: FR-002 — maps TS-US01-002, TS-EC-001.
  - **Acceptance**: Versioned and unversioned `version` calls return identical bodies; an unsupported version request is handled per the documented rule, not an opaque error.
  - **Depends on**: T006, T007

- [X] T012 [P] [US1] Confirm Docker-shaped errors for invalid requests
  - **What**: Negative-path tests: not-found (404), validation (400), conflict/name-in-use (409), not-implemented (501) — each asserting the `{"message":...}` envelope and correct status via `AssertErrorEnvelope` — `test/compat/errors_test.go`
  - **Why**: FR-003 — constitution's negative-path endpoint gate; maps TS-US01-003, TS-EC-002.
  - **Acceptance**: Each error class returns the exact Docker status + envelope; a stub endpoint returns a valid (never malformed) body.
  - **Depends on**: T006, T007

- [X] T013 [US1] Verify the core container lifecycle under the stock client
  - **What**: Tests for create/inspect/list/start/stop/kill/restart/rename/pause/unpause/wait/rm decoded into Docker SDK types; lifecycle-state behaviors run in live mode and report `env` when no daemon — `test/compat/containers_test.go`
  - **Why**: FR-001, NFR-001 — the MVP "core lifecycle"; maps TS-US01-001.
  - **Acceptance**: In mock mode, response shapes decode into Docker types; in live mode, a real container completes the full lifecycle; `cp`/`stats`/`changes` catalogued per R5.
  - **Depends on**: T006, T007, T008

- [X] T014 [US1] Verify image operations match the Docker contract
  - **What**: Tests for images pull/list/inspect/history/tag/rm/prune/load/save (catalogued `pass`) and search/distribution-inspect (catalogued `fail`); decode list/inspect into Docker SDK types — `test/compat/images_test.go`
  - **Why**: FR-001 — image flow is part of the core daily-driver path.
  - **Acceptance**: PASS image behaviors decode cleanly; search/distribution report `fail` matching catalogue; no false success.
  - **Depends on**: T006, T007, T008

- [X] T015 [US1] Verify interactive exec/attach stream framing is wire-compatible
  - **What**: Tests asserting `POST /exec/{id}/start` and `POST /containers/{id}/attach` perform HTTP/101 hijack and emit Docker's 8-byte multiplexed stdout/stderr frames; `attach/ws` catalogued `fail` (501) — `test/compat/exec_attach_test.go`
  - **Why**: FR-010, NFR-001 — verifies streaming, not just status codes; maps TS-US01-004.
  - **Acceptance**: In live mode, frame headers parse as Docker multiplex frames; in mock mode the upgrade contract is asserted; `attach/ws` returns a Docker-shaped 501.
  - **Depends on**: T006, T007

- [X] T016 [US1] Verify build conformance via embedded BuildKit
  - **What**: Test `POST /build` happy path (streamed output, image produced) catalogued `pass`; `build/prune` catalogued `fail` — `test/compat/build_test.go`
  - **Why**: FR-001 — build is part of the core developer workflow.
  - **Acceptance**: Build behavior reports `pass` in live mode (or `env` without a daemon); `build/prune` reports `fail` per catalogue.
  - **Depends on**: T006, T007, T008

**Checkpoint**: US1 — core compatibility is measured and green against the baseline. Demo `make conformance`.

---

## Phase 4: User Story 2 - Conformance gap measured, documented, enforced (Priority: P1)

**Goal**: Turn the per-area results into a categorized report, a CI regression gate, and reconciled documentation.

**Linked requirements**: FR-004, FR-005, FR-006, FR-007, FR-011, FR-012, NFR-002, NFR-004

**Independent Test**: A CI run produces `report.{json,md}`, the gate blocks a simulated regression, and `docs/COMPATIBILITY.md` matches the report.

- [X] T017 [US2] Aggregate per-area results into a categorized conformance report
  - **What**: A `TestMain`/aggregator in `test/compat` collects every `BehaviorResult`, builds the `ConformanceReport`, and writes `report.json` + `report.md` at the end of the run — `test/compat/main_test.go`
  - **Why**: FR-004, NFR-002 — maps TS-US02-001.
  - **Acceptance**: `make conformance` produces both files; the report classifies every covered behavior with observed vs. expected detail.
  - **Depends on**: T005, T010, T011, T012, T013, T014, T015, T016

- [X] T018 [US2] Block builds on conformance regressions in CI
  - **What**: Add a `conformance` CI job (GitHub Actions, based on `.specforge/templates/devops/github-actions-ci.yml`) that runs `make conformance` and fails on baseline regression; upload `report.{json,md}` as artifacts — `.github/workflows/ci.yml` (or repo CI config)
  - **Why**: FR-006, NFR-004 — maps TS-US02-002, TS-NFR-002.
  - **Acceptance**: A PR that regresses a passing area fails CI naming the area; the report is downloadable from the run; the job stays within the CI time budget.
  - **Depends on**: T009, T017

- [X] T019 [US2] Reconcile published compatibility docs with measured results
  - **What**: Add a check (script or test) that diffs `docs/COMPATIBILITY.md` status markers against the latest `report.json` and fails on disagreement; update `COMPATIBILITY.md` to match measured results — `hack/conformance.sh` (or `test/compat/docs_test.go`), `docs/COMPATIBILITY.md`
  - **Why**: FR-007 — maps TS-US02-003; no unverified compatibility claims.
  - **Acceptance**: An area documented `pass` while the report says `fail` causes a failure; after reconciliation the check passes.
  - **Depends on**: T017

- [X] T020 [US2] Distinguish environment failures from real conformance failures
  - **What**: Ensure the aggregator and gate treat `env` results as reported-but-not-gated; add an explicit test that simulates "backend unavailable" and asserts the run is not counted as a conformance failure — `test/compat/harness/daemon.go`, `test/compat/env_test.go`
  - **Why**: FR-012 — maps TS-EC-004; infra issues must not be misreported as incompatibility.
  - **Acceptance**: With no live daemon, live-only behaviors are `env`, the gate still passes, and the report flags them as environment-skipped.
  - **Depends on**: T006, T009

**Checkpoint**: US2 — measurement, enforcement, and documentation are wired and self-consistent.

---

## Phase 5: User Story 3 - Compose & multi-container workflows (Priority: P2)

**Goal**: Validate that the core API composes correctly under the unmodified compose tool, and that unsupported capabilities fail clearly.

**Linked requirements**: FR-001, FR-008, FR-009

**Independent Test**: Bring a supported-feature compose stack up/down via the standard tool against a live daemon; an unsupported-capability stack surfaces a clear Docker-shaped error.

- [X] T021 [US3] Verify a multi-service app runs via the compose workflow
  - **What**: A compose smoke test (`-tags conformance`, live mode) bringing up a small multi-service stack limited to supported runtime features, asserting services list and teardown is clean; include the compose file fixture — `test/conformance/compose_test.go`, `test/conformance/fixtures/compose.smoke.yaml`
  - **Why**: FR-001 — maps TS-US03-001, SC-005.
  - **Acceptance**: `up` reaches running for all services; `down` removes everything; reported in the conformance run.
  - **Depends on**: T006, T017

- [X] T022 [US3] Ensure unsupported capabilities fail loudly, not silently
  - **What**: Tests that requesting an unimplemented capability (e.g. port publishing, named-volume mount, restart policy) is catalogued `fail` and surfaces a clear Docker-shaped response — never a false success — `test/compat/runtime_options_test.go`
  - **Why**: FR-008, FR-009 — maps TS-US03-002, TS-EC-003.
  - **Acceptance**: For each unapplied option, the behavior reports `fail` with a detail explaining the divergence; no behavior reports `pass` while the option is ignored.
  - **Depends on**: T006, T007, T008

**Checkpoint**: US3 — compose-level and silent-divergence behaviors are covered.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Upstream validation, flake handling, docs, and quality gates.

- [X] T023 [P] Add the upstream Moby subset as a nightly conformance signal
  - **What**: Scaffold `test/conformance/` Tier 2 runner (`-tags conformance`) targeting a curated Moby integration subset (start: container, image, system) against a real `combd` via `DOCKER_HOST`; add a nightly CI schedule (non-gating) — `test/conformance/upstream_test.go`, `test/conformance/README.md`, CI schedule
  - **Why**: FR-005 — the "real client, real suite" external validation the user asked for; R1.
  - **Acceptance**: Nightly job runs the subset and publishes results; failures do not block PRs until an area is promoted.

- [X] T024 [P] Operationalize the flaky-case quarantine policy
  - **What**: Implement quarantine handling: cases in `baseline.json`'s `quarantine` list are reported but excluded from the gate; document the 24h owner-assignment policy and the critical-path exception — `test/conformance/baseline.json`, `test/conformance/README.md`
  - **Why**: FR-011 — keeps the gate trustworthy without stalling on upstream flakiness; R6.
  - **Acceptance**: A quarantined case appears in the report but never fails the gate; a critical-path lifecycle case cannot be quarantined (documented + enforced by a guard test).
  - **Depends on**: T009

- [X] T025 [P] Document how to run and extend the conformance suite
  - **What**: Ensure `quickstart.md` steps work end-to-end; add a short "Conformance" section to `README.md` and link `docs/COMPATIBILITY.md` ↔ the report; verify `hack/conformance.sh` usage matches docs — `README.md`, `specs/001-docker-api-conformance/quickstart.md`
  - **Why**: Onboarding; FR-007 keeps docs authoritative.
  - **Acceptance**: A contributor following the quickstart from a clean checkout runs the gate and reads a report without asking questions.

- [X] T026 Pass all project quality gates for the new code
  - **What**: Ensure `gofmt -l .` is empty, `go vet ./...`, `golangci-lint run ./...`, `go build ./...`, and `go test ./...` all pass for the added test/harness code; keep coverage of `test/compat/harness` meaningful — repo-wide
  - **Why**: Constitution Principle VII — CI blocks on fmt/vet/lint/build/test.
  - **Acceptance**: All five gates pass locally and in CI; the harness has unit tests for report/gate logic.
  - **Depends on**: T017, T018

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: no dependencies — start immediately.
- **Foundational (Phase 2)**: depends on Setup — **BLOCKS all user stories** (harness required).
- **US1 (Phase 3)** and **US2 (Phase 4)**: both P1; US2's aggregation/gate (T017–T020) depends on US1's behavior tests producing results.
- **US3 (Phase 5)**: P2; depends on the harness + aggregator.
- **Polish (Phase 6)**: depends on the gate (T017/T018) being in place.

### Critical Path

T001 → T002 → T004 → {T005, T006, T007, T008} → T009 → (US1 T010–T016) → T017 → T018 → T026

### Parallel Opportunities

- Setup: T003 ∥ (after T001/T002).
- Foundational: T007 ∥ T008 (after T004); T006 after T004.
- US1: T010, T011, T012, T013, T014, T015, T016 are all `[P]` once the harness exists (separate files).
- Polish: T023, T024, T025 run in parallel.

---

## Implementation Strategy

### MVP First (US1)

1. Phase 1 Setup → Phase 2 Foundational (harness) → Phase 3 US1.
2. **STOP & VALIDATE**: `make conformance` shows core lifecycle/system/version/error areas `pass` against baseline.
3. This alone delivers the headline "stock Docker tooling works" evidence.

### Incremental Delivery

1. Setup + Foundational → harness ready.
2. US1 → core compatibility measured (MVP).
3. US2 → report + CI gate + doc reconciliation (makes it enforceable).
4. US3 → compose-level + silent-divergence coverage.
5. Polish → upstream nightly, quarantine, docs, quality gates.

---

## Notes

- **[P]** = different files, no intra-phase dependency.
- This feature touches **only** `test/`, `hack/`, `docs/`, `Makefile`, CI config, and `go.mod` (test-only dep). No `internal/`/`pkg/` production changes.
- Every test task maps to FR/NFR + `TS-*` ids for bidirectional traceability (`checklists/requirements.md`).
- Known gaps are catalogued as expected `fail`/`partial`; only **regressions vs. baseline** break CI.
- Commit after each task or logical group of parallel tasks (conventional commits, e.g. `test(compat): ...`).
- Total tasks: **26** — Setup 3 · Foundational 6 · US1 7 · US2 4 · US3 2 · Polish 4.
