# Feature 007 — Container restart policy

## Summary

Apply container restart policies (`--restart no|on-failure[:max]|always|
unless-stopped`) via a supervisor in the daemon. Today `HostConfig.RestartPolicy`
is parsed and persisted in the `comb.config` label but never enforced: when a
container's process exits, nothing restarts it. This is the last open item of
Marco 1 in `docs/ROADMAP.md` (1.4).

## Functional requirements

- **FR-007-001**: A container with `on-failure` restarts after a non-zero exit;
  a `0` exit does not restart.
- **FR-007-002**: `on-failure` honors `MaximumRetryCount` (0 = unlimited); the
  supervisor stops retrying once the cap is reached.
- **FR-007-003**: An explicit `docker stop` / `docker rm` suppresses the restart
  policy (`always` / `unless-stopped` must NOT bring the container back) until an
  explicit `docker start`.
- **FR-007-004**: `always` restarts on any exit; `unless-stopped` behaves like
  `always` within a daemon session; `no`/empty never restarts.
- **FR-007-005**: `GET /containers/{id}/json` reports the configured
  `HostConfig.RestartPolicy` and the current `RestartCount`.
- **FR-007-006**: A `die` event is emitted when a container exits, and a `start`
  event when the supervisor restarts it.

## Acceptance scenarios

- **TS-007-001** (on-failure cap): `sh -c "exit 1"` with
  `on-failure,MaximumRetryCount=2` → `RestartCount` reaches 2 and does not blow
  past the cap.
- **TS-007-002** (stop suppresses): `always` container, `sleep 30`, then
  `POST /stop`; after a few seconds it is not running.

## Out of scope

- Persisting restart/manual-stop state across daemon restarts (containers
  started before the current daemon are not re-supervised).
- Resetting the retry counter after a container has run "long enough"
  (Docker's 10s rule); the counter resets on an explicit start.
- `unless-stopped` survival of a daemon restart (needs persistence).

## Architectural considerations

- The supervisor lives in `ContainerdRuntime`: a per-task `task.Wait` watcher
  (subscribed before `Start`, on a background context) detects the exit and exit
  code with no polling. In-memory maps track `manualStop` and `restartCount`,
  guarded by a mutex. The event bus is injected (`SetEventBus`) so the runtime
  can publish `die`/`start`.
