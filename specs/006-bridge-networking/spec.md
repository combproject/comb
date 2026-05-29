# Feature 006 — Bridge networking & port publishing

## Summary

Implement real container networking so that `docker run` containers get an IP on
a Linux bridge, can reach the outside world (NAT), and published ports
(`docker run -p hostPort:containerPort`) are reachable from the host. This is
the biggest remaining Docker compatibility blocker (Marco 1 in
`docs/ROADMAP.md`).

Today `PortBindings`, `NetworkMode`, and `NetworkingConfig` are parsed and
stored in the `comb.config` label but never applied; `/networks` is an
in-memory stub; there is no bridge, IPAM, veth, or iptables code.

## Scope (this feature = Phase 1)

- **Default bridge** `comb0` (`172.18.0.0/16`, gateway `172.18.0.1`) created at
  daemon start; IP forwarding + MASQUERADE configured.
- **Container attach** on start for `NetworkMode` in {``, `default`, `bridge`}:
  allocate an IP, create a veth pair, attach host side to `comb0`, move the peer
  into the container netns as `eth0`, assign IP + default route.
- **Port publishing**: apply `HostConfig.PortBindings` via iptables DNAT so the
  host port forwards to the container IP:port (TCP + UDP).
- **NetworkMode** `host` (share host netns) and `none` (no networking) honored.
- **Inspect**: populate `NetworkSettings` (IPAddress, Gateway, MacAddress,
  Ports, Networks["bridge"]).
- **Teardown** on stop/remove: release IP, remove veth + iptables rules.

## Out of scope (future phases)

- User-defined networks via `POST /networks/create` with real bridges
  (`NetworkMode=<name>`, connect/disconnect) — Phase 2.
- Embedded DNS / inter-container name resolution, `--link`, IPv6 — Phase 3.
- Persisting IPAM across daemon restarts (cluster/Raft overlay) — Marco 3.

## Functional requirements

- **FR-006-001**: A container started with default network mode receives a
  unique IPv4 from `172.18.0.0/16` and can reach external hosts (NAT egress).
- **FR-006-002**: `docker run -p H:C` makes the container's port `C` reachable
  on host port `H` (TCP and UDP), including from `127.0.0.1`.
- **FR-006-003**: `GET /containers/{id}/json` reports the real `IPAddress`,
  `Gateway`, `MacAddress`, and published `Ports` under `NetworkSettings`.
- **FR-006-004**: `NetworkMode=host` shares the host network namespace;
  `NetworkMode=none` leaves the container with only loopback.
- **FR-006-005**: Stopping/removing a container releases its IP and removes its
  veth + port-forwarding rules (no leaks).

## Acceptance scenarios

- **TS-006-001** (egress): run busybox doing an outbound TCP connect; assert the
  container got a `172.18.x.x` IP via inspect.
- **TS-006-002** (publish): run a container serving on a port with `-p`, then
  connect to the host port and read the expected response.
- **TS-006-003** (teardown): after removing the container, its IP is reusable
  and its iptables DNAT rule is gone.

## Architectural considerations

- **No CNI plugin dependency** (host has no `/opt/cni/bin`): hand-rolled bridge
  using `github.com/vishvananda/netlink` + `github.com/vishvananda/netns`, and
  port publishing by shelling out to `iptables`. Promote these (already indirect
  in `go.mod`) to direct dependencies.
- Network setup runs in the daemon (root). Bridge/IPAM/port state is in-memory
  for Phase 1 (rebuilt from running containers is a future improvement).
