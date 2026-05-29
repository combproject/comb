# Phase 0 Research: Docker API Conformance & Integration Test Pass

**Feature**: `001-docker-api-conformance`
**Input**: `spec.md`, `constitution.md`, `architectural-decisions.md`, `docs/{API,COMPATIBILITY,ROADMAP}.md`

This document resolves the open decisions needed before design. The spec carried **0** `[NEEDS CLARIFICATION]` markers; the one open item flagged in `checklists/requirements.md` (authoritative conformance suite) is resolved here (R1).

---

## R1 — Authoritative conformance suite (resolves FR-011)

- **Decision**: **Two-tier** strategy.
  - **Tier 1 — in-repo per-endpoint contract tests (GATING, per-PR).** Deterministic Go tests under `test/compat/` that exercise the daemon's HTTP surface and assert Docker wire compatibility.
  - **Tier 2 — upstream Moby integration subset (NIGHTLY, non-gating initially).** A curated subset of the Moby/Docker integration tests run against a real `combd` via `DOCKER_HOST`, under `-tags conformance`, in `test/conformance/`.
- **Rationale**: The user asked for "passing in all integration tests for docker or other compatible test suite." The full Moby suite is large, slow, and requires a complete real runtime (containerd, networking) — unsuitable as a per-PR merge gate and prone to flakiness. In-repo contract tests are fast, deterministic, isolatable (mock runtime), and map 1:1 to endpoints, satisfying the constitution's per-endpoint and determinism gates. The Moby subset provides the "real client, real suite" external validation the user wants, but as a nightly signal that is promoted to gating area-by-area as it stabilizes.
- **Alternatives considered**:
  - *Only the Moby suite as the gate*: rejected — too slow/flaky for per-PR; needs full runtime in CI; failures hard to attribute.
  - *Only hand-written raw-HTTP golden tests*: rejected as sole approach — does not prove the **official client** accepts responses; weaker compatibility guarantee.
  - *`docker compose` against real apps as the gate*: kept as an E2E smoke (Story 3), not the primary gate — environment-heavy and coarse-grained.

## R2 — Conformance assertion client

- **Decision**: Use the **official Docker Go SDK and Engine API types** — `github.com/docker/docker/client` and `github.com/docker/docker/api/types` — as the Tier 1 assertion client, complemented by **golden JSON** for byte-level envelope checks where the SDK is too lenient.
- **Rationale**: The strongest possible compatibility statement is "the canonical Docker client decodes our responses without error." Decoding into Docker's own structs catches field-name/shape drift that a hand-rolled struct would miss. `moby/*` and `docker/go-units` are already in the module graph (indirect, via BuildKit/containerd), so the marginal cost is low.
- **Constitution compliance** (no deps without justification): this is a **test-only** dependency added with explicit justification here in the plan, as the constitution requires. Run `go mod tidy` after first import; keep it out of any non-test build.
- **Alternatives considered**:
  - *Raw `net/http` + golden files only*: lower compatibility guarantee; rejected as primary, retained as a complement.
  - *Containerd/nerdctl test utils*: not aligned with the Docker Engine API contract surface.

## R3 — Daemon-under-test fixture

- **Decision**: Tier 1 supports **two modes** behind one harness:
  - **Mock-runtime mode (default, gating)**: spin the real `internal/api` server via `httptest` with a fake `runtime.Runtime` (extends the pattern already in `test/integration/api_test.go`). Deterministic, no containerd, runs everywhere.
  - **Live-daemon mode (opt-in)**: if `DOCKER_HOST`/`COMB_TEST_SOCKET` is set, dial a running `combd` for behaviors that require a real runtime (actual container start, exec I/O, port effects).
- **Rationale**: Maximizes coverage that can run in plain `go test ./...` while still allowing high-fidelity runtime checks. Directly satisfies FR-012 (distinguish environment failure from conformance failure): backend-dependent checks **skip with a clear "environment" status** when no live daemon is present, instead of failing.
- **Alternatives considered**: Testcontainers-style spin-up of a full daemon per test — too heavy for the per-PR gate; reserved for Tier 2.

