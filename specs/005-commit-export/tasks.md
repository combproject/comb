# Feature 005 — Tasks

## Phase 1 — Runtime

- [x] T1: Add `CommitContainer` + `ExportContainer` to the `runtime.Runtime`
      interface (`internal/runtime/runtime.go`).
      **Acceptance:** `go build ./...` compiles with the new interface methods.
- [x] T2: Implement `internal/runtime/commit.go` (`CommitContainer`,
      `ExportContainer`, `tarDir`).
      **Acceptance:** diff layer + manifest written; export tars the rootfs.

## Phase 2 — API + events

- [x] T3: Implement `handlers.CommitContainer` (parse query, 201 `{Id}`, 404 on
      missing container).
- [x] T4: Implement `handlers.ExportContainer` (`application/x-tar` stream).
- [x] T5: Add `events.ActionCommit` / `events.ActionExport`.

## Phase 3 — Conformance + docs

- [x] T6: Add fake-runtime stubs (`test/compat/harness/fakeruntime.go`).
- [x] T7: Update catalogue (`POST /commit`, `GET .../export` → pass) and
      `baseline.json`.
- [x] T8: Add `test/compat/commit_export_test.go` (live behavioral tests).
- [x] T9: Update `docs_test` known gaps + `docs/{API,COMPATIBILITY,ROADMAP}.md`.

## Phase 4 — Validation

- [x] T10: `go build ./...`, `go vet ./...`, `gofmt -l`, `go test ./test/...`
      (mock mode) all clean.
- [ ] T11: Live verification against a running `combd` (requires root containerd
      socket): `commit` round-trips and `export` tar contains rootfs changes.
