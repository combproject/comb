# Configuração

O `glxd` é configurado por (em ordem de precedência):

1. **Flags** de linha de comando
2. **Variáveis de ambiente** com prefixo `GLX_`
3. **Arquivo de configuração** TOML
4. **Defaults** internos

A configuração é carregada em `internal/config/config.go` via
[Viper](https://github.com/spf13/viper).

---

## Arquivo de configuração

Caminhos procurados automaticamente (nesta ordem), arquivo `glxd.toml`:

1. `/etc/glx/glxd.toml`
2. `$HOME/.glx/glxd.toml`
3. `./glxd.toml` (diretório atual)

Ou explicitamente:

```bash
glxd serve --config /caminho/para/glxd.toml
```

### Exemplo completo

```toml
# Diretório de dados do GLX (volumes, imagens, estado de cluster).
data_dir = "/var/lib/glx"

# Socket Unix onde a Docker Engine API é exposta.
socket_path = "/run/glx/glxd.sock"

# Endereço TCP opcional para a API (vazio = desabilitado).
# Atenção: ainda sem TLS — veja o roadmap (Marco 3).
listen_addr = ""

# Socket do containerd ao qual o glxd se conecta.
containerd_socket = "/run/containerd/containerd.sock"

# Nível de log: debug, info, warn, error.
log_level = "info"

[cluster]
# Habilita a camada de cluster Hive.
enabled = false

# ID único do nó. Vazio = gerado automaticamente (glx-<hex>).
node_id = ""

# Bind do gossip. Vazio = 0.0.0.0:<bind_port>.
bind_addr = ""

# Porta do gossip (UDP). O Raft usa bind_port + 1 (TCP).
bind_port = 7946

# Endereço anunciado aos outros nós para gossip.
advertise_addr = ""

# Endereço HTTP que outros nós usam para alcançar a API deste nó.
api_addr = "192.168.1.10:2375"

# Nós seed para join. Vazio = bootstrap de cluster de nó único.
seeds = ["192.168.1.11:7946", "192.168.1.12:7946"]

# Diretório de dados do cluster. Vazio = {data_dir}/cluster.
data_dir = ""
```

---

## Referência de parâmetros

### Nível raiz

| Chave (TOML) | Env | Flag | Default | Descrição |
|---|---|---|---|---|
| `data_dir` | `GLX_DATA_DIR` | — | `/var/lib/glx` | Raiz de dados (volumes, imagens, cluster) |
| `socket_path` | `GLX_SOCKET_PATH` | — | `/run/glx/glxd.sock` | Socket Unix da API |
| `listen_addr` | `GLX_LISTEN_ADDR` | — | `""` (off) | Endereço TCP da API |
| `containerd_socket` | `GLX_CONTAINERD_SOCKET` | — | `/run/containerd/containerd.sock` | Socket do containerd |
| `log_level` | `GLX_LOG_LEVEL` | `--log-level` | `info` | `debug`/`info`/`warn`/`error` |
| — | — | `--config` | (busca padrão) | Caminho do arquivo de config |

### Seção `[cluster]`

| Chave (TOML) | Env | Default | Descrição |
|---|---|---|---|
| `cluster.enabled` | `GLX_CLUSTER_ENABLED` | `false` | Liga a camada Hive |
| `cluster.node_id` | `GLX_CLUSTER_NODE_ID` | auto (`glx-<hex>`) | ID do nó |
| `cluster.bind_addr` | `GLX_CLUSTER_BIND_ADDR` | `""` → `0.0.0.0` | Bind do gossip |
| `cluster.bind_port` | `GLX_CLUSTER_BIND_PORT` | `7946` | Porta gossip (UDP); Raft = +1 |
| `cluster.advertise_addr` | `GLX_CLUSTER_ADVERTISE_ADDR` | `""` | Endereço anunciado |
| `cluster.api_addr` | `GLX_CLUSTER_API_ADDR` | `""` | API alcançável por outros nós |
| `cluster.seeds` | `GLX_CLUSTER_SEEDS` | `[]` | Seeds para join |
| `cluster.data_dir` | `GLX_CLUSTER_DATA_DIR` | `{data_dir}/cluster` | Dados do cluster |

---

## Diretórios criados

`EnsureDirs()` cria na inicialização (permissão `0700`):

- `{data_dir}` — ex.: `/var/lib/glx`
- `{data_dir}/volumes` — volumes locais
- `{data_dir}/images` — dados auxiliares de imagem
- diretório de `socket_path` — ex.: `/run/glx`
- `{cluster.data_dir}` — se o cluster estiver habilitado

---

## Variáveis de ambiente do cliente

Para usar o `docker` CLI contra o GLX:

```bash
export DOCKER_HOST=unix:///run/glx/glxd.sock
# ou, se listen_addr estiver configurado:
export DOCKER_HOST=tcp://127.0.0.1:2375
```

---

## Portas de rede (cluster)

| Porta | Protocolo | Uso |
|---|---|---|
| `7946` | UDP/TCP | Gossip (memberlist) |
| `7947` | TCP | Raft (`bind_port + 1`) |
| `api_addr` | TCP | API HTTP para comunicação entre nós |

Garanta que essas portas estejam liberadas no firewall entre os nós do cluster.
