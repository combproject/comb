# Feature 012 — Tasks

## Phase 1 — WebSocket codec (FR-012-003, TS-US12-005)

- [x] **T012-001** Add `pkg/wsutil` with `Upgrade(w,r)` (RFC 6455 handshake) and
  a `Conn` exposing `io.Reader`/`io.Writer` (binary data frames, masked-client
  decode, ping/pong/close handling).
  - **Acceptance**: unit tests for accept-key + frame round-trip pass.

## Phase 2 — IO broker (FR-012-001/002/004)

- [x] **T012-002** Add `internal/runtime/iobroker.go`: FIFO/DirectIO-backed
  broker that captures stdout/stderr to a log file and fans out to subscribers,
  plus a stdin writer.
  - **Acceptance**: unit test exercises fan-out + log capture with in-memory pipes.
- [x] **T012-003** Add `Tty`/`OpenStdin` to `ContainerConfig`; set `oci.WithTTY`
  on create; parse them in the create handler.
  - **Acceptance**: `go build ./...`; config round-trips via the label.

## Phase 3 — Wire into lifecycle (FR-012-001/002)

- [x] **T012-004** In `startTask`, build the broker (DirectIO) instead of
  `cio.WithStdio`; register/tear down brokers; close on remove. Point `Logs` at
  the broker log file.
  - **Acceptance**: live `docker logs`/attach show output.
- [x] **T012-005** Rewrite `AttachContainer` (runtime) to replay logs, subscribe
  to the broker, forward stdin, and block until exit/disconnect.
  - **Acceptance**: live attach streams output and forwards stdin.

## Phase 4 — Handlers (FR-012-002/003)

- [x] **T012-006** Make `AttachContainer` handler TTY-aware (raw vs multiplexed)
  and implement `AttachContainerWS` over `pkg/wsutil`.
  - **Acceptance**: `attach/ws` upgrades 101 and streams; non-TTY attach stays
    multiplexed.

## Phase 5 — Conformance & docs

- [x] **T012-007** Flip catalogue/baseline (`attach/ws` → pass, exec framing →
  pass); add live attach/ws compat tests; update `docs/`.
  - **Acceptance**: `hack/conformance.sh` (mock) gate green; docs_test passes.
