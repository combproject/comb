# comb Constitution — Go Container Daemon

> Stack: Go 1.26 · containerd · BuildKit · Hive cluster (gossip + Raft + scheduler) · Docker Engine API v1.41

## Core Principles

### I. Scope & Boundaries
- comb is **systems/daemon software**: a thin, Docker-compatible control plane over containerd. It MUST NOT reimplement what containerd/runc/BuildKit already provide (runtime, snapshots, image GC, OCI execution).
- Domain logic MUST live behind the `runtime.Runtime` interface and remain independent of HTTP/transport concerns.
- Module boundaries (`cmd/`, `internal/`, `pkg/`) MUST be explicit and enforced in code review. Only `pkg/` is importable by external consumers; `internal/` is private.

### II. Docker API Compatibility (Contract-First)
- The **Docker Engine API v1.41** is the external contract. Endpoints and payload shapes MUST stay wire-compatible so the stock `docker` CLI, `docker compose`, and SDKs work unmodified.
- API versioning follows Docker semantics (`/v1.41/...`, `MinAPIVersion`); breaking changes REQUIRE a version bump and migration notes.
- Request/response/error shapes MUST use typed Go structs and explicit (de)serialization; unknown/unsafe fields in requests MUST be rejected or ignored deliberately, never trusted blindly.

### III. Security & Access
- The TCP listener MUST support TLS (and mTLS where applicable) before being exposed beyond loopback; the Unix socket MUST have least-privilege permissions.
- Authentication/authorization, once introduced, MUST be enforced in middleware for protected routes (the current `Auth` middleware is a no-op placeholder and MUST be wired before any untrusted exposure).
- Secrets and credentials MUST come from config/env/secret stores; never commit them. Registry credentials MUST not be logged.
- Privileged containers, added capabilities, and host namespaces are sensitive: apply them only when explicitly requested and document the risk.

### IV. Reliability
- All external calls (containerd, registries, BuildKit, peer nodes) MUST use `context.Context` with timeouts and defined failure/retry behavior.
- The daemon MUST shut down gracefully on SIGINT/SIGTERM, cancelling contexts and releasing resources (`defer Close()`).
- Container lifecycle operations SHOULD be idempotent where Docker semantics allow (e.g. stopping a stopped container is not an error).
- Cluster (Hive) operations MUST converge: the reconciler is the source of truth for desired vs. actual task state.

### V. State & Data Integrity
- containerd is the source of truth for containers, images, and snapshots. comb MUST avoid duplicating that state.
- comb-owned persistent state (Raft FSM for cluster state; on-disk stores for networks/volumes) MUST have an explicit, versioned schema. Changes to persisted formats REQUIRE a migration path and rollback notes.
- In-memory-only state (current networks/volumes maps) is a known limitation, not a target; new state MUST be persisted unless explicitly justified as ephemeral.
- Transaction/consistency boundaries for multi-step cluster mutations MUST go through Raft (no out-of-band writes to replicated state).

### VI. Observability
- Structured logging via `zap` is mandatory on all production paths; log levels MUST be meaningful and configurable.
- Lifecycle and state changes SHOULD be published on the event bus (`events.Bus`) and surfaced via `GET /events` (SSE) to match `docker events`.
- Metrics and tracing (e.g. Prometheus/OpenTelemetry) are the target for production paths; new long-running loops (reconciler, supervisors) SHOULD expose health/metrics hooks.

### VII. Quality Gates
- Every change MUST pass `gofmt`, `go vet`, `golangci-lint`, `go build ./...`, and `go test ./...`.
- New functionality REQUIRES tests; prefer table-driven tests. Cross-cutting behavior REQUIRES integration tests (`-tags integration`).
- API-surface changes REQUIRE contract tests asserting Docker Engine API compatibility for the affected endpoints.
- CI blocks merges on any fmt/vet/lint/build/test/contract failure.

## Non-Negotiable Testing Quality Gates

- Required on every pull request: unit tests, integration tests (where the change touches the runtime/cluster), and Docker API contract tests for changed endpoints.
- Endpoint-level gate: each new or changed endpoint MUST include positive-path coverage plus negative-path coverage for validation, not-found, conflict (e.g. name in use), and dependency-failure (containerd unavailable) behavior.
- Idempotency/convergence gate: retriable lifecycle operations and the reconciler MUST include tests for duplicate/repeated application and for convergence after node/task failure.
- Coverage thresholds enforced in CI: lines >= 80% and changed-lines coverage >= 90% for packages under `internal/runtime`, `internal/api`, and `internal/cluster`.
- Test data MUST be deterministic: fixed clocks for time-sensitive behavior, isolated temp dirs/sockets, fake/mocked runtime where containerd is unavailable, and no shared mutable global state.
- Flaky tests are release blockers: quarantine within 24h, assign an owner, and fix before release; critical-path flaky tests MUST block merge.
- Release gate: no release is tagged until all required suites pass in CI for the release commit, including contract and convergence/error-path checks.

## Governance

- Exceptions REQUIRE documented justification in the feature `plan.md`.
- Reviewers MUST check constitution compliance on every PR.
- Amendments REQUIRE maintainer approval and migration guidance for any persisted-state or API-contract impact.
- comb is **100% open source**: no proprietary dependencies or closed components may be introduced.

**Version**: 2.0.0 | **Ratified**: 2026-05-29 | **Last Amended**: 2026-05-29
