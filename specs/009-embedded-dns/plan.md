# Plan — Feature 009: Embedded DNS

## Technical context

- Builds on feature 008 (`internal/network.Manager`, user-defined bridges).
- `github.com/miekg/dns v1.1.68` is already an indirect dependency → promote to
  direct (`go mod tidy`), no new module added.
- Daemon runs as root; gateway IPs (e.g. `172.19.x.1`) are free to bind `:53`
  (systemd-resolved only owns `127.0.0.53`).

## Design

### internal/network

- `Endpoint` gains `Names []string` (canonical name + short id).
- `Attach(containerID, netKey, pid, requestedIP, names)` records names.
- `netDef` gains an embedded `*dnsServer`; started in `CreateNetwork` after the
  bridge is up, stopped in `RemoveNetwork`.
- `lookup(netID, name)` returns the IP of an endpoint on that network whose
  `Names` contains the (lowercased, de-suffixed) query.
- `Gateway(netKey)` exposes a network's gateway for resolv.conf generation.
- `dns.go`: `dnsServer` binds udp+tcp on `<gateway>:53`; handler answers A
  queries from `lookup`, else forwards to upstreams. `upstreamServers()` parses
  `/etc/resolv.conf` (skip 127/8), fallback `8.8.8.8:53`,`1.1.1.1:53`.

### internal/runtime

- `CreateContainer`: when `NetworkMode` resolves to a user-defined network,
  write `/run/comb/dns/<id>/resolv.conf` (`nameserver <gw>`, `options ndots:0`)
  and add an OCI bind mount to `/etc/resolv.conf`.
- `setupNetworking` / `ConnectNetwork`: pass `[name, shortID]` into `Attach`.
- Cleanup the per-container resolv dir on `RemoveContainer`.

## Testing

- Mock: resolver unit test (`lookup`, upstream parsing) — pure, no root.
- Live: `TestEmbeddedDNS` — two containers on a user network; the second
  resolves the first by name and connects.
- Catalogue + baseline + docs updated; gate stays green.

## Risks

- Binding `:53` could clash with a host service on a bridge IP (unlikely);
  failures are logged and degrade gracefully (no discovery, bridge still works).
- resolv.conf bind-mount requires the file to exist at start (written at create).
