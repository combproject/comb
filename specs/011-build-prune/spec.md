# Feature 011 — Real `build prune` (BuildKit cache pruning)

## Summary

`POST /build/prune` (`docker builder prune` / `docker build --prune`) currently
returns a hard-coded empty result (`{"CachesDeleted":[],"SpaceReclaimed":0}`),
so the build cache of the embedded BuildKit worker can never be reclaimed. This
feature wires the endpoint to the embedded BuildKit controller so it actually
prunes cache records and reports the freed space, matching the Docker Engine
API contract.

## Functional requirements

- **FR-011-001**: `POST /build/prune` prunes the embedded BuildKit cache and
  returns a Docker-shaped body `{"CachesDeleted":[<ids>],"SpaceReclaimed":<bytes>}`
  with the real list of removed cache record ids and total bytes reclaimed.
- **FR-011-002**: The `all` query parameter (`1`/`true`) also removes internal /
  in-use-reclaimable cache, not just dangling records.
- **FR-011-003**: `keep-storage` (legacy) and `reserved-space` query parameters
  cap the cache bytes retained; `filters={"until":["<dur>"]}` maps to a keep
  duration so records younger than the duration are retained.
- **FR-011-004**: When no embedded builder is available, the endpoint returns a
  valid empty Docker-shaped result with `200 OK` (never `5xx`).

## Acceptance scenarios

- **TS-US11-001** (shape): `POST /build/prune` returns `200` with a JSON object
  whose `CachesDeleted` is an array and `SpaceReclaimed` is a number — verified
  in both mock and live modes.
- **TS-US11-002** (live reclaim): after a build populates cache, `build prune`
  with `all=1` returns the freed records/bytes and a subsequent prune reclaims
  nothing further.

## Out of scope

- A standalone garbage-collection policy / scheduled pruning.
- Pruning image or container storage (covered by `images prune` /
  `containers prune`).
- Per-filter support beyond `until` (e.g. `id`, `type`, `description`).

## Architectural considerations

- `internal/build.Builder` gains `Prune(ctx, all, keepDuration, reservedSpace)`
  that drives `client.Client.Prune`, collecting `UsageInfo` ids and summing
  sizes.
- `internal/api/handlers.BuildPrune` parses the Docker query params
  (`all`, `keep-storage`, `reserved-space`, `filters.until`) and delegates to the
  builder, falling back to an empty result when no builder is wired.
