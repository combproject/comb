# Feature 006 — Plan (Phase 1)

## Approach

CNI-free hand-rolled bridge (host has no `/opt/cni/bin`). Promote
`github.com/vishvananda/netlink` and `github.com/vishvananda/netns` to direct
deps. Port publishing via the system `iptables` binary.

## New package: `internal/network`

- `bridge.go` — `Manager`:
  - `NewManager(log)` + `Ensure()`: create/up bridge `comb0`, assign gateway
    `172.18.0.1/16`, enable `ip_forward`, add MASQUERADE + FORWARD accept rules.
  - `Attach(containerID, pid, requestedIP)`: IPAM allocate → veth pair → host
    side on bridge → peer moved into `/proc/<pid>/ns/net`, renamed `eth0`, IP +
    default route assigned (via `netlink.NewHandleAt(ns)`).
  - `PublishPorts(containerID, bindings)`: iptables DNAT (PREROUTING + OUTPUT
    LOCAL) + FORWARD accept per published port; recorded for teardown.
  - `Detach(containerID)`: remove port rules, delete host veth, release IP.
  - `Endpoint(containerID)`: expose IP/gw/mac/ports for inspect.
  - Simple in-memory IPAM over the /16.
- `iptables.go` — idempotent `ensureRule`/`deleteRule` wrappers (`-C` then
  `-A`/`-D`), port-key parsing.

## Runtime wiring (`internal/runtime`)

- `ContainerdRuntime` gains a `*network.Manager`, initialized best-effort in
  `NewContainerdRuntime` (networking disabled, non-fatal, if setup fails).
- `CreateContainer`: `NetworkMode=host` → `oci.WithHostNamespace(network)`;
  default/bridge/none keep the isolated netns.
- `StartContainer`: after `task.Start`, `setupNetworking` attaches the bridge
  endpoint and publishes ports for default/bridge mode.
- `StopContainer` / `RemoveContainer`: `Detach`.
- `containerToInfo`: populate `NetworkSettings` (IP/gw/mac/ports/networks) for
  running containers.

## API wiring

- `containerDetail` → `networkSettingsJSON(c.NetworkSettings)` surfaces the real
  IP, gateway, MAC, and published ports in `GET /containers/{id}/json`.

## Tests / docs

- Live tests `test/compat/networking_test.go`: bridge IP via inspect, port
  publishing reachability on `127.0.0.1`.
- Catalogue + baseline flip `PortBindings applied` / `NetworkMode applied` to
  pass; remove them from the fail-loudly list.
- Docs: `API.md`, `COMPATIBILITY.md`, `ROADMAP.md`.
