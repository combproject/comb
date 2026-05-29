# Compatibilidade com o Docker — onde estamos

Este documento responde à pergunta: **quão perto o Comb está de ser uma versão
100% open source do Docker?**

Resumo executivo: o Comb já cobre o **núcleo do Docker Engine de nó único**
(containers, imagens, build, exec, logs, stats, cp) com fidelidade boa, porque
delega ao containerd e ao BuildKit. Networking (bridge + port publishing +
redes definidas pelo usuário + DNS embutido) já funciona (features 006/008/009)
e redes/volumes agora **persistem entre reinícios** (feature 010); a
**orquestração** (Hive/Swarm) ainda é parcial.

Legenda: ✅ implementado · 🟡 parcial · ⛔ stub/ausente

---

## Estimativa de cobertura

| Domínio | Cobertura aprox. | Observação |
|---|---|---|
| Ciclo de vida de containers | ~95% | restart policy, port bindings e network mode aplicados (features 006/007) |
| Imagens & registry | ~95% | `commit` real (feature 005); falta poda de build |
| Build | ~95% | BuildKit embarcado; `build prune` real (feature 011) |
| Exec / attach / logs | ~95% | Streaming completo: hijack TTY-aware + WebSocket; logs capturados (feature 012) |
| Stats / cp / inspect | ~90% | Sólido (cgroup v2) |
| Networking | ~90% | Bridge + port publishing (006) + redes definidas pelo usuário (008) + DNS embutido (009); persistido no restart (010) |
| Volumes | ~80% | Volumes nomeados montam, persistem dados e sobrevivem ao restart (features 002/010) |
| Eventos / system | ~80% | `/events` SSE ok; `system/df` agregando dados reais |
| Orquestração (Swarm/Hive) | ~35% | Raft + scheduler existem; muitos endpoints stub |
| Segredos / configs | ~10% | Stubs |
| Plugins | 0% | Stub vazio |
| Autenticação / TLS | 0% | Middleware no-op |
| **Geral (nó único)** | **~70%** | Utilizável para dev/CI com ressalvas |
| **Geral (com cluster)** | **~45%** | Ainda experimental |

> Os percentuais são estimativas qualitativas baseadas na leitura do código,
> não em uma suíte de conformidade. Veja "Como medir conformidade" no fim.

---

## Containers

| Recurso Docker | Status | Detalhe |
|---|---|---|
| create / start / stop / kill / restart | ✅ | via containerd |
| remove / rename / pause / unpause | ✅ | |
| wait / resize TTY | ✅ | |
| inspect / list (`docker ps`) | ✅ | com filtros |
| stats (`docker stats`) | ✅ | cgroup v2, fallback `/proc` |
| logs (`docker logs`) | 🟡 | lê arquivo de log do containerd; follow por polling |
| exec | ✅ | via `task.Exec`; hijack com framing TTY-aware (feature 012) |
| attach | ✅ | broker de IO: streaming ao vivo de stdout/stderr + stdin (feature 012) |
| attach via WebSocket | ✅ | `AttachContainerWS` faz handshake RFC 6455 e transporta stdio cru (feature 012) |
| logs | ✅ | stdout/stderr capturados em arquivo pelo broker de IO (feature 012) |
| `docker cp` (archive) | ✅ | via `/proc/<pid>/root` |
| top (`docker top`) | 🟡 | stub: retorna apenas o PID do init |
| commit | ✅ | diff de snapshot → nova layer + manifesto (feature 005) |
| export | ✅ | tar do rootfs via temp mount (feature 005) |
| changes | 🟡 | |
| **port publishing (`-p`)** | ✅ | DNAT via iptables (feature 006) |
| **restart policy (`--restart`)** | ✅ | supervisor reinicia no/on-failure/always/unless-stopped (feature 007) |
| **network mode (`--network`)** | ✅ | `bridge`/`host`/`none` (feature 006) + redes definidas pelo usuário (feature 008) |
| DNS / extra hosts / tmpfs / sysctls | ⛔ | parseados, **não aplicados** |
| volumes nomeados (`-v name:/path`) | ✅ | resolvidos e montados; auto-criados (feature 002) |
| `docker run <short-ref>` | ✅ | ref curta resolvida para `docker.io/library/...:tag` (feature 003) |
| bind mounts (`-v /host:/ctr`) | ✅ | |
| limites de recurso (`--memory`, `--cpus`) | ✅ | via OCI/cgroup v2 |
| capabilities / privileged / readonly rootfs | ✅ | |

## Imagens

| Recurso | Status | Detalhe |
|---|---|---|
| pull / push | ✅ | via containerd |
| list / inspect / history | ✅ | |
| tag / remove / prune | ✅ | |
| load / save | ✅ | |
| search (`docker search`) | ✅ | consulta Docker Hub (feature 004) |
| distribution inspect | ✅ | descriptor + plataformas via resolver (feature 004) |

## Build

| Recurso | Status | Detalhe |
|---|---|---|
| `docker build` | ✅ | BuildKit embarcado, frontend `dockerfile.v0` |
| cache / multi-stage | ✅ | herdado do BuildKit |
| build prune | ✅ | poda o cache do BuildKit (`all`/`keep-storage`/`filters.until`) (feature 011) |

## Networking

