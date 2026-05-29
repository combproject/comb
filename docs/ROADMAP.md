# Roadmap — plano de implementação rumo a 100% Docker open source

Este documento traduz as lacunas de [COMPATIBILITY.md](COMPATIBILITY.md) em um
plano de execução por fases, com critérios de "pronto" e indicação dos arquivos
envolvidos.

Princípio orientador: **paridade prática primeiro.** Priorizamos o que
desbloqueia fluxos reais de `docker run` / `docker compose` antes de recursos de
nicho.

---

## Onde o projeto está hoje

- ✅ **Fase 0 — Núcleo de nó único:** containers, imagens, exec, logs, stats,
  cp via containerd. **Concluída** (com ressalvas em runtime options).
- ✅ **Fase 2 — Build:** BuildKit embarcado. **Concluída.**
- 🟡 **Fase 3 — Cluster Hive:** Raft + gossip + scheduler existem; endpoints e
  CLI parciais. **Em andamento.**
- ✅ **Fase 1 — Networking/Volumes:** volumes nomeados (002), bridge + port
  publishing (006), redes definidas pelo usuário (008), DNS embutido (009) e
  persistência de redes/volumes entre reinícios (010).

> Observação: a numeração das "fases" no código (Fase 1 = networks, Fase 2 =
> build, etc.) é histórica. O roadmap abaixo reorganiza por prioridade de
> entrega.

---

## Marco 1 — Paridade de runtime de nó único (`v0.2`)

**Objetivo:** `docker run` com rede e volumes funciona como no Docker.

### 1.1 Networking de container (bridge + IPAM) — ✅ feito (feature 006)
- ~~Criar bridge `comb0`, alocar subnet, configurar veth pairs e iptables para
  NAT e port publishing.~~ ✅ bridge hand-rolled via netlink + iptables DNAT
  (sem dependência de plugins CNI; `/opt/cni/bin` ausente no host alvo).
- ~~Aplicar `NetworkMode` (host/none/bridge) e `PortBindings` no start.~~ ✅
- Arquivos: `internal/network/` (bridge + IPAM + iptables),
  `internal/runtime/containers.go` (attach/detach + `NetworkSettings`).
- **Pronto quando:** ~~`docker run -p 8080:80` serve na porta do host~~ ✅.
- ~~**Fase 2:** redes definidas pelo usuário (`docker network create` com
  bridge real, `NetworkMode=<nome>`, connect/disconnect).~~ ✅ feito (feature 008):
  bridges `br-<id>` com `/24` de `172.19.0.0/16`, `--network <nome>`,
  connect/disconnect de containers em execução.
- ~~**DNS embutido** (resolução por nome de container).~~ ✅ feito (feature 009):
  resolver em `<gateway>:53` por rede, forward upstream para nomes externos.

### 1.2 Persistência de redes e volumes — ✅ feito (feature 010)
- ~~Substituir os mapas in-memory por um store persistente (arquivos JSON em
  `DataDir`).~~ ✅ redes em `DataDir/network/networks.json` (recarregadas e
  bridges/DNS reerguidos no boot); volumes em `DataDir/volumes/index.json`.
- Arquivos: `internal/network/persist.go`, `internal/api/handlers/volumes.go`.
- **Pronto quando:** ~~redes/volumes sobrevivem a restart do `combd`~~ ✅.

### 1.3 Volumes nomeados montáveis
- Mapear `Mounts`/volumes nomeados para mounts OCI em `CreateContainer`
  (hoje só `Binds` são tratados).
- Arquivos: `internal/runtime/containers.go`.
- **Pronto quando:** `docker run -v data:/var/lib/x` monta o volume nomeado.

### 1.4 Restart policy — ✅ feito (feature 007)
- ~~Implementar supervisão de containers com `--restart` (no/on-failure/always/
  unless-stopped).~~ ✅ watcher de exit por task no `ContainerdRuntime`, com
  backoff exponencial e `MaximumRetryCount` para `on-failure`; `docker stop`/`rm`
  suprimem a política até um start explícito.
- Arquivos: `internal/runtime/containers.go` (`watchExit`/`startTask`),
  `internal/runtime/containerd.go` (estado do supervisor).
- ~~**Pronto quando:** container com `--restart always` reinicia após crash.~~ ✅
- **Falta:** persistir estado de restart/manual-stop entre reinícios do daemon.

---

## Marco 2 — Interatividade e completude da API (`v0.3`)

**Objetivo:** experiência interativa e endpoints "secundários" completos.

- ~~**attach/exec streaming completo**, incluindo `attach/ws`.~~ ✅ feito (feature 012)
  - Arquivos: `internal/api/handlers/containers.go` (`AttachContainer*`),
    `internal/runtime/iobroker.go` (broker de IO), `internal/runtime/logs.go`
    (`AttachContainer`), `pkg/wsutil` (WebSocket), `pkg/streamio`, `pkg/hijack`.
