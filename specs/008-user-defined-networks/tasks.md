# Tasks — Feature 008: User-defined bridge networks

## Phase 1 — network manager

- [x] **T001** Generalize `internal/network.Manager` to manage multiple
  networks (`netDef`, `nets`/`byName`/`endpoints` maps, per-network IPAM).
  - Acceptance: default bridge + host/none registered at `Ensure`; builds.
- [x] **T002** Add `CreateNetwork`/`RemoveNetwork`/`ListNetworks`/
  `InspectNetwork` + subnet allocation (`172.19.0.0/16` `/24`).
  - Acceptance: create returns id with a fresh subnet; remove refuses
    predefined/busy networks.
- [x] **T003** Generalize `Attach`/`DetachNetwork`/`Endpoints` for multiple
  per-container endpoints (`ethN`, default route only on `eth0`).

## Phase 2 — runtime wiring

- [x] **T004** Add `runtime` network types + six `Runtime` methods
  (`internal/runtime/networks.go`); update `fakeRuntime`.
- [x] **T005** Map `NetworkMode` → network key in `setupNetworking`; render all
  endpoints in `containerToInfo` `NetworkSettings.Networks`.

## Phase 3 — API handlers

- [x] **T006** Rewrite `internal/api/handlers/networks.go` to call the runtime
  (create/list/inspect/remove/connect/disconnect/prune) and emit `network`
  events.

## Phase 4 — conformance + docs

- [x] **T007** Catalogue entries (`GET /networks`, `POST /networks/create`,
  `connect`) → pass; baseline.json updated.
- [x] **T008** Tests: `TestListNetworksDefaults` (mock) +
  `TestUserDefinedNetwork` (live).
- [x] **T009** Live validation against a real daemon (full Tier 1 suite green,
  gate OK); docs updated (`API.md`, `COMPATIBILITY.md`, `ROADMAP.md`).