| Recurso | Status | Detalhe |
|---|---|---|
| list / create / inspect / remove | ✅ | bridges reais via netlink (feature 008); **persistido** em `DataDir/network/networks.json` (feature 010) |
| redes default (bridge/host/none) | ✅ | bridge `comb0` real; `host`/`none` aplicados (feature 006) |
| redes definidas pelo usuário (`docker network create`) | ✅ | bridge `br-<id>` + `/24` de `172.19.0.0/16`; `--network <nome>` (feature 008) |
| connect / disconnect | ✅ | attach/detach de container em execução (`ethN`) (feature 008) |
| DNS embutido (descoberta por nome) | ✅ | resolver em `<gateway>:53` resolve nomes de containers da rede + forward upstream (feature 009) |
| bridge real + IPAM | ✅ | bridge `comb0` (172.18.0.0/16) hand-rolled via netlink (feature 006) |
| port publishing (`-p`) | ✅ | DNAT via iptables (feature 006) |
| overlay (multi-host) | ⛔ | ausente |

## Volumes

| Recurso | Status | Detalhe |
|---|---|---|
| create / list / inspect / remove | 🟡 | cria diretório em `{DataDir}/volumes/`; estado in-memory |
| montar volume nomeado em container | ✅ | `Binds` e `Mounts` (type volume) resolvidos para `_data` |
| volume drivers / plugins | ⛔ | ausente |

## Sistema & eventos

| Recurso | Status | Detalhe |
|---|---|---|
| `_ping` / `version` / `info` | ✅ | |
| `events` (SSE) | ✅ | |
| `system/df` | ✅ | agrega imagens/containers/volumes (formato Docker df) |
| auth / login registry | ⛔ | sem fluxo de credenciais |

## Orquestração (Swarm ↔ Hive)

| Recurso | Status | Detalhe |
|---|---|---|
| consenso de estado (Raft) | ✅ | hashicorp/raft + BoltDB |
| descoberta de nós (gossip) | ✅ | memberlist/SWIM |
| scheduler / placement | 🟡 | Spread/Binpack, constraints; bidding distribuído é Fase 4 |
| reconciler de tasks | 🟡 | existe; `startTask` tem risco de bug (ID omitido) |
| services create / list / inspect | 🟡 | |
| service update / logs | ⛔ | not found |
| nodes ls / inspect / update / rm | 🟡 | |
| tasks ls / inspect | 🟡 | |
| secrets / configs | ⛔ | stubs ("cluster mode not enabled") |
| proxy cross-node de API | ⛔ | implementado em `cluster/proxy`, **não conectado** |
| CLI `comb cluster/node/service` | ⛔ | placeholders "Phase 3" |

## Segurança / operação

| Recurso | Status | Detalhe |
|---|---|---|
| autenticação da API | ⛔ | `middleware.Auth` é no-op, fora da cadeia |
| TLS no socket TCP | ⛔ | ausente |
| plugins | ⛔ | `GET /plugins` vazio |

---

## O que falta para "100% Docker" (nó único)

Em ordem de impacto para paridade prática no dia a dia:

1. ~~**Networking de container real** (bridge + IPAM + port publishing)~~ ✅
   (feature 006), ~~**redes definidas pelo usuário**~~ ✅ (feature 008) e
   ~~**DNS embutido**~~ ✅ (feature 009: resolução por nome de container nas
   redes definidas pelo usuário).
2. ~~**Volumes nomeados montáveis**~~ ✅ (feature 002) e ~~**persistência de
   redes/volumes entre reinícios**~~ ✅ (feature 010: store JSON em `DataDir`,
   recarregado no boot).
3. ~~**Restart policy** aplicada na criação.~~ ✅ (feature 007); falta
   persistência do estado de restart entre reinícios do daemon.
4. ~~**attach/exec com streaming completo** (incl. WebSocket).~~ ✅ (feature 012:
   broker de IO + handshake WebSocket + framing TTY-aware).
5. ~~`build prune` (poda do cache de build).~~ ✅ (feature 011: poda real do
   cache do BuildKit embarcado).
6. **Autenticação + TLS** para expor a API com segurança.

## O que falta para "100% Swarm" (cluster)

1. Conectar o **proxy cross-node** para que qualquer nó atenda qualquer chamada.
2. Completar **services** (update, rollback, logs agregados, escala).
3. **secrets/configs** reais e distribuídos.
4. **Overlay network** multi-host.
5. CLI `comb` funcional (sair dos placeholders).
6. Bidding distribuído por gossip (Fase 4).

---

## Como medir conformidade de verdade

A compatibilidade agora é **medida automaticamente** pela suíte de conformidade
(especificação em `specs/001-docker-api-conformance`):

- **Tier 1 (gating):** testes de contrato por endpoint em `test/compat/`,
  determinísticos, com `make conformance`. Geram um relatório
  (`.conformance/report.md`) classificando cada comportamento como
  `pass`/`partial`/`fail`/`env` e um gate de regressão
  (`test/conformance/baseline.json`).
- **Tier 2 (nightly):** subconjunto de integração do Moby + smoke de
  `docker compose` em `test/conformance/` (`make conformance-upstream`).

Recomendações adicionais para validação manual:

- Comparar respostas de endpoint contra a
  [Engine API v1.41 spec](https://docs.docker.com/engine/api/v1.41/) (OpenAPI).
- Validar com **`docker compose`** em aplicações reais contra um `combd` ao vivo.

> **Correção recente:** o middleware de logging não repassava `Flush`/`Hijack`,
> o que quebrava `/events` (SSE) e `attach`/`exec` interativos por trás da cadeia
> de middleware. Corrigido; as marcações ✅ de eventos e 🟡 de attach/exec agora
> refletem o comportamento real.

O plano de fechamento das lacunas restantes está em [ROADMAP.md](ROADMAP.md).
