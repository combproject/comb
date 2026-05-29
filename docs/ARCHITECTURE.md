# Arquitetura do GLX

Este documento descreve os componentes internos do GLX, como eles se conectam
e as decisões de design. Para a comparação com o Docker e o que ainda falta,
veja [COMPATIBILITY.md](COMPATIBILITY.md) e [ROADMAP.md](ROADMAP.md).

---

## Visão geral

O GLX é deliberadamente **fino**. Ele não reimplementa runtime de container,
gerenciamento de snapshots ou o protocolo de registry — tudo isso é delegado ao
**containerd**. O papel do `glxd` é:

1. Expor a **Docker Engine API** (v1.41) para que o `docker` CLI e SDKs
   funcionem sem alteração.
2. Traduzir requisições da API Docker em operações do containerd.
3. Embarcar um worker **BuildKit** para `docker build`.
4. Fornecer uma camada de cluster própria (**Hive**) como alternativa ao Swarm.

```
                   ┌───────────────────────────────────────────────┐
                   │                    glxd                         │
 docker CLI ─────► │  internal/api  (chi router + handlers)          │
 (Engine API)      │        │                                        │
                   │        ├──► internal/runtime ──► containerd ──► runc
                   │        ├──► internal/build   ──► BuildKit (gRPC) │
                   │        ├──► internal/events  (SSE bus)           │
                   │        └──► internal/cluster (Hive)              │
                   │                  ├── gossip  (memberlist/SWIM)   │
                   │                  ├── raft    (hashicorp/raft)    │
                   │                  ├── scheduler (bidding)         │
                   │                  └── proxy   (cross-node)        │
                   └───────────────────────────────────────────────┘
```

---

## Inicialização do daemon

Sequência em `cmd/glxd/main.go` → `runDaemon()`:

1. **Logger** — `zap` em modo produção, nível configurável.
2. **Config** — `config.Load()` lê TOML + env (`GLX_*`), aplica defaults.
3. **Diretórios** — `cfg.EnsureDirs()` cria `/var/lib/glx`, `volumes/`,
   `images/`, dir do socket.
4. **Runtime** — `runtime.NewContainerdRuntime()` conecta ao socket do
   containerd.
5. **Event bus + API server** — `events.NewBus()` e `api.NewServer()`.
6. **BuildKit** (opcional, não-fatal) — `build.New()`; em falha, `docker build`
   fica indisponível mas o daemon segue.
7. **Cluster** (opcional) — se `cluster.enabled`, sobe `cluster.New()`, faz
   `Join()` nos seeds e inicia o reconciler.
8. **Serve** — `srv.ListenAndServe()` no socket Unix (e TCP se configurado).

---

## Componentes

### `internal/api` — Servidor HTTP

