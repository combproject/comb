# Architectural Decisions — comb

> Manually maintained for comb's Go stack (Go + containerd + BuildKit + Hive). This file is the source of truth — edit it directly; do **not** regenerate via `specforge decisions` / `specforge init`.

**Stack**: go-containerd-daemon (Go 1.26 · containerd · BuildKit · Hive)

### Caching

- **Decision**: IN-MEMORY (limited)
- **Justification**: No external cache (Redis/etc.). Hot lookups (container/image metadata) come from containerd; comb keeps small in-memory maps for networks/volumes today. These maps are a known limitation (lost on restart) and are slated to move to persistent local stores — not to a distributed cache.

### Message Queues

- **Decision**: NO (uses gossip + Raft instead)
- **Justification**: No external broker (Kafka/RabbitMQ/NATS). Cross-node coordination uses the Hive layer: `hashicorp/memberlist` (gossip/SWIM) for membership and `hashicorp/raft` for replicated state/commands. A general-purpose MQ would duplicate this.

### Event Streaming

- **Decision**: YES (in-process bus + SSE)
- **Justification**: Required for Docker API parity. `events.Bus` is an in-process pub/sub feeding `GET /events` (Server-Sent Events) so `docker events` works. Gossip additionally streams membership events internally. No external streaming platform is used.

### Background Jobs / Long-Running Loops

- **Decision**: YES
- **Justification**: The daemon runs background loops by design: the Hive **reconciler** (`StartReconciler`) converges desired vs. actual task state, the gossip watcher syncs membership, log "follow" polling, and a planned **restart-policy supervisor** (roadmap Marco 1). These are goroutines with `context` lifecycles, not an external scheduler.

### Search

- **Decision**: NO (delegated)
- **Justification**: `docker search` against registries is currently a stub; image discovery is delegated to registries/containerd. No local full-text search engine is warranted for the daemon's own data.

### File / Object Storage

- **Decision**: YES (local + containerd snapshots)
- **Justification**: Persistence is inherent to a container engine. Images/layers/snapshots are stored by containerd; comb manages local **volumes** under `{data_dir}/volumes`, cluster state under `{data_dir}/cluster` (Raft + BoltDB), and the build context for BuildKit. No external/object store is required for the core daemon.

### API Style

- **Decision**: REST/HTTP (Docker Engine API v1.41)
- **Justification**: Must match Docker exactly. HTTP over a Unix socket (optionally TCP), with HTTP/101 hijack for interactive `exec`/`attach` and multiplexed streams. BuildKit uses gRPC internally only.

### Authentication Strategy

- **Decision**: NONE today → TLS/mTLS planned
- **Justification**: The `Auth` middleware is a no-op placeholder and the socket is currently unauthenticated (matches Docker's local-socket model). Before exposing the TCP listener, TLS (and mTLS for cluster/peer traffic) is required — see roadmap Marco 3.
