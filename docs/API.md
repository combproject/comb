# Referência da API

O `combd` expõe a **Docker Engine API v1.41** (mínima suportada: `1.24`). O
objetivo é compatibilidade direta com o `docker` CLI, `docker compose` e SDKs.

- **Transporte:** HTTP sobre socket Unix (`/run/comb/combd.sock`) e, opcionalmente,
  TCP (`listen_addr`).
- **Versionamento:** o prefixo `/v1.41/...` é aceito e removido pelo middleware
  `StripVersionPrefix`, então `/containers/json` e `/v1.41/containers/json` são
  equivalentes.
- **Roteador:** definido em `internal/api/router.go`; handlers em
  `internal/api/handlers/`.

Legenda: ✅ funcional · 🟡 parcial · ⛔ stub/501. Detalhes de cada lacuna em
[COMPATIBILITY.md](COMPATIBILITY.md).

---

## Sistema

| Método | Rota | Handler | Status |
|---|---|---|---|
| GET/HEAD | `/_ping` | `Ping` | ✅ |
| GET | `/version` | `Version` | ✅ |
| GET | `/info` | `Info` | ✅ |
| GET | `/system/df` | `SystemDF` | ✅ |
| GET | `/events` | `Events` (SSE) | ✅ |

## Containers

| Método | Rota | Handler | Status |
|---|---|---|---|
| GET | `/containers/json` | `ListContainers` | ✅ |
| POST | `/containers/create` | `CreateContainer` | 🟡 |
| POST | `/containers/prune` | `PruneContainers` | ✅ |
| GET | `/containers/{id}/json` | `InspectContainer` | ✅ |
| GET | `/containers/{id}/top` | `TopContainer` | 🟡 |
| GET | `/containers/{id}/logs` | `ContainerLogs` | 🟡 |
| GET | `/containers/{id}/changes` | `ContainerChanges` | 🟡 |
| GET | `/containers/{id}/export` | `ExportContainer` | ✅ |
| GET | `/containers/{id}/stats` | `ContainerStats` | ✅ |
| POST | `/containers/{id}/resize` | `ResizeContainerTTY` | ✅ |
| POST | `/containers/{id}/start` | `StartContainer` | ✅ |
| POST | `/containers/{id}/stop` | `StopContainer` | ✅ |
| POST | `/containers/{id}/restart` | `RestartContainer` | ✅ |
| POST | `/containers/{id}/kill` | `KillContainer` | ✅ |
| POST | `/containers/{id}/update` | `UpdateContainer` | 🟡 |
| POST | `/containers/{id}/rename` | `RenameContainer` | ✅ |
| POST | `/containers/{id}/pause` | `PauseContainer` | ✅ |
| POST | `/containers/{id}/unpause` | `UnpauseContainer` | ✅ |
| POST | `/containers/{id}/attach` | `AttachContainer` | ✅ |
| GET | `/containers/{id}/attach/ws` | `AttachContainerWS` | ✅ |
| POST | `/containers/{id}/wait` | `WaitContainer` | ✅ |
| DELETE | `/containers/{id}/` | `RemoveContainer` | ✅ |
| GET | `/containers/{id}/archive` | `GetContainerArchive` | ✅ |
| PUT | `/containers/{id}/archive` | `ExtractToContainer` | ✅ |
| HEAD | `/containers/{id}/archive` | `HeadContainerArchive` | ✅ |
| POST | `/containers/{id}/exec` | `CreateExec` | ✅ |

> `CreateContainer` é 🟡 porque aplica imagem, cmd/entrypoint, env, workdir,
> user, capabilities, privileged, readonly rootfs, bind mounts e limites de
> recurso — mas **ainda não** port bindings, restart policy, network mode, DNS,
> tmpfs, sysctls nem volumes nomeados.

## Exec

| Método | Rota | Handler | Status |
|---|---|---|---|
| POST | `/exec/{id}/start` | `StartExec` | ✅ |
| POST | `/exec/{id}/resize` | `ResizeExec` | ✅ |
| GET | `/exec/{id}/json` | `InspectExec` | ✅ |

## Imagens

| Método | Rota | Handler | Status |
|---|---|---|---|
| GET | `/images/json` | `ListImages` | ✅ |
| POST | `/images/create` | `CreateImage` (pull) | ✅ |
| POST | `/images/load` | `LoadImage` | ✅ |
| GET | `/images/search` | `SearchImages` | ⛔ |
| POST | `/images/prune` | `PruneImages` | ✅ |
| GET | `/images/get` | `SaveImages` | ✅ |
| GET | `/images/{name}/json` | `InspectImage` | ✅ |
| GET | `/images/{name}/history` | `ImageHistory` | ✅ |
| POST | `/images/{name}/push` | `PushImage` | ✅ |
| POST | `/images/{name}/tag` | `TagImage` | ✅ |
| DELETE | `/images/{name}/` | `RemoveImage` | ✅ |
| GET | `/images/{name}/get` | `SaveImage` | ✅ |
| POST | `/commit` | `CommitContainer` | ✅ |
| GET | `/distribution/{name}/json` | `DistributionInspect` | ⛔ |

## Networks