## R4 — Report format & regression gate

- **Decision**: Drive Tier 1 with `go test -json`; a small reporter in `test/compat/harness` aggregates results into a **`ConformanceReport`** emitted as both **JSON** (machine, attachable to releases) and **Markdown** (human). Regression gating uses a checked-in **`baseline.json`**: `hack/conformance.sh` diffs the current report against the baseline and **fails only when an area regresses** (pass→partial/fail) — known gaps stay green.
- **Rationale**: `go test -json` is native, deterministic, and CI-friendly (NFR-002, NFR-004). A baseline diff lets the gate enforce "no regression" without requiring 100% pass on day one (the project is ~70% per `COMPATIBILITY.md`).
- **Alternatives considered**: third-party conformance frameworks (e.g. Sonobuoy-style) — overkill for an HTTP API; custom is lighter and self-contained.

## R5 — Behavior catalogue seed (expected pass/partial/fail)

- **Decision**: Seed the catalogue directly from `docs/COMPATIBILITY.md` + `docs/API.md`, classifying each `router.go` route. Summary of expected status at baseline:

| Area | Expected | Notes (from COMPATIBILITY.md) |
|---|---|---|
| `_ping`, `version`, `info`, `events` | pass | core system endpoints solid |
| `system/df` | fail (stub) | placeholders empty |
| containers create/start/stop/kill/restart/rm/rename/pause/unpause/wait/resize | pass | via containerd |
| containers inspect/list/stats/changes/archive(cp) | pass / partial | stats+cp solid; changes partial |
| containers logs/attach/exec | partial | follow by polling; no attach WS |
| `attach/ws` | fail (501) | not implemented |
| top | partial | returns init PID only |
| commit, export | fail | fake digest / 501 |
| runtime options: `-p`, `--restart`, `--network`, dns/tmpfs/sysctls | fail | parsed, **not applied** |
| named volume mount (`-v name:/p`) | fail | only binds work |
| images pull/push/list/inspect/history/tag/rm/prune/load/save | pass | via containerd |
| images search, distribution inspect | fail | empty results |
| build | pass | BuildKit embedded |
| build prune | fail | empty result |
| networks list/create/inspect/rm | partial | in-memory, no real effect |
| networks connect/disconnect | fail | no-ops |
| volumes create/list/inspect/rm | partial | dir created; in-memory state |
| swarm/services/nodes/tasks | partial | Raft+scheduler exist; many stubs |
| services update/logs, secrets, configs | fail | not found / stubs |
| plugins | fail | empty |
| auth/TLS | n/a (out of scope) | Marco 3 roadmap |

- **Rationale**: Anchors the baseline to documented reality so the first gate run is green and only true regressions break the build. Each row becomes one or more `BehaviorResult`s.
- **Cross-reference**: gap-closure work (making `fail`→`pass`) is **roadmap** (`docs/ROADMAP.md` Marcos 1–4), tracked separately from this conformance feature.

## R6 — Flaky-case quarantine policy (resolves FR-011 operational half)

- **Decision**: A flaky Tier 2 case is moved to a `quarantine` list (annotated in `test/conformance/baseline.json`) within 24h with an owner and a tracking note; it is excluded from the gate but **still reported**. Critical-path flakes (core lifecycle) block merge and may not be quarantined. Mirrors the constitution's flaky-test rule.
- **Rationale**: Keeps the gate trustworthy without letting upstream flakiness stall delivery.

---

## Open questions for `/specforge.tasks`

- Exact subset of Moby integration tests for Tier 2 (start with `container`, `image`, `system` packages) — to be enumerated as tasks.
- CI provider wiring (GitHub Actions per `.specforge/templates/devops/github-actions-ci.yml`) — add a `conformance` job.

**Status**: All decisions required for Phase 1 design are resolved. No blocking unknowns remain.
