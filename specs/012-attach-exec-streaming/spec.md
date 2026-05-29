# Feature 012 — Complete attach/exec streaming (incl. WebSocket)

## Summary

Container stdio is currently wired straight to the daemon process
(`cio.WithStdio`), so `docker logs` returns nothing, `docker attach` produces no
output and never forwards stdin, and `GET /containers/{id}/attach/ws` returns
`501 Not Implemented`. This feature introduces a daemon-owned per-container IO
broker (FIFO-backed) that captures stdout/stderr to a log file, fans the live
streams out to any number of attached clients, and forwards client input to the
container's stdin — exposed over both the hijacked TCP stream and a real
WebSocket. Exec streaming (already functional) is preserved and the WebSocket
endpoint is completed.

## Functional requirements

- **FR-012-001**: A running container's stdout/stderr are captured by the daemon
  so `GET /containers/{id}/logs` returns the produced output (raw, with the
  multiplexed-stream framing the handler already applies).
- **FR-012-002**: `POST /containers/{id}/attach` (hijack) streams the
  container's live stdout/stderr to the client and forwards the client's stdin
  to the container until the task exits or the client disconnects. For non-TTY
  containers the response uses Docker's multiplexed-stream framing; for TTY
  containers the response is a raw bidirectional byte stream.
- **FR-012-003**: `GET /containers/{id}/attach/ws` performs an RFC 6455
  WebSocket handshake and streams the container's stdio over the socket: server
  → client carries stdout/stderr as binary frames (not multiplexed, matching
  Docker), client → server carries stdin. Honors `stdin`/`stdout`/`stderr`/
  `stream`/`logs` query params.
- **FR-012-004**: Multiple simultaneous attach clients on one container each
  receive the live output; detaching one client does not disturb the others or
  the container.
- **FR-012-005**: `POST /exec/{id}/start` continues to stream interactively over
  the hijacked connection (regression-safe), with TTY combining stdout+stderr.

## Acceptance scenarios

- **TS-US12-001** (logs): run a container that prints a known line; `docker logs`
  / `GET .../logs` returns that line. (live)
- **TS-US12-002** (attach output): attach to a container that prints to stdout;
  the attach stream delivers the bytes. (live)
- **TS-US12-003** (attach stdin): attach with stdin to `cat`; bytes written to
  the attach stream are echoed back. (live)
- **TS-US12-004** (ws handshake): `GET .../attach/ws` upgrades (101) with a valid
  `Sec-WebSocket-Accept` and streams output frames. (live)
- **TS-US12-005** (ws codec): unit tests cover the handshake accept-key and the
  frame encode/decode (masked client frames, control frames). (mock)

## Out of scope

- json-file log format with per-line stream tags / timestamps demux (the log
  file stays raw combined bytes; the existing `logs` framing is unchanged).
- Log rotation / size caps.
- Detach-key sequences (`--detach-keys`).
- Persisting logs across daemon restarts (containers do not survive a daemon
  restart in comb's model).

## Architectural considerations

- New `pkg/wsutil`: a dependency-free RFC 6455 server (handshake + frame
  reader/writer) consistent with the project's hand-rolled-protocol approach
  (no new module dependency).
- New `internal/runtime` IO broker: created in `startTask` using
  `cio.NewDirectIO` over a FIFO set, replacing `cio.WithStdio`. It owns the log
  file under `<DataDir>/containers/<id>/`, pumps stdout/stderr into the log and
  to registered subscribers, and exposes a stdin writer. Brokers are rebuilt on
  each (re)start and torn down on remove.
- `ContainerConfig` gains `Tty`/`OpenStdin` (round-tripped via the existing
  `comb.config` label) so the spec terminal and attach framing can honor them.
- Handlers decide framing: raw for TTY/WebSocket, multiplexed-stream otherwise.
