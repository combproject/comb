# GLX

**GLX** é um daemon de containers compatível com Docker, construído sobre
[containerd](https://containerd.io), com uma camada opcional de clustering
nativa chamada **Hive** (gossip + Raft + scheduler). O objetivo do projeto é
ser uma alternativa **100% open source** ao Docker Engine + Docker Swarm,
falando a mesma API para que as ferramentas existentes (`docker` CLI,
`docker compose`, bibliotecas SDK) funcionem sem modificação.

> **Status:** `v0.1.0` — em desenvolvimento ativo. O núcleo (containers,
> imagens, build, exec, stats) já funciona via `docker` CLI contra o socket do
> `glxd`. Networking, volumes persistentes e orquestração ainda têm lacunas
> importantes — veja [docs/COMPATIBILITY.md](docs/COMPATIBILITY.md) e
> [docs/ROADMAP.md](docs/ROADMAP.md).

---

## Por que GLX?

| | Docker | GLX |
|---|---|---|
| Licença / governança | Engine OSS + camadas comerciais (Docker Desktop, etc.) | 100% open source, sem componentes proprietários |
| Engine de container | dockerd + containerd | `glxd` fino sobre containerd |
| Build | BuildKit (integrado) | BuildKit embarcado |
| Orquestração | Swarm (integrado) | **Hive** — gossip + Raft + scheduler de bidding |
| API | Docker Engine API | **Mesma** Docker Engine API (v1.41) |
| CLI | `docker` | use o `docker` existente; `glx` nativo para cluster |

A premissa central: **não reinventamos a CLI nem a API.** Apontamos o seu
`docker` para o socket do `glxd` e tudo funciona, enquanto a camada Hive
substitui o Swarm por uma arquitetura de cluster mais moderna.

---

## Arquitetura em 30 segundos

```
┌──────────────┐     Docker Engine API (HTTP)      ┌─────────────────────────┐
│  docker CLI  │ ────────────────────────────────► │         glxd            │
│  compose/SDK │   unix:///run/glx/glxd.sock        │  ┌───────────────────┐  │
└──────────────┘                                    │  │ API (chi router)  │  │
                                                    │  ├───────────────────┤  │
                                                    │  │ runtime (containerd) │
                                                    │  │ build  (BuildKit) │  │
                                                    │  │ Hive   (cluster)  │  │
                                                    │  └─────────┬─────────┘  │
                                                    └────────────┼────────────┘
                                                                 ▼
                                                          ┌─────────────┐
                                                          │ containerd  │ ──► runc / OCI
                                                          └─────────────┘
```

Detalhes completos em [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

---

## Pré-requisitos

- **Go 1.26+** (para compilar)
- **containerd** rodando e acessível em `/run/containerd/containerd.sock`
- **runc** (ou outro runtime OCI configurado no containerd)
- Linux com **cgroup v2** (recomendado)

---

## Build & instalação

```bash
make build          # gera bin/glxd e bin/glx
make install        # instala em /usr/local/bin (requer root)

# Alvos auxiliares
make test           # testes unitários
make test-integration
make lint           # golangci-lint
make fmt
make tidy
```

---

## Uso rápido

### 1. Suba o daemon

```bash
sudo glxd serve --log-level info
# ou apenas: sudo glxd   (serve é o comando padrão)
```

Por padrão o daemon escuta em `unix:///run/glx/glxd.sock`.

### 2. Aponte o Docker CLI para o GLX

```bash
export DOCKER_HOST=unix:///run/glx/glxd.sock

docker version
docker pull alpine
docker run -d --name web alpine sleep 1000
docker ps
docker exec -it web sh
docker logs web
docker build -t myapp .
```

### 3. (Opcional) Habilite o cluster Hive

```toml
# /etc/glx/glxd.toml
[cluster]
enabled = true
api_addr = "192.168.1.10:2375"
seeds = ["192.168.1.11:7946"]   # vazio = bootstrap de nó único
```

```bash
glx cluster status
glx node ls
glx service ls
```

> A camada de cluster está em **Fase 3** e ainda é parcial — veja o roadmap.

---

## Documentação

| Documento | Conteúdo |
|---|---|
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Componentes internos, fluxo de dados, camada Hive |
| [docs/API.md](docs/API.md) | Endpoints da Docker Engine API expostos |
| [docs/CONFIGURATION.md](docs/CONFIGURATION.md) | Arquivo de config, variáveis de ambiente, diretórios |
| [docs/COMPATIBILITY.md](docs/COMPATIBILITY.md) | Matriz de compatibilidade com Docker (o que falta) |
| [docs/ROADMAP.md](docs/ROADMAP.md) | Plano de implementação para chegar a 100% |

---

## Estrutura do repositório

```
cmd/
  glxd/        # daemon (entry point principal)
  glx/         # CLI nativa (comandos de cluster)
internal/
  api/         # servidor HTTP compatível com Docker + handlers + middleware
  runtime/     # interface Runtime + implementação sobre containerd
  build/       # worker BuildKit embarcado
  cluster/     # camada Hive: gossip, raft, scheduler, proxy
  config/      # carregamento de configuração (Viper/TOML)
  events/      # barramento de eventos in-process (SSE)
  store/       # tipos de estado de cluster persistidos via Raft
pkg/
  hijack/      # upgrade HTTP 101 para exec/attach
  streamio/    # protocolo multiplexado de stream do Docker
  version/     # constantes de versão
test/
  integration/ # testes de integração da API
```

---

## Licença

Licenciado sob a [Apache License 2.0](LICENSE) — compatível com o ecossistema
containerd/Docker e amigável a contribuições e uso comercial.
