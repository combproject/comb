# Feature 011 — Tasks

## Phase 1 — Builder prune (FR-011-001..003)

- [x] **T011-001** Add `Builder.Prune(ctx, all, keepDuration, reservedSpace)` to
  `internal/build/builder.go`, driving `client.Client.Prune` and returning a
  `PruneResult{CachesDeleted, SpaceReclaimed}`.
  - **Acceptance**: `go build ./...` passes; method collects `UsageInfo` ids and
    sums sizes.

## Phase 2 — API handler (FR-011-001..004)

- [x] **T011-002** Rewrite `BuildPrune` in `internal/api/handlers/swarm.go` to
  parse `all`, `keep-storage`, `reserved-space`, `filters.until` and call
  `Builder.Prune`; return empty Docker-shaped result when no builder.
  - **Acceptance**: live prune returns real ids/bytes; mock returns empty 200.

## Phase 3 — Conformance & docs

- [x] **T011-003** Replace the `build_prune_catalogued_fail` subtest in
  `test/compat/build_test.go` with a shape-asserting `build_prune` test; flip
  the catalogue + baseline entry to `pass`; drop `build prune` from the
  `docs_test` known-gaps list.
  - **Acceptance**: `hack/conformance.sh` (mock) gate is green with no
    regression.
- [x] **T011-004** Update `docs/API.md`, `docs/COMPATIBILITY.md`,
  `docs/ROADMAP.md` to mark `build prune` done.
  - **Acceptance**: `docs_test` passes.
