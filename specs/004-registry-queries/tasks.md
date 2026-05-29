# Tasks — Feature 004: Registry Queries

- [x] **T001** Add `SearchImages` + `DistributionInspect` to the `Runtime`
  interface and runtime types (`ImageSearchResult`, `DistributionInfo`).
- [x] **T002** Implement both in `internal/runtime/registry.go` (Docker Hub
  search API; containerd Docker resolver for descriptor + platforms).
- [x] **T003** Wire handlers `SearchImages`/`DistributionInspect` to the runtime
  (term required → 400; unknown ref → 404).
- [x] **T004** Add `fakeRuntime` stubs (mock mode compiles; behaviors env-skip).
- [x] **T005** Conformance: verify search returns results and distribution
  inspect returns a real digest; catalogue + baseline `pass`; docs synced.
