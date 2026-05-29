# Plan — Feature 002: Named Volume Mounts

## Technical Context

- Stack: Go 1.26, containerd v2 client, go-chi router.
- Handler `CreateContainer` (`internal/api/handlers/containers.go`) parses
  `HostConfig` into `runtime.ContainerConfig`. Today it parses `Binds` only and
  passes them straight through; the runtime turns each `Binds` entry into an OCI
  `bind` mount in `CreateContainer` (`internal/runtime/containers.go`).
- Volumes are tracked in `volumeStore` (`internal/api/handlers/volumes.go`) with
  mountpoint `<DataDir>/volumes/<name>/_data`.

## Constitution Check

- Docker API compatibility: preserved (no wire changes; behavior aligns closer
  to Docker). PASS
- Architecture: runtime logic stays behind the runtime; volume bookkeeping stays
  in the handler that owns `volumeStore`. PASS
- Quality gates: gofmt/vet/build/test + conformance gate. PASS

## Design

1. **Handler — parse `Mounts`.** Add `Mounts []{Type, Source, Target, ReadOnly}`
   to the decoded `HostConfig`. Convert volume/bind mounts into `Binds`-style
   entries before building `cfg`.
2. **Volume resolution + auto-create.** New helper `resolveVolumeSource(h, name)`:
   if `name` is an absolute path, return as-is (bind); otherwise look up/create
   the named volume and return its `_data` mountpoint. Reuse the dir layout from
   `CreateVolume`.
3. **Binds with named sources.** In the handler, normalize every `Binds` entry:
   if the source token is not an absolute path, treat it as a named volume and
   resolve it.
4. **Inspect.** Ensure `containerDetail` reports the mounts (best-effort from the
   stored `comb.config` label) so US2 holds.

## Implementation Phases

- **P1**: Handler parses `Mounts` + resolves named volumes (FR-001..FR-005).
- **P2**: Inspect surfaces applied mounts (FR-006).
- **P3**: Rewrite conformance behavior to verify the mount is applied live;
  flip catalogue/baseline to `pass`; update docs.

## Risks

- A bind source that is a relative path could be ambiguous; Docker treats
  non-absolute sources in `-v` as named volumes, so we follow that rule.
- Auto-create must not race; `volumeStore` access is single-process and guarded
  by the existing map (no concurrency added here).
