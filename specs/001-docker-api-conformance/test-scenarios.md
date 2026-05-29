# Test Scenarios: Docker API Conformance & Integration Test Pass

**Feature Branch**: `001-docker-api-conformance`
**Generated from**: `spec.md`
**Total scenarios**: 15

---

## User Story 1 — Stock Docker tooling works unmodified against the core API (P1)

> Source: spec.md → User Story 1

### TS-US01-001: Core container lifecycle succeeds with the stock client
- **Type**: Happy Path
- **Preconditions**: A comb daemon is running and reachable at the standard daemon endpoint; the official Docker client is configured to target it; a public image is available.
- **Gherkin**:
  ```gherkin
  Scenario: Core container lifecycle succeeds with the stock client
    Given a running comb daemon reachable by the official Docker client
    When the user pulls an image, runs a container, lists running containers, reads its logs, executes a command inside it, then stops and removes it
    Then every command completes successfully
    And each response matches the documented Docker contract for that operation
  ```
- **Expected Result**: All seven core operations return success and Docker-shaped payloads indistinguishable from Docker for those operations.
- **Acceptance Criteria**: Maps to FR-001, NFR-001

### TS-US01-002: API version handshake matches Docker semantics
- **Type**: Alternative Path
- **Preconditions**: A comb daemon is running; client performs version negotiation on connect.
- **Gherkin**:
  ```gherkin
  Scenario: Versioned and unversioned paths resolve identically
    Given a client that negotiates an API version
    And the daemon advertises its current and minimum supported API versions
    When the client calls the versioned path and the unversioned path for the same operation
    Then both forms return identical behavior and payload shape
  ```
- **Expected Result**: `/vX.YZ/<op>` and `/<op>` produce the same result; daemon reports supported and minimum API versions per Docker convention.
- **Acceptance Criteria**: Maps to FR-002

### TS-US01-003: Invalid request rejected the Docker way
- **Type**: Negative / Error
- **Preconditions**: A comb daemon is running with no container of the target id/name.
- **Gherkin**:
  ```gherkin
  Scenario: Operation on a non-existent container returns a Docker-shaped error
    Given a running comb daemon
    When the user inspects or stops a container that does not exist
    Then the daemon returns the same status code Docker returns for not-found
    And the error body uses the documented Docker error envelope
  ```
- **Expected Result**: 404 with the standard `{ "message": ... }` error envelope.
- **Acceptance Criteria**: Maps to FR-003

### TS-US01-004: Interactive exec stream is wire-compatible
- **Type**: Alternative Path
- **Preconditions**: A running container exists; client requests an interactive exec session.
- **Gherkin**:
  ```gherkin
  Scenario: Interactive exec uses Docker-compatible stream framing
    Given a running container on a comb daemon
    When the user starts an interactive exec session that produces stdout and stderr
    Then the connection upgrades/hijacks as Docker specifies
    And stdout and stderr arrive in the documented multiplexed stream framing
  ```
- **Expected Result**: HTTP upgrade/hijack succeeds and stream frames match Docker's multiplexing format.
- **Acceptance Criteria**: Maps to FR-010, NFR-001

---

## User Story 2 — The conformance gap is documented, measured, and enforced (P1)

> Source: spec.md → User Story 2

### TS-US02-001: Conformance suite produces a categorized report
- **Type**: Happy Path
- **Preconditions**: The conformance suite is configured to target a comb daemon (real or mocked backend).
- **Gherkin**:
  ```gherkin
  Scenario: Suite emits a per-area pass/partial/fail report
    Given the conformance suite configured against a comb daemon
    When the suite runs to completion
    Then it emits a report classifying each covered behavior as pass, partial, or fail
    And each entry records the operation and observed vs. expected behavior
  ```
- **Expected Result**: A machine- and human-readable report grouped by domain area with diagnostics.
- **Acceptance Criteria**: Maps to FR-004, FR-005, NFR-002

### TS-US02-002: Regression in a passing area blocks the build
- **Type**: Negative / Error
- **Preconditions**: A behavior area is currently classified as passing and gated in CI.
- **Gherkin**:
  ```gherkin
  Scenario: A newly-introduced regression fails the pipeline
    Given a behavior area currently marked as passing in the gate
    When a change causes that area to fail the conformance suite
    Then the CI pipeline fails
    And the failure output names the regressed behavior
  ```
- **Expected Result**: Non-zero CI result identifying the regressed area; merge is blocked.
- **Acceptance Criteria**: Maps to FR-006, NFR-004

### TS-US02-003: Published compatibility status matches measured results
- **Type**: Alternative Path
- **Preconditions**: A completed conformance run exists; a published compatibility document exists.
- **Gherkin**:
  ```gherkin
  Scenario: Documentation reconciles with measured conformance
    Given a completed conformance run
    When a maintainer compares the published compatibility document to the report
    Then every area documented as compatible has a corresponding passing check
    And no area is documented as passing while the suite reports partial or fail
  ```
- **Expected Result**: Document and report agree for every area; discrepancies are flagged.
- **Acceptance Criteria**: Maps to FR-007

---

