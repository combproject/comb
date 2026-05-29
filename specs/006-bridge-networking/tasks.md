# Feature 006 — Tasks (Phase 1)

## Phase 1 — network package

- [x] T1: `internal/network/bridge.go` — Manager (Ensure/Attach/Detach/
      PublishPorts/Endpoint) + in-memory IPAM.
- [x] T2: `internal/network/iptables.go` — idempotent rule helpers + parsing.
- [x] T3: Promote `vishvananda/netlink` + `netns` to direct deps (`go mod tidy`).

## Phase 2 — runtime wiring

- [x] T4: `ContainerdRuntime.net` + best-effort `Ensure` at startup.
- [x] T5: `CreateContainer` netns handling (host/none/default).
- [x] T6: `StartContainer` → `setupNetworking` (attach + publish ports).
- [x] T7: `StopContainer` / `RemoveContainer` → `Detach`.
- [x] T8: `containerToInfo` populates `NetworkSettings`.

## Phase 3 — API + conformance + docs

- [x] T9: `containerDetail` surfaces real `NetworkSettings`.
- [x] T10: Live tests (`networking_test.go`); remove port/netmode from
      fail-loudly; catalogue + baseline → pass.
- [x] T11: Docs (API/COMPATIBILITY/ROADMAP).

## Phase 4 — validation

- [x] T12: `go build`, `go vet`, `gofmt -l`, mock `go test ./test/...` clean.
- [ ] T13: Live verification on a running `combd` (root): container gets a
      172.18.x.x IP, `-p` port reachable on 127.0.0.1, teardown leaves no leaks.

## Future (not this feature)

- [ ] User-defined networks (`POST /networks/create` real bridges,
      `NetworkMode=<name>`, connect/disconnect) — Phase 2.
- [ ] Embedded DNS / `--link` / IPv6 — Phase 3.
- [ ] IPAM persistence across daemon restarts.
