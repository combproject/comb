# Feature 002 — Named Volume Mounts

## Business Proposition

`comb` aims to be a drop-in Docker replacement. Today `docker run -v myvol:/data`
and `docker run --mount type=volume,source=myvol,target=/data` are accepted by
the API but **silently not applied** — the container starts without the volume,
so data is neither persisted nor shared. This breaks any stateful workload
(databases, caches) and `docker compose` services that declare named volumes.

This feature makes named volume mounts actually take effect, matching Docker's
behavior, while keeping wire compatibility with Docker Engine API v1.41.

## User Stories

### US1 (P1) — Persist data across container restarts
As a developer, when I create a container with a named volume mounted at a path,
files written there survive the container being removed and recreated with the
same volume.

**Acceptance:**
- `POST /containers/create` with `HostConfig.Binds: ["myvol:/data"]` mounts the
  volume's data directory at `/data` inside the container.
- `POST /containers/create` with `HostConfig.Mounts: [{Type:volume, Source:myvol,
  Target:/data}]` does the same.
- If the named volume does not exist, it is auto-created (Docker parity).
- Data written to `/data` in one container is visible to a second container
  mounting the same volume.

### US2 (P2) — Inspect reflects the mount
As a tooling author, `GET /containers/{id}/json` reports the named volume in
`Mounts` with `Type: "volume"`, `Name`, `Source` (host mountpoint) and
`Destination`.

## Functional Requirements

- **FR-001**: Parse `HostConfig.Mounts` (`Type`, `Source`, `Target`, `ReadOnly`)
  in addition to `HostConfig.Binds`.
- **FR-002**: A bind/mount whose source is a volume **name** (not an absolute
  path) resolves to that volume's `_data` directory.
- **FR-003**: A referenced named volume that does not exist is auto-created
  (driver `local`), mirroring Docker.
- **FR-004**: Bind mounts (absolute host path source) keep working unchanged.
- **FR-005**: `ReadOnly` mounts are mounted `ro`.
- **FR-006**: Container inspect reports applied volume mounts in `Mounts`.

## Non-Functional Requirements

- **NFR-001**: No new dependencies; reuse the existing `volumeStore` and OCI
  bind-mount path.
- **NFR-002**: No change to the Docker wire contract (request/response shapes).
- **NFR-003**: Conformance behavior `containers.named_volume_mount_applied`
  moves from `fail` → `pass`, verified against a live daemon.

## Out of Scope

- Port publishing, network mode, restart policy (separate Marco 1 features).
- Volume drivers other than `local`; tmpfs/`Mounts` of type `tmpfs` (already via
  `HostConfig.Tmpfs`).

## Architectural Considerations

No new infrastructure. Named-volume resolution happens in the API handler (which
owns `volumeStore`); resolved mounts are passed to the runtime as ordinary
binds, so the runtime/OCI layer is unchanged. Auto-creation reuses
`CreateVolume`'s directory layout (`<DataDir>/volumes/<name>/_data`).
