# Feature 005 — Plan

## Stack

Reuses the existing Go stack: `containerd/v2` client, `go-chi/chi v5` router,
existing `internal/runtime.Runtime` interface. No new module dependencies
(`distribution/reference`, `opencontainers/*`, `containerd/platforms` already in
`go.mod`).

## Runtime layer (`internal/runtime/commit.go`)

- `CommitContainer(ctx, containerID, ref, comment, author) (string, error)`
  1. Open a lease (`client.WithLease`) so newly written blobs survive GC.
  2. Load the container, read its base manifest + config from the content store.
  3. Best-effort pause a running task for snapshot consistency.
  4. `rootfs.CreateDiff(snapshotKey, snapshotter, differ, gzip)` → new layer
     descriptor; the diffID comes from the `containerd.io/uncompressed` label.
  5. Append diffID + a history entry to the config; write the new config blob.
  6. Build a new manifest (base layers + new layer), write it with GC ref
     labels for config + layers.
  7. Register the image (`ImageService().Create`, fallback `Update`), then
     `Unpack` so it's immediately runnable.
  8. Return the new config digest (Docker image ID).
- `ExportContainer(ctx, id, w)`: resolve snapshot mounts and tar the rootfs via
  `mount.WithReadonlyTempMount` + `tarDir` (stdlib `archive/tar` walk).

## API layer

- `handlers.CommitContainer`: parse `container`, `repo`, `tag`, `comment`,
  `author`; call runtime; emit an `image`/`commit` event; return `201 {Id}`.
- `handlers.ExportContainer`: set `application/x-tar`, stream runtime output;
  emit a `container`/`export` event.

## Interface / mocks

- Add `CommitContainer` + `ExportContainer` to `runtime.Runtime`.
- Add stubs to `test/compat/harness/fakeruntime.go` (return `errMock`).
- Add `events.ActionCommit` / `events.ActionExport`.

## Tests

- `test/compat/commit_export_test.go`: live behavioral tests (exit-code probe
  for commit, tar inspection for export); skipped (`Env`) in mock mode.
- Update catalogue, baseline, and `docs_test` known gaps.
