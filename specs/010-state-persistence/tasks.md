# Tasks — Feature 010: State persistence

## Phase 1 — networks

- [x] **T001** `network.NewManager(log, stateDir)`; thread `DataDir` through
  `NewContainerdRuntime` and `main.go`.
- [x] **T002** Persist user-defined networks to `<stateDir>/networks.json` on
  create/remove (atomic write); reload + re-setup bridge/DNS in `Ensure()`.

## Phase 2 — volumes

- [x] **T003** Persist the volume store to `<DataDir>/volumes/index.json` on
  create/auto-create/remove/prune; restore in `handlers.New()`.

## Phase 3 — conformance + docs

- [x] **T004** Unit tests: network store round-trip + volume store round-trip
  (persistence has no new API surface, so no catalogue entry).
- [x] **T005** Docs (`COMPATIBILITY.md`, `ROADMAP.md`).
- [x] **T006** Live validation: created a network + volume, restarted the
  daemon, both reappeared with identical state and the bridge/DNS were
  re-established.
