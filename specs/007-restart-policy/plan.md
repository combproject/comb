# Feature 007 — Plan

## Supervisor in the runtime

`ContainerdRuntime` gains supervisor state and a bus reference:

- `bus *events.Bus` (set via `SetEventBus`, wired in `cmd/combd/main.go`).
- `manualStop map[string]bool`, `restartCount map[string]int`, `supMu sync.Mutex`.
- `bgCtx()` — background namespaced context for watcher goroutines.

### Start path (`startTask`)

`StartContainer` clears `manualStop`/`restartCount` (explicit start re-enables
the policy) and delegates to `startTask`, shared with the supervisor restart:

1. Reap a prior stopped task.
2. `NewTask`.
3. `task.Wait(bgCtx)` **before** `Start` (avoid missing a fast exit).
4. `Start`, then `setupNetworking`.
5. `go watchExit(id, exitCh)`.

### Exit watcher (`watchExit`)

On exit: publish `die` (with `exitCode`); if not `manualStop`, load the policy
from `comb.config`; if `shouldRestart(policy, code)`: increment count, enforce
`MaximumRetryCount` for `on-failure`, sleep an exponential backoff (100ms·2ⁿ,
capped 10s), re-check `manualStop`, `startTask` again, publish `start`.

`shouldRestart`: `always`/`unless-stopped` → true; `on-failure` → exit≠0; else
false.

### Manual-stop bookkeeping

`StopContainer` and `RemoveContainer` set `manualStop[id]=true` up front;
`RemoveContainer` also drops the maps on completion.

## API surface

- `containerDetail` renders `HostConfig` (NetworkMode + RestartPolicy) via
  `hostConfigJSON(c.Config)` and `RestartCount` from `c.RestartCount`.
- `ContainerInfo.RestartCount` populated in `containerToInfo` from the
  supervisor counter.
- Kill handler no longer publishes `die` (centralized in the watcher).

## Tests / docs

- Live tests `test/compat/restart_policy_test.go`: on-failure cap + stop
  suppression. Remove the now-empty `runtime_options_test.go`. Flip catalogue +
  baseline to pass. Docs: COMPATIBILITY/ROADMAP.
