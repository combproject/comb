# Feature 007 — Tasks

## Phase 1 — supervisor

- [x] T1: Supervisor state on `ContainerdRuntime` (`bus`, `manualStop`,
      `restartCount`, `supMu`) + `SetEventBus` + `bgCtx`.
- [x] T2: `startTask` (Wait-before-Start + watcher spawn); `StartContainer`
      clears manual/count and delegates.
- [x] T3: `watchExit` (die event, policy decision, backoff, capped restart,
      start event) + `shouldRestart`.
- [x] T4: `StopContainer` / `RemoveContainer` set `manualStop`.

## Phase 2 — API + daemon wiring

- [x] T5: `cmd/combd/main.go` calls `rt.SetEventBus(bus)`.
- [x] T6: Inspect renders `HostConfig` (RestartPolicy + NetworkMode) and
      `RestartCount`; `ContainerInfo.RestartCount` populated.
- [x] T7: Remove redundant `die` publish from the kill handler.

## Phase 3 — conformance + docs

- [x] T8: Live tests `restart_policy_test.go` (on-failure cap, stop suppress).
- [x] T9: Remove empty `runtime_options_test.go`; catalogue + baseline → pass;
      docs_test gap removed.
- [x] T10: Docs (COMPATIBILITY/ROADMAP).

## Phase 4 — validation

- [x] T11: `go build`, `go vet`, `gofmt -l`, mock `go test ./test/...` clean.
- [ ] T12: Live verification on a running `combd`: on-failure restarts up to the
      cap; `always` container is not revived after an explicit stop.
