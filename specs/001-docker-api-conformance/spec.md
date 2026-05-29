# Feature Specification: Docker API Conformance & Integration Test Pass

**Feature Branch**: `001-docker-api-conformance`
**Created**: 2026-05-29
**Status**: Draft
**Input**: User description: "we need to make sure that the basic api is fully compatible with the docker apis, also we need to make sure passing in all integration tests for docker or other compatible test suite"

## Business Proposition *(mandatory)*

Teams that already rely on Docker tooling can point their existing tools at comb and have them work without changes — the same commands, scripts, and compose files behave identically. This removes the migration risk of adopting an open alternative: developers keep their muscle memory, CI pipelines keep their automation, and platform teams gain confidence because behavior is continuously verified against the published Docker contract and an automated conformance test suite. The outcome is a daemon that organizations can adopt as a drop-in replacement for everyday container workflows, backed by evidence rather than claims.

## User Scenarios & Testing *(mandatory)*

> **Regra de escrita das User Stories**: descreva a historia em linguagem de negocio, focada em resultado para o usuario e valor para a operacao.
>
> **Regra de aceitacao (Gherkin)**: os cenarios de aceitacao seguem formato Gherkin com comportamentos observaveis.

### User Story 1 - Stock Docker tooling works unmodified against the core API (Priority: P1)

**As a** developer who uses the standard Docker command-line and SDK tools  
**I want** the core daily-driver operations (run, list, inspect, logs, stop, remove, pull, build, exec) to behave exactly as they do with Docker  
**So that** I can switch to comb without changing any of my commands, scripts, or habits

The everyday container lifecycle — starting a container from an image, listing what is running, reading logs, executing a command inside it, and tearing it down — must respond with the same shapes, status codes, and semantics the official tooling expects. If any of these "core" operations diverge, the tool reports an error and the user loses trust immediately, so this is the foundation of the whole effort.

**Why this priority**: This is the minimum viable definition of "Docker-compatible." Without the core lifecycle working under unmodified tooling, no higher-order workflow (compose, CI, orchestration) can function. It delivers the headline value on its own.

**Independent Test**: Point the official Docker client at a running comb daemon and execute the core lifecycle (pull → run → ps → logs → exec → stop → rm, plus build). All commands succeed and return output indistinguishable from Docker for these operations.

**Acceptance Scenarios**:

```gherkin
Scenario: Core container lifecycle succeeds with the stock client
  Given a running comb daemon advertised at the standard daemon endpoint
  And the official Docker client configured to talk to that daemon
  When the user pulls an image, runs a container, lists it, reads its logs, and removes it
  Then every command completes successfully
  And the returned data matches the documented Docker contract for those operations

Scenario: API version handshake matches Docker semantics
  Given a client that negotiates an API version on connect
  When the client requests a supported version and an unversioned path for the same operation
  Then both forms resolve to the same behavior
  And the daemon reports its supported and minimum API versions in the documented way

Scenario: A request that violates a documented rule is rejected the Docker way
  Given a running comb daemon
  When the user issues a request that the Docker contract defines as invalid (e.g. acting on a non-existent container)
  Then the daemon responds with the same status code and error envelope Docker would return
```

---

### User Story 2 - The conformance gap is documented, measured, and enforced (Priority: P1)

**As a** maintainer responsible for compatibility claims  
**I want** an automated conformance suite that tells me exactly which Docker behaviors pass, which are partial, and which are missing  
**So that** every release ships with an honest, evidence-backed statement of what works and regressions are caught before merge

Today the compatibility level is a hand-written estimate. We need a repeatable suite — driven by the official integration tests and/or per-endpoint contract checks — that produces a pass/fail/partial report, is wired into the build so it blocks regressions, and keeps the published compatibility document in sync with reality.

**Why this priority**: Without measurement, "fully compatible" is unverifiable and drifts over time. This story converts a subjective claim into an enforced, reviewable gate and is what the user explicitly asked for ("passing in all integration tests"). It is P1 because it protects every other story from silent regression.

**Independent Test**: Run the conformance suite against a comb daemon in CI; it produces a categorized report (pass / partial / fail per behavior area), the run blocks the pipeline on regressions in already-passing areas, and the published compatibility document reflects the latest results.

**Acceptance Scenarios**:

```gherkin
Scenario: Conformance suite produces a categorized report
  Given the conformance suite is configured to target a comb daemon
  When the suite runs to completion
  Then it emits a report classifying each covered behavior as pass, partial, or fail
  And the report identifies the specific operation and the observed vs. expected behavior

Scenario: Regression in a passing area blocks the build
  Given a behavior area currently marked as passing
  When a change causes that area to start failing the conformance suite
  Then the pipeline fails
  And the failure names the regressed behavior

Scenario: Published compatibility status matches measured results
  Given a completed conformance run
  When a maintainer reviews the published compatibility document
  Then the documented status for each area agrees with the suite's measured result
```

