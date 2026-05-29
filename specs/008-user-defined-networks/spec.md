# Feature 008 — User-defined bridge networks

## Summary

Make the `/networks` API back real Linux bridges instead of an in-memory stub.
Today `POST /networks/create`, `connect`, and `disconnect` are no-ops and
`GET /networks` returns a hand-rolled map; only the implicit default bridge
(`comb0`, feature 006) is real. This feature lets users create isolated bridge
networks (`docker network create`), run containers on them
(`--network <name>`), and attach/detach running containers — the networking
primitive `docker compose` relies on. This is Phase 2 of the networking work in
`docs/ROADMAP.md`.

## Functional requirements

- **FR-008-001**: `GET /networks` lists the predefined networks (`bridge`,
  `host`, `none`) plus every user-defined network, each with its driver, scope,
  subnet/gateway, and attached containers.
- **FR-008-002**: `POST /networks/create` provisions a real bridge network
  (driver `bridge`) with its own subnet (auto-allocated from `172.19.0.0/16` as
  a `/24`, or an explicit `IPAM.Config[0].Subnet/Gateway`), returns its id, and
  is reachable for egress (MASQUERADE) unless `Internal` is set.
- **FR-008-003**: A container created with `HostConfig.NetworkMode=<name>` is
  attached to that network and receives an IP inside the network's subnet,
  reported via `GET /containers/{id}/json` `NetworkSettings.Networks[<name>]`.
- **FR-008-004**: `POST /networks/{id}/connect` attaches a running container to
  an additional network (a new `ethN` interface); `disconnect` removes it.
- **FR-008-005**: `DELETE /networks/{id}` removes a user-defined network and its
  bridge; predefined networks cannot be removed and a network with active
  endpoints is refused.
- **FR-008-006**: Network create/destroy emit `network` events on the bus.

## Acceptance scenarios

- **TS-US08-001** (list defaults): `GET /networks` always contains `bridge`,
  `host`, and `none`.
- **TS-US08-002** (lifecycle): create a bridge network, run a `sleep` container
  with `NetworkMode=<name>`, inspect → the container IP is within the network's
  advertised subnet and the network inspect lists the container; then disconnect
  succeeds.

## Out of scope

- Built-in DNS / service discovery by container name (embedded resolver).
- IPv6 networks, `overlay`/`macvlan`/`ipvlan` drivers, network aliases.
- Persisting user-defined networks across daemon restarts (in-memory for now;
  same constraint as features 006/007).
- Cross-host networking (Hive/swarm scope).

## Architectural considerations

- The `internal/network.Manager` is generalized from a single default bridge to
  a set of managed networks (`netDef`: id, name, bridge ifname `br-<id>`, subnet,
  gateway, per-network IPAM). The default bridge (`comb0`) and the `host`/`none`
  pseudo-networks are registered at `Ensure`.
- A container can hold multiple endpoints (`eth0`, `eth1`, …); only the primary
  (`eth0`) installs the default route and carries published ports.
- `ContainerdRuntime` exposes `CreateNetwork`/`ListNetworks`/`InspectNetwork`/
  `RemoveNetwork`/`ConnectNetwork`/`DisconnectNetwork`; handlers only translate
  Docker JSON ↔ runtime types. `connect` resolves the container's task PID to
  enter its netns, so it requires a running container.
