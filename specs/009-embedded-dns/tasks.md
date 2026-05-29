# Tasks — Feature 009: Embedded DNS

## Phase 1 — resolver

- [x] **T001** Add `Endpoint.Names`; thread `names` through `Attach` and both
  callers (`setupNetworking`, `ConnectNetwork`).
- [x] **T002** `internal/network/dns.go`: `dnsServer` (udp+tcp on gateway:53),
  A-record answers from `Manager.lookup`, upstream forwarding.
- [x] **T003** Wire DNS server start/stop into `CreateNetwork`/`RemoveNetwork`;
  add `Manager.lookup` and `Manager.Gateway`.

## Phase 2 — resolv.conf injection

- [x] **T004** `CreateContainer`: generate + bind-mount `/etc/resolv.conf` for
  user-defined networks; clean up on `RemoveContainer`.

## Phase 3 — conformance + docs

- [x] **T005** Catalogue entry + baseline for DNS; unit test (resolver) + live
  test `TestEmbeddedDNS`.
- [x] **T006** Docs (`COMPATIBILITY.md`, `ROADMAP.md`); `go mod tidy`.
- [x] **T007** Live validation: `TestEmbeddedDNS` green against a real daemon;
  resolver reachable on the network gateway.