- ~~**commit** real (snapshot → imagem).~~ ✅ feito (feature 005)
  - Arquivos: `internal/api/handlers/images.go` (`CommitContainer`),
    `internal/runtime/commit.go` (`CommitContainer`).
- ~~**export** de container (`GET /containers/{id}/export`).~~ ✅ feito (feature 005)
  - Arquivos: `internal/api/handlers/containers.go` (`ExportContainer`),
    `internal/runtime/commit.go` (`ExportContainer`).
- ~~**search** em registries e **distribution inspect** reais.~~ ✅ feito (feature 004).
- ~~**system/df** com dados reais (uso de imagens/containers/volumes).~~ ✅ feito
  (`internal/api/handlers/system.go` → `computeSystemDF`).
- ~~**build prune** real.~~ ✅ feito (feature 011)
  - Arquivos: `internal/build/builder.go` (`Prune`),
    `internal/api/handlers/swarm.go` (`BuildPrune`).
- **top** completo (listar processos do container, não só init).
- **Pronto quando:** `docker exec -it`, `docker commit`, `docker export`,
  `docker system df` funcionam de forma equivalente ao Docker.

---

## Marco 3 — Segurança e operação (`v0.4`)

**Objetivo:** expor o daemon com segurança.

- **TLS** no socket TCP (mTLS opcional), seguindo o modelo do Docker
  (`--tlsverify`, CA/cert/key).
- **Autenticação** real: conectar `middleware.Auth` à cadeia e suportar
  credenciais/registry login (`/auth`).
- Permissões de socket e hardening de defaults.
- Arquivos: `internal/api/middleware/auth.go`, `internal/api/server.go`,
  `internal/config`.
- **Pronto quando:** API TCP só responde com cert válido; pull de registry
  privado funciona.

---

## Marco 4 — Orquestração Hive completa (`v0.5`+)

**Objetivo:** substituir o Swarm com paridade funcional.

- **Proxy cross-node:** conectar `cluster/proxy` aos handlers para que qualquer
  nó atenda qualquer chamada (encaminhando ao nó dono do recurso).
  - Arquivos: `internal/cluster/proxy/`, `internal/api/handlers/*`.
- **Services completos:** create/update/rollback/scale, `service logs`
  agregados, health checks.
  - Arquivos: `internal/api/handlers/swarm.go`, `internal/cluster/`.
- **Corrigir o reconciler:** `startTask()` omite `ContainerConfig.ID` antes de
  `CreateContainer` — revisar para garantir IDs determinísticos.
  - Arquivos: `internal/cluster/` (reconciler).
- **secrets/configs** distribuídos via Raft + entrega aos containers.
- **Overlay network** multi-host (VXLAN) para comunicação entre nós.
- **Bidding distribuído por gossip** (Fase 4 do scheduler).
  - Arquivos: `internal/cluster/scheduler/arbiter.go`.
- **CLI `comb`:** implementar `cluster init/join/status`, `node ls`,
  `service ls/create/...` de verdade (hoje são placeholders).
  - Arquivos: `cmd/comb/main.go`.
- **Pronto quando:** subir um app multi-réplica em 3 nós, escalar, atualizar e
  sobreviver à queda de um nó — tudo via `docker`/`comb`.

---

## Trabalho transversal (contínuo)

- **Testes de conformidade:** rodar a suíte de integração do Moby contra o
  `combd`; adicionar testes de contrato por endpoint em `test/`.
- **Cobertura de testes:** runtime, build, exec/attach e reconciler hoje não têm
  testes.
- **Observabilidade:** métricas (Prometheus), tracing.
- **Documentação:** manter [COMPATIBILITY.md](COMPATIBILITY.md) sincronizado a
  cada marco.
- **Empacotamento:** systemd unit, pacotes `.deb`/`.rpm`, imagem de container.
- **LICENSE + CONTRIBUTING + governança** open source.

---

## Resumo visual

| Marco | Tema | Versão alvo | Desbloqueia |
|---|---|---|---|
| 1 | Networking + Volumes + Restart | `v0.2` | `docker run -p`, `compose` básico |
| 2 | Interatividade + API completa | `v0.3` | `exec -it`, `commit`, `export`, `df` |
| 3 | Segurança (TLS/auth) | `v0.4` | API remota segura, registries privados |
| 4 | Orquestração Hive | `v0.5+` | substituição do Swarm |
| ∞ | Conformidade + testes + packaging | contínuo | confiança e adoção |

**Caminho crítico para "Docker drop-in de nó único":** Marcos 1 → 2 → 3.
Concluídos esses três, o Comb cobre a esmagadora maioria dos fluxos de
`docker`/`docker compose` em nó único, restando a orquestração (Marco 4) para
paridade com Swarm.
