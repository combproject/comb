# Plan — Feature 008: User-defined bridge networks

## Technical context

- Builds on feature 006 (`internal/network` bridge/veth/iptables + userland proxy).
- Stack: Go 1.26, `vishvananda/netlink` + `netns`, `iptables` shell-out,
  `go-chi/chi v5` router, existing `events.Bus`.
- No new module dependencies.

## Design

### internal/network (generalize Manager)

- Replace the single-bridge fields with `nets map[string]*netDef` (by id),
  `byName map[string]string`, and `endpoints map[string][]*Endpoint`.
- `netDef`: id, name, driver, bridge ifname, `*net.IPNet`, gateway, internal
  flag, options/labels, created, per-network `used` IPAM set.
- `Ensure()` sets up the default bridge (`comb0`, `bridge`) and registers the
  `host`/`null` pseudo-networks; enables `ip_forward` once.
- `setupBridge(nd)` factors out bridge create/up + gateway addr + route_localnet
  + MASQUERADE/FORWARD (skipping MASQUERADE for `Internal`).
- `CreateNetwork(opts)`: validate name uniqueness + driver `bridge`; allocate a
  `/24` from `172.19.0.0/16` (or honor explicit subnet/gateway); `br-<id12>`.
- `Attach(containerID, netKey, pid, ip)`: resolve network, pick `ethN` by
  existing endpoint count, build veth, configure in netns (default route only on
  `eth0`), append endpoint.
- `DetachNetwork`, `RemoveNetwork` (refuse predefined / busy), `ListNetworks`,
  `InspectNetwork`, `Endpoints`.
- `PublishPorts` operates on the primary endpoint (`eth0`).

### internal/runtime

- New `runtime.CreateNetworkRequest` / `NetworkSummary` / `NetworkEndpoint`
  types and six `Runtime` methods delegating to the Manager
  (`internal/runtime/networks.go`).
- `setupNetworking` maps `NetworkMode` → network key (`""`/`default`/`bridge` →
  default; `host`/`none` skip).
- `containerToInfo` renders all endpoints into `NetworkSettings.Networks`.

### internal/api/handlers

- Rewrite `networks.go` to call the runtime; map Docker JSON
  (`IPAM.Config`, `EndpointConfig.IPAMConfig.IPv4Address`, `Container`, `Force`).
- Emit `network` create/destroy events; `PruneNetworks` removes idle
  user-defined networks.

## Testing

- Mock: `TestListNetworksDefaults` (bridge/host/none present).
- Live: `TestUserDefinedNetwork` (create → run on net → IP in subnet → inspect
  lists container → disconnect).
- Catalogue + baseline updated; `conformancegate` must stay green.

## Risks

- Requires root + netlink/iptables; live tests degrade to `env` in mock mode.
- In-memory state: networks vanish on daemon restart (documented out of scope).