- Roteador [chi](https://github.com/go-chi/chi) definido em `router.go`.
- Middlewares (em `internal/api/middleware`):
  - `StripVersionPrefix` — remove o prefixo `/v1.41/...` das URLs do Docker.
  - `APIVersion` — injeta cabeçalhos de versão.
  - `Logging` — log estruturado por requisição.
  - `Auth` — **placeholder**, ainda não conectado à cadeia de middleware.
- `handlers.Handler` concentra todos os handlers REST e depende de:
  `runtime.Runtime`, `events.Bus`, e opcionalmente `build.Builder` e
  `cluster.Cluster` (injetados via `SetBuilder`/`SetCluster`).
- Suporta **hijack HTTP 101** (`pkg/hijack`) para `attach`/`exec` interativos e
  o **protocolo multiplexado** de stream do Docker (`pkg/streamio`).

Referência completa de endpoints em [API.md](API.md).

### `internal/runtime` — Abstração sobre containerd

- Define a interface `Runtime` (`runtime.go`) que cobre todo o ciclo de vida:
  containers, exec, imagens, logs, stats e archive (`docker cp`).
- `ContainerdRuntime` (`containerd.go`) é a implementação concreta.
- Usa o namespace containerd `"glx"` para isolar objetos do GLX.
- Tradução de spec: `oci.WithImageConfig`, `WithProcessArgs`, `WithEnv`,
  `WithMounts`, capabilities, privileged, readonly rootfs, e limites de recurso
  (`withResources` → cgroup v2).
- Tipos de domínio espelham o Docker: `ContainerConfig`, `ContainerInfo`,
  `Stats`, `ImageInfo`, `ExecConfig`, etc.

**Operações implementadas:** create/start/stop/kill/restart/remove/pause/
unpause/rename/wait/resize, inspect/list, exec, logs, stats (cgroup v2 com
fallback em `/proc`), pull/push/list/inspect/remove/tag/load/save/history/prune
de imagens, e `docker cp` via `/proc/<pid>/root`.

> Atenção: várias opções de `ContainerConfig` (port bindings, restart policy,
> network mode, DNS, tmpfs, sysctls, volumes nomeados) são **parseadas pela API
> mas ainda não aplicadas** na spec OCI em `CreateContainer`. Veja
> [COMPATIBILITY.md](COMPATIBILITY.md).

### `internal/build` — BuildKit embarcado

- `build.Builder` sobe um worker BuildKit dentro do processo do `glxd`.
- Expõe um socket gRPC interno em `/run/glx/buildkit.sock`.
- `Build()` usa o frontend `dockerfile.v0`; `UnpackContext()` descompacta o
  contexto de build; `StreamDockerProgress()` converte o progresso para o
  formato esperado pelo `docker build`.
- Endpoint: `POST /build`.

### `internal/events` — Barramento de eventos

- `events.Bus` é um pub/sub in-process.
- Alimenta o endpoint `GET /events` (Server-Sent Events), usado por
  `docker events` e por clientes que observam o ciclo de vida.

### `internal/cluster` — Camada Hive

A alternativa ao Docker Swarm. Subcomponentes:

| Subpacote | Tecnologia | Papel |
|---|---|---|
| `gossip` | `hashicorp/memberlist` (SWIM) | Descoberta de nós e detecção de falhas (UDP, porta 7946) |
| `raft` | `hashicorp/raft` + BoltDB | Consenso e estado replicado do cluster (TCP, porta 7947) |
| `scheduler` | próprio | Colocação de tasks via *bidding* (estratégias Spread/Binpack) |
| `proxy` | `net/http/httputil` | Encaminhamento de requisições entre nós (**implementado, ainda não conectado**) |

Fluxo (`cluster.go`):

1. Sobe o gossip e anuncia metadados do nó (`NodeMeta` com `APIAddr`).
2. Sobe o Raft em `BindPort+1`; faz bootstrap se não houver seeds.
3. O líder registra os nós no estado Raft conforme eventos de gossip
   (`watchGossip` → `UpsertNode`, `AddVoter`).
4. O `Scheduler` + `Arbiter` decidem onde colocar réplicas de serviços
   (`PlaceService`).
5. O **reconciler** (`StartReconciler`) reconcilia o estado desejado (services/
   tasks no Raft) com o estado real via `runtime`.

O estado do cluster (`internal/store`) define `NodeSpec`, `ServiceSpec`,
`TaskPlacement`, `NetworkSpec`, `ClusterState` — todos serializados na FSM do
Raft.

### `internal/config` — Configuração

- Baseado em [Viper](https://github.com/spf13/viper); formato TOML.
- Defaults sensatos; override por arquivo, env (`GLX_*`) ou flags.
- Detalhes em [CONFIGURATION.md](CONFIGURATION.md).

### `pkg/` — Utilitários públicos

- `hijack` — implementa o upgrade `Connection: Upgrade` / HTTP 101 que o Docker
  usa para sessões interativas de `exec`/`attach`.
- `streamio` — frames do protocolo de stream multiplexado (stdout/stderr em uma
  única conexão).
- `version` — `Version = 0.1.0`, `APIVersion = 1.41`, `MinAPIVersion = 1.24`.

---

## Modelo de processos e portas

| Componente | Endereço padrão | Protocolo |
|---|---|---|
| API Docker (Unix) | `/run/glx/glxd.sock` | HTTP |
| API Docker (TCP) | `listen_addr` (desabilitado por padrão) | HTTP |
| BuildKit (interno) | `/run/glx/buildkit.sock` | gRPC |
| Gossip Hive | `:7946` | UDP |
| Raft Hive | `:7947` (`bind_port + 1`) | TCP |
| containerd | `/run/containerd/containerd.sock` | gRPC |

---

## Decisões de design

- **Delegar ao containerd:** evita reimplementar runtime, snapshots, GC de
  imagens e pull/push. Reduz a superfície de manutenção e herda o ecossistema
  OCI.
- **API idêntica ao Docker:** maximiza compatibilidade — nenhuma ferramenta
  precisa ser portada.
- **Hive em vez de Swarm:** Raft para estado consistente + gossip para
  escala/detecção de falhas + scheduler de bidding para colocação distribuída.
- **BuildKit embarcado:** builds modernos (cache, multi-stage) sem depender de
  um daemon externo.

---

## Limitações arquiteturais atuais

- Estado de **networks** e **volumes** é mantido em mapas **in-memory** —
  perdido a cada restart do daemon.
- **Networking de container** é um stub: não há CNI nem bridge real; port
  publishing e attach a redes não funcionam.
- O **proxy cross-node** existe mas não é chamado pelos handlers, então a API
  não é transparente entre nós ainda.
- O middleware de **autenticação** é um no-op.

Veja [ROADMAP.md](ROADMAP.md) para o plano de fechamento dessas lacunas.
