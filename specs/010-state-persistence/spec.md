# Feature 010 — Persist networks & volumes across daemon restarts

## Summary

Make user-defined networks (feature 008) and named volumes (feature 002)
survive a `combd` restart. Today both live only in memory: after a restart
`docker network ls` / `docker volume ls` lose user-created entries (even though
volume data dirs and kernel bridges may linger on disk/host), breaking
`docker compose` workflows that expect their network/volume to still exist. This
feature adds a lightweight on-disk store (JSON under `DataDir`) that is written
on every mutation and reloaded at startup.

## Functional requirements

- **FR-010-001**: A user-defined network created before a restart is present
  (same id, name, subnet, gateway, driver, options, labels) in `GET /networks`
  after the daemon restarts, and its bridge + embedded DNS are re-established.
- **FR-010-002**: A named volume created before a restart is present (same name,
  driver, mountpoint, labels) in `GET /volumes` after the daemon restarts, with
  its data directory intact.
- **FR-010-003**: Auto-created named volumes (via `-v name:/path`) are persisted
  the same way as explicitly created ones.
- **FR-010-004**: Removing a network/volume deletes it from the on-disk store so
  it does not reappear after a restart.
- **FR-010-005**: Predefined networks (`bridge`/`host`/`none`) are never written
  to the store; restoring is best-effort and a corrupt/missing store never
  prevents the daemon from starting.

## Acceptance scenarios

- **TS-US10-001** (network survives): create `mynet`, simulate restart (reload
  store into a fresh manager), `mynet` is listed with its original subnet.
- **TS-US10-002** (volume survives): create `myvol`, reload the volume store,
  `myvol` is listed with its original mountpoint.

## Out of scope

- Persisting running containers / their network endpoints (containers do not
  survive a daemon restart in comb's model; endpoints rebuild on container
  start).
- Restart-policy / manual-stop supervisor state (feature 007 out-of-scope).
- A transactional database; a JSON file per store (atomic write) is sufficient.

## Architectural considerations

- Networks: `internal/network.Manager` takes a `stateDir`; user-defined network
  definitions are serialized to `<stateDir>/networks.json` on create/remove and
  reloaded during `Ensure()` (re-running bridge + DNS setup, idempotently).
- Volumes: the handlers' volume store is serialized to
  `<DataDir>/volumes/index.json` on create/auto-create/remove/prune and loaded
  when the `Handler` is constructed.
- Writes are atomic (temp file + rename). Load failures are logged and ignored.
