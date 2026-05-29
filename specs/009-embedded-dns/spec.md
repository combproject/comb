# Feature 009 — Embedded DNS for user-defined networks

## Summary

Give containers on user-defined bridge networks (feature 008) automatic
name-based service discovery, like Docker. A container can reach a sibling by
its container name (or short id) instead of a hardcoded IP. Today containers
have no working `/etc/resolv.conf` injection at all, so neither name discovery
nor external DNS works reliably. This feature adds a small embedded DNS resolver
bound to each user-defined network's gateway, configures the containers'
`resolv.conf` to use it, and forwards non-local queries upstream.

## Functional requirements

- **FR-009-001**: A container started with `--network <user-net>` gets
  `/etc/resolv.conf` pointing at that network's gateway as its nameserver.
- **FR-009-002**: Querying the embedded resolver for a sibling container's name
  (or 12-char short id) attached to the same network returns that container's
  IPv4 address.
- **FR-009-003**: Names are scoped per network: a query only resolves containers
  attached to the same network that received it; unknown names are forwarded to
  the host's upstream resolvers (loopback stub resolvers excluded; public
  fallback used if none).
- **FR-009-004**: When a container is removed or disconnected from a network its
  name stops resolving on that network.
- **FR-009-005**: The default bridge and `host`/`none` modes are unchanged (no
  embedded discovery), preserving feature 006 behavior.

## Acceptance scenarios

- **TS-US09-001** (sibling by name): create a user network, run container `web`
  (a listener), run a second container that resolves `web` and connects to it —
  resolution returns `web`'s IP on the network.
- **TS-US09-002** (external forwarding): a container on a user network resolves a
  public name via the embedded resolver (forwarded upstream) without error.

## Out of scope

- DNS for the default bridge network (matches Docker: only user-defined nets get
  discovery).
- IPv6 / AAAA discovery records, SRV/PTR, network-scoped aliases beyond the
  container name and short id.
- Persisting the resolver across daemon restarts (covered with the network
  persistence work, feature 010).

## Architectural considerations

- A per-network embedded resolver (`github.com/miekg/dns`, already a transitive
  dependency) listens on `<gateway>:53` (udp+tcp). Name→IP comes from the live
  endpoint table in `internal/network.Manager`; endpoints carry the container
  name + short id. Unknown queries are proxied to upstreams parsed from the host
  `/etc/resolv.conf` (skipping `127.0.0.0/8`), falling back to public resolvers.
- `resolv.conf` is generated per container at create time and bind-mounted at
  `/etc/resolv.conf` via the OCI spec, only when the container's `NetworkMode`
  is a user-defined network.