---

### User Story 3 - Compose and multi-container workflows run on the core API (Priority: P2)

**As a** developer who defines applications with multi-container files  
**I want** to bring up, inspect, and tear down a multi-service application using the standard compose tooling  
**So that** my existing application definitions run on comb without edits

Real adoption happens through compose-style workflows that stitch together the core endpoints (create, network attach, volume mount, start, logs, stop, remove). This story validates that the core API is not only individually correct but composes correctly into the workflows tools actually drive.

**Why this priority**: Compose is the most common real-world entry point after single `docker run`. It depends on Story 1's endpoints being correct, so it is P2 — high value but built on the P1 foundation. Note: features still on the roadmap (real networking/port publishing, named-volume mounts) may bound what "full" compose support means for this milestone and are called out as constraints.

**Independent Test**: Take a representative multi-service compose definition limited to currently supported runtime features and bring the stack up, verify services are listed and reachable per their configuration, read aggregated logs, and bring it down — all via the unmodified compose tool.

**Acceptance Scenarios**:

```gherkin
Scenario: A multi-service application starts and stops via compose tooling
  Given a compose definition using only supported runtime capabilities
  And the standard compose tool pointed at a comb daemon
  When the user brings the application up and then down
  Then all declared services start and are listed
  And the application is fully removed on teardown

Scenario: Unsupported runtime capability fails clearly, not silently
  Given a compose definition that requests a capability not yet implemented
  When the user brings the application up
  Then the daemon surfaces a clear, Docker-shaped error for the unsupported capability
  And does not report success while silently ignoring the request
```

---

### Edge Cases

- What happens when a client negotiates an API version **newer** than the daemon supports, or **older** than the documented minimum? The daemon must respond per Docker's version-negotiation rules rather than failing opaquely.
- How does the system handle an endpoint that is currently a stub or partial (e.g. `commit`, `export`, `system/df`, named-volume mounts, port publishing)? It must return a documented, Docker-shaped response (correct error/status) rather than a malformed body or a false success.
- What if a runtime option is accepted by the API but **not actually applied** (today: `--restart`, `-p`, `--network`)? This is a known divergence and must be explicitly classified by the conformance suite as a fail/partial, never silently reported as pass.
- What if the conformance/integration suite cannot reach a real container backend in CI (no containerd)? The suite must distinguish environment/setup failures from genuine conformance failures.
- What if the official upstream integration suite is large or flaky? The feature must define which subset constitutes the conformance gate and how flaky cases are quarantined without weakening the gate.
- How are streaming/hijack operations (interactive `exec`/`attach`, event stream) verified for wire compatibility, not just status codes?

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST expose the core container lifecycle, image, exec, build, and system/event operations with request/response shapes, status codes, and error envelopes that conform to the targeted Docker Engine API contract.
- **FR-002**: The system MUST honor Docker API version negotiation: a supported explicit version prefix and the equivalent unversioned path MUST resolve to identical behavior, and the daemon MUST advertise its current and minimum supported API versions.
- **FR-003**: The system MUST return Docker-shaped error responses (matching status code and error body envelope) for documented failure cases including validation errors, not-found, and conflict (e.g. name in use).
- **FR-004**: There MUST be an automated conformance suite that exercises the API of a running daemon and classifies each covered behavior as pass, partial, or fail, identifying observed vs. expected behavior.
- **FR-005**: The conformance suite MUST be runnable both against the official/upstream integration tests (or a compatible suite) and via per-endpoint contract checks maintained in the repository.
- **FR-006**: The build/CI pipeline MUST run the conformance gate and MUST fail when a behavior area previously classified as passing regresses.
- **FR-007**: The published compatibility documentation MUST be kept in agreement with the latest measured conformance results (no behavior may be documented as passing while the suite reports otherwise).
- **FR-008**: Operations that are intentionally unimplemented or partial MUST return documented, Docker-shaped responses and MUST be explicitly catalogued as partial/fail by the suite, never reported as full pass.
- **FR-009**: Runtime options that are accepted by the API but not yet applied (e.g. port publishing, restart policy, network mode) MUST be explicitly flagged as non-conformant by the suite until implemented.
- **FR-010**: The system MUST verify wire compatibility of streaming behaviors (multiplexed stdout/stderr, HTTP upgrade/hijack for interactive sessions, and the event stream), not only their status codes.
- **FR-011**: The feature MUST define the explicit scope of the conformance gate (which suite/subset is authoritative) and a documented policy for quarantining flaky cases without disabling the gate.
- **FR-012**: The conformance suite MUST distinguish environment/setup failures (e.g. backend unavailable) from genuine conformance failures so that infrastructure issues are not misreported as incompatibility.