| Método | Rota | Handler | Status |
|---|---|---|---|
| GET | `/networks` | `ListNetworks` | ✅ |
| POST | `/networks/create` | `CreateNetwork` | ✅ |
| POST | `/networks/prune` | `PruneNetworks` | ✅ |
| GET | `/networks/{id}` | `InspectNetwork` | ✅ |
| DELETE | `/networks/{id}` | `RemoveNetwork` | ✅ |
| POST | `/networks/{id}/connect` | `ConnectNetwork` | ✅ |
| POST | `/networks/{id}/disconnect` | `DisconnectNetwork` | ✅ |

> Estado in-memory; sem efeito real de rede. Veja roadmap Marco 1.

## Volumes

| Método | Rota | Handler | Status |
|---|---|---|---|
| GET | `/volumes` | `ListVolumes` | 🟡 |
| POST | `/volumes/create` | `CreateVolume` | 🟡 |
| POST | `/volumes/prune` | `PruneVolumes` | 🟡 |
| GET | `/volumes/{name}` | `InspectVolume` | 🟡 |
| DELETE | `/volumes/{name}` | `RemoveVolume` | 🟡 |

## Build

| Método | Rota | Handler | Status |
|---|---|---|---|
| POST | `/build` | `Build` | ✅ |
| POST | `/build/prune` | `BuildPrune` | ✅ |

## Swarm / Hive

| Método | Rota | Handler | Status |
|---|---|---|---|
| GET | `/swarm` | `SwarmInspect` | 🟡 |
| POST | `/swarm/init` | `SwarmInit` | 🟡 |
| POST | `/swarm/join` | `SwarmJoin` | 🟡 |
| POST | `/swarm/leave` | `SwarmLeave` | 🟡 |
| GET | `/nodes` | `ListNodes` | 🟡 |
| GET | `/nodes/{id}` | `InspectNode` | 🟡 |
| POST | `/nodes/{id}/update` | `UpdateNode` | 🟡 |
| DELETE | `/nodes/{id}` | `DeleteNode` | 🟡 |
| GET | `/services` | `ListServices` | 🟡 |
| POST | `/services/create` | `CreateService` | 🟡 |
| GET | `/services/{id}` | `InspectService` | 🟡 |
| POST | `/services/{id}/update` | `UpdateService` | ⛔ |
| DELETE | `/services/{id}` | `DeleteService` | 🟡 |
| GET | `/services/{id}/logs` | `ServiceLogs` | ⛔ |
| GET | `/tasks` | `ListTasks` | 🟡 |
| GET | `/tasks/{id}` | `InspectTask` | 🟡 |
| GET/POST/DELETE | `/secrets...` | Secret handlers | ⛔ |
| GET/POST/DELETE | `/configs...` | Config handlers | ⛔ |

## Plugins

| Método | Rota | Handler | Status |
|---|---|---|---|
| GET | `/plugins` | `ListPlugins` | ⛔ (vazio) |

---

## Streaming, hijack e eventos

- **Hijack HTTP 101** (`pkg/hijack`): usado por `attach`/`exec` interativos. O
  cliente envia `Upgrade: tcp` e o servidor assume a conexão crua.
- **WebSocket** (`pkg/wsutil`): `attach/ws` faz o handshake RFC 6455 e transporta
  o stdio cru (sem multiplexação), igual ao Docker (feature 012).
- **Stream multiplexado** (`pkg/streamio`): para `attach`/`exec` sem TTY, stdout
  e stderr são multiplexados em frames sobre uma única conexão (mesmo formato do
  Docker); com TTY a conexão é crua.
- **Broker de IO** (`internal/runtime/iobroker.go`): captura stdout/stderr de
  cada container num arquivo de log (para `docker logs`) e distribui o stream ao
  vivo para os clientes de attach, repassando o stdin deles (feature 012).
- **SSE** (`/events`): eventos de ciclo de vida emitidos pelo `events.Bus`.

> **Nota (conformidade):** o middleware de logging (`internal/api/middleware/logging.go`)
> agora repassa `Flush` e `Hijack` ao `ResponseWriter` subjacente. Sem isso,
> `/events` (SSE) retornava `500` e `attach`/`exec` interativos falhavam o hijack
> quando passavam pela cadeia de middleware. O bug foi detectado pela suíte de
> conformidade — veja a seção abaixo.

## Conformidade

A compatibilidade com a Docker Engine API v1.41 é medida por uma suíte
automatizada (`test/compat`, gate em `make conformance`) e documentada em
[COMPATIBILITY.md](COMPATIBILITY.md). Especificação completa em
`specs/001-docker-api-conformance`.

## Autenticação

Atualmente **não há autenticação**: `middleware.Auth` é um no-op e não está na
cadeia de middleware. Não exponha `listen_addr` em redes não confiáveis até o
Marco 3 do [roadmap](ROADMAP.md) (TLS + auth).

## Exemplos

```bash
export DOCKER_HOST=unix:///run/comb/combd.sock

# chamadas diretas via curl no socket
curl --unix-socket /run/comb/combd.sock http://localhost/_ping
curl --unix-socket /run/comb/combd.sock http://localhost/version
curl --unix-socket /run/comb/combd.sock http://localhost/containers/json?all=1
```