## User Story 3 — Compose and multi-container workflows run on the core API (P2)

> Source: spec.md → User Story 3

### TS-US03-001: Multi-service application starts and stops via compose tooling
- **Type**: Happy Path
- **Preconditions**: A representative compose definition using only currently supported runtime features; the standard compose tool points at a comb daemon.
- **Gherkin**:
  ```gherkin
  Scenario: Compose up and down on supported features
    Given a compose definition limited to supported runtime capabilities
    And the standard compose tool pointed at a comb daemon
    When the user brings the application up and then down
    Then all declared services start and are listed
    And the application is fully removed on teardown
  ```
- **Expected Result**: All services reach running state and are cleanly removed; no orphaned resources.
- **Acceptance Criteria**: Maps to FR-001, SC-005

### TS-US03-002: Unsupported capability fails clearly, not silently
- **Type**: Negative / Error
- **Preconditions**: A compose definition requesting a capability not yet implemented (e.g. port publishing).
- **Gherkin**:
  ```gherkin
  Scenario: Unsupported runtime capability surfaces a clear error
    Given a compose definition requesting an unimplemented capability
    When the user brings the application up
    Then the daemon surfaces a clear, Docker-shaped error for that capability
    And it does not report success while silently ignoring the request
  ```
- **Expected Result**: Docker-shaped error; no false success.
- **Acceptance Criteria**: Maps to FR-008, FR-009, SC-006

---

## Edge Cases

> Derived from spec.md → Edge Cases section

### TS-EC-001: Unsupported API version negotiation
- **Type**: Edge Case
- **Preconditions**: A comb daemon advertising a current and minimum API version.
- **Gherkin**:
  ```gherkin
  Scenario: Client requests a version outside the supported range
    Given a daemon with a documented current and minimum API version
    When a client requests a version newer than current or older than the minimum
    Then the daemon responds per Docker's version-negotiation rules
    And does not fail opaquely
  ```
- **Expected Result**: Documented negotiation behavior (downgrade/clamp or documented error), not an opaque crash.

### TS-EC-002: Stub/partial endpoint returns a Docker-shaped response
- **Type**: Edge Case
- **Preconditions**: A daemon where some endpoints are stubs/partial (e.g. `commit`, `export`, `system/df`).
- **Gherkin**:
  ```gherkin
  Scenario: A not-yet-implemented endpoint responds in Docker's shape
    Given a running comb daemon with an unimplemented endpoint
    When a client calls that endpoint
    Then the response uses a documented, Docker-shaped status and error envelope
    And the body is never malformed
  ```
- **Expected Result**: Documented status (e.g. 501 or appropriate error) with a valid error envelope.

### TS-EC-003: Accepted-but-not-applied runtime option is flagged non-conformant
- **Type**: Edge Case
- **Preconditions**: The daemon accepts options it does not yet apply (`-p`, `--restart`, `--network`).
- **Gherkin**:
  ```gherkin
  Scenario: Suite catches silently-ignored runtime options
    Given a create request that sets port publishing, restart policy, or network mode
    When the container is created and the suite verifies the option's real effect
    Then the suite classifies the option as fail/partial rather than pass
    And the divergence is recorded in the report
  ```
- **Expected Result**: Non-conformance recorded; never reported as pass.

### TS-EC-004: Backend-unavailable distinguished from conformance failure
- **Type**: Edge Case
- **Preconditions**: The conformance run executes in an environment without a real container backend.
- **Gherkin**:
  ```gherkin
  Scenario: Environment failure is not misreported as incompatibility
    Given a conformance run where the container backend is unavailable
    When the suite cannot perform a backend-dependent check
    Then the result is reported as an environment/setup error
    And it is not counted as a Docker conformance failure
  ```
- **Expected Result**: Clear separation of setup errors from genuine conformance failures.

---

## Non-Functional Requirements

> Derived from spec.md → Non-Functional Requirements section

### TS-NFR-001: Deterministic, isolated conformance execution
- **Type**: Reliability / Determinism
- **Preconditions**: The conformance suite is run twice under identical inputs.
- **Gherkin**:
  ```gherkin
  Scenario: Repeated runs are deterministic and isolated
    Given the conformance suite using isolated temp dirs/sockets and a fixed clock where time-sensitive
    When the suite is run twice with identical inputs
    Then both runs produce the same pass/partial/fail classification
    And no run depends on shared mutable global state
  ```
- **Expected Result**: Identical, reproducible results across runs; no cross-test interference.
- **Acceptance Criteria**: Maps to NFR-003

### TS-NFR-002: Conformance gate completes within CI budget
- **Type**: Performance / CI
- **Preconditions**: The conformance gate is wired into CI on pull requests.
- **Gherkin**:
  ```gherkin
  Scenario: Gate runs inside the CI time budget
    Given the conformance gate configured on the pull-request pipeline
    When the gate runs as part of CI
    Then it completes within the project's defined CI time budget
    And it blocks merge on any regression in a previously-passing area
  ```
- **Expected Result**: Gate finishes within budget and enforces regression blocking.
- **Acceptance Criteria**: Maps to NFR-004, FR-006
```