### Non-Functional Requirements

- **NFR-001 (Compatibility)**: For every endpoint claimed as "compatible," responses MUST be wire-compatible with the targeted Docker Engine API contract such that unmodified official clients/SDKs accept them without error.
- **NFR-002 (Observability)**: Conformance runs MUST emit a machine- and human-readable report (per-area pass/partial/fail with diagnostics) suitable for attaching to a release.
- **NFR-003 (Reliability/Determinism)**: Conformance tests MUST be deterministic — isolated temp dirs/sockets, fixed clocks where time-sensitive, and fake/mocked backend where a real container backend is unavailable — and MUST not depend on shared mutable global state.
- **NFR-004 (CI Gate)**: The conformance gate MUST complete within the project's CI time budget and MUST block merges on regressions in already-passing areas.
- **NFR-005 (Maintainability)**: Per-endpoint contract checks MUST live under the repository test tree and be organized so a changed endpoint maps clearly to its conformance check.
- **NFR-006 (Security)**: The conformance harness MUST NOT require or embed real registry credentials or secrets; any registry interactions MUST use public or mocked sources.

### Key Entities *(include if feature involves data)*

- **Conformance Behavior**: A single observable Docker API behavior under test (operation + condition), with an expected outcome derived from the Docker contract and a measured status of pass/partial/fail.
- **Conformance Report**: The aggregate result of a suite run — a collection of Conformance Behavior results grouped by domain area (containers, images, build, exec/attach, networking, volumes, system/events, orchestration), with totals and diagnostics.
- **Compatibility Catalogue**: The published mapping of domain areas/endpoints to their current compatibility status, which must reconcile with the latest Conformance Report.
- **Conformance Gate Scope**: The defined authoritative subset of upstream/contract tests that must pass for a release, plus the quarantine list for flaky cases.

## Architectural Considerations *(mandatory)*

### Caching

- **Needed?** NO
- **Justification**: This feature verifies and documents API behavior; it introduces no new hot data path. Existing in-memory metadata behavior is the subject under test, not something this feature adds caching to.
- **What to cache**: N/A
- **Invalidation strategy**: N/A

### Message Queues / Async Processing

- **Needed?** NO
- **Justification**: Conformance runs are synchronous test executions producing a report. No durable async work is introduced; cross-node coordination remains on the existing Hive layer and is only an item under test.
- **Use cases**: N/A
- **Failure handling**: Test failures are surfaced through the CI gate and report, not a queue.

### Event Streaming

- **Needed?** YES (verification only)
- **Justification**: The existing event stream (`GET /events`, SSE) and multiplexed/hijacked I/O streams are part of the Docker contract and MUST be verified for wire compatibility by this feature. No new streaming infrastructure is added.
- **Use cases**: Asserting `docker events` parity and interactive exec/attach stream framing.

### Background Jobs / Scheduled Tasks

- **Needed?** EVALUATE LATER
- **Use cases**: Optionally scheduling periodic full-suite conformance runs (e.g. nightly against upstream) in addition to the per-PR gate. The per-PR gate itself is not a background job.

## Test Scenarios *(mandatory)*

> **Test scenarios for this feature are documented in [`test-scenarios.md`](./test-scenarios.md)**.
> Total scenarios: 15 | Per user story: US1 = 4, US2 = 3, US3 = 2 | Edge cases: 4 | NFR: 2

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The unmodified official Docker client completes the full core lifecycle (pull, run, ps, inspect, logs, exec, stop, rm) and a basic build against comb with a 100% success rate for those operations.
- **SC-002**: A single command produces a categorized conformance report covering every domain area, with each area marked pass / partial / fail and backed by a concrete check.
- **SC-003**: The conformance gate runs in CI on every pull request and blocks merge on any regression in a previously-passing area (0 silently-accepted regressions).
- **SC-004**: 100% of areas documented as "compatible" in the published compatibility document are backed by a passing conformance check (no unverified compatibility claims).
- **SC-005**: A representative multi-service compose application (restricted to currently supported runtime features) starts and stops cleanly via the unmodified compose tool.
- **SC-006**: Every API operation accepted by the daemon returns a Docker-shaped response (valid envelope and a documented status code) — zero malformed bodies and zero false-success responses for unimplemented capabilities.
