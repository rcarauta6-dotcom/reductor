# Reductor

Framework de Engenharia Reversa (**Reversa**) + proxy **ContextGraph** para rotear o
OpenCode — instalado neste projeto.

| Parte | O que é | Onde vive |
|-------|---------|-----------|
| **Reversa** | Catálogo de skills de engenharia reversa, ideação, forward e migração | `.agents/skills/`, `AGENTS.md` |
| **ContextGraph** | Proxy leve em Go, OpenAI-compatível (JSON + SSE), multi-provedor e fail-open | `cmd/`, `internal/`, `bin/` |

## Pré-requisitos

- Go 1.22+ (`go version`)
- OpenCode (para a integração de roteamento)
- Chaves de API dos provedores (ex.: `9router`, `omniroute`)

## Início rápido (ContextGraph)

```bash
make build                          # gera bin/contextgraph
./bin/contextgraph init            # gera config.yaml de exemplo
./bin/contextgraph serve           # inicia o proxy em 127.0.0.1:8080
./bin/contextgraph status          # estado atual da integração
```

## Comandos CLI

| Comando | Descrição |
|---------|-----------|
| `init` | Gera `config.yaml` de exemplo |
| `serve` | Inicia o proxy OpenAI-compatível (`-c config.yaml`) |
| `start` | Menu interativo OpenCode ↔ Reversa (`-oc`, `-rev`, `-s`) |
| `setup-opencode` | Configura o OpenCode automaticamente para rotear pelo proxy |
| `teardown-opencode` | Remove a integração e restaura a config original do OpenCode |
| `status` | Mostra estado da integração e do proxy; grava `contextgraph-status.json` |

`CONTEXTGRAPH.md` tem a documentação detalhada do proxy (flags, rollback, compaction).

## Configuração (`config.yaml`)

| Campo | Significado |
|-------|------------|
| `provider` | Provedor ativo do proxy (`9router`, `omniroute`, `openai`, `anthropic`, `local`) |
| `base_url` | **Upstream** do provedor (ex.: `http://127.0.0.1:20128/v1` — a porta do gateway real) |
| `listen` | Endereço onde o proxy escuta (padrão `127.0.0.1:8080`) |
 | `keys` | Chaves de API por provedor |
 | `timeout_non_stream` / `timeout_stream` | Tempos máximos (padrão `30s` / `10m`) |
 | `reduce.*` | Bloco de redução determinística de contexto (abaixo) |

> ⚠️ `config.yaml` contém chaves de API: **não commitar** (já está no `.gitignore`).
> ⚠️ `base_url` nunca pode ser igual a `listen` — o proxy se encaminharia a si mesmo.
> Overrides por ambiente: `CG_PROVIDER`, `CG_BASE_URL`, `CG_LISTEN`, `CG_API_KEY`, `CG_<PROVIDER>_API_KEY`.

### Redução de contexto (`reduce`)

O proxy pode reduzir o payload de `messages` **antes** de enviar ao upstream,
protegendo o `system` e os últimos `keep_recent` turnos. Só corta quando o
prompt estimado (`chars/4`) passa de `threshold_tokens`. Sempre **fail-open**
(falha devolve o corpo original).

| Campo | Significado |
|-------|------------|
| `reduce.enabled` | Liga/desliga a redução |
| `reduce.mode` | Algoritmo: `smart` (padrão) ou `trunc` |
| `reduce.percent` | % do contexto antigo a abater (`0–95`) |
| `reduce.threshold_tokens` | Gatilho: só reduz acima deste tamanho |
| `reduce.keep_system` | Protege mensagens `system` |
| `reduce.keep_recent` | Protege os últimos N turnos não-system |
| `reduce.recency` | Só em `smart`: fração (`0–0.95`) do orçamento reservada ao conteúdo mais recente (por posição), para a instrução atual sobreviver mesmo com `keep_recent=0` (padrão `0.4`) |

- **`smart` (padrão)** — estágios determinísticos, sem amostragem de LLM:
  - **M1 dedup lossless**: unidades (linhas/frases) repetidas caem na mesma
    chave normalizada; mantém a primeira e descarta os repeats.
  - **M2 preenchimento em duas fases** (ordem total determinística):
    1. **reserva de recência** — `recency` do orçamento vai para o mais recente
       (por posição), protegendo a instrução atual;
    2. **saliência (IDF + recência)** — o resto é preenchido pelo mais
       informativo (termos raros pesam mais), truncando só a fronteira.
- **`trunc`** — poda cega por posição: corta/descarta de trás para frente até
  caber no orçamento, sem olhar conteúdo.

Override por ambiente: `CG_REDUCE_ENABLE`, `CG_REDUCE_MODE`, `CG_REDUCE_PERCENT`,
`CG_REDUCE_THRESHOLD`, `CG_REDUCE_KEEPRECENT`, `CG_REDUCE_RECENCY`.

**Quando `smart` supera `trunc`** (demonstrado com a tarefa `needle-01`, p90,
mesma economia de ~62%):

| modo | check do braço reduzido | saving% |
|------|------------------------|---------|
| `smart` | 75% (mantém o fato raro) | 62.9% |
| `trunc` | 0% (corta o fato por posição) | 61.5% |

`smart` preserva informação de alto valor que o corte cega destrói.

**Efeito da `recency` em `keep_recent=0`** (mesma economia, p70): a reserva de
recência protege a instrução atual, recuperando qualidade que a saliência pura
perdia:

| tarefa p70 | `smart` sem recência | `smart` com `recency: 0.4` |
|-----------|---------------------|----------------------------|
| `multi-03` | 0% | 50% |
| `summarize-01` | 0% | 100% |
| `needle-01` | — | 75% |

Em corte muito profundo (p90) nem a recência segura (limite de orçamento);
aí use `keep_recent ≥ 1` ou percent menor.

**Recomendado:** `mode: smart` + `keep_recent: 1` + `recency: 0.4` — qualidade
preservada a paridade de compressão em contexto multi-turno/repetitivo.
`trunc` só vence em doc-único / tarefa "listar tudo" a corte profundo.

**Benchmarks (front de Pareto)** — as suítes de teste vivem no projeto
`project_stats_reductor` (aqui só o proxy): `scripts/pareto-sweep.py` varre
níveis de percent por modo (`--mode smart|trunc`, `--recency`, `--keep-recent`,
`--n`), `scripts/pareto.py` monta o front (CSV/JSON → PNG) e `bench/tasks.jsonl`
traz a suíte (14 tarefas: agulhas, conversa longa, system prompt, tool result,
código e escrita; `needle-01` = conteúdo repetitivo + 1 fato raro).

Exemplo (comparar smart vs trunc na agulha, p90, recência 0.4):

```bash
cd project_stats_reductor
python3 scripts/run-paired-test.py --config config.yaml --suite bench/needle.jsonl \
  --only needle-01 --n 4 --percent 90 --keep-recent 0 \
  --mode smart --recency 0.4 --out results/needle_smart
```


## Integração com OpenCode

O roteamento é **global** (vive em `~/.config/opencode/opencode.json`), então vale para
todas as sessões do OpenCode, em qualquer projeto:

```bash
./bin/contextgraph setup-opencode            # primeiro provedor encontrado
./bin/contextgraph setup-opencode -p omniroute -l 127.0.0.1:8080
```

- O provedor ativo passa a apontar para `http://127.0.0.1:8080/v1` (o proxy),
  marcado com `_contextgraph_marker` e com a URL original preservada em
  `_contextgraph_original_baseurl` (rollback limpo).
- O proxy encaminha para o `base_url` de `config.yaml` (upstream real).
- Reverter: `./bin/contextgraph teardown-opencode`
- Desative a compactação nativa do OpenCode (`"compaction": {"auto": false}`)
  e reinicie o OpenCode.

Verificação ponta a ponta:

```bash
make verify            # build + scripts/verify-opencode.sh
curl -s http://127.0.0.1:8080/healthz   # "ok"
```

## Reversa (skills de agente)

Comandos no chat do OpenCode (detalhes em `AGENTS.md`):

- `reversa` — descobrir e documentar um sistema existente
- `reversa-new` — PRD e specs para projeto novo
- `reversa-forward` — implementar/evoluir código a partir das specs
- `reversa-migrate` — planejar migração de sistema legado
- `reversa-docs` — mini-site visual da documentação
- `opencode` / `contextgraph` / `proxy` — fluxo automático de integração OpenCode ↔ ContextGraph

## Usar em outro projeto

O roteamento do proxy é global (passo acima); o que cada projeto precisa é da
parte **Reversa** + binário local:

```bash
cp -r reductor/.agents outro-projeto/
cp    reductor/AGENTS.md outro-projeto/
cp -r reductor/bin outro-projeto/
cp    reductor/config.yaml outro-projeto/   # ajuste base_url/listen se necessário
```

Dentro do outro projeto, digite `opencode` no chat: o skill
`opencode-contextgraph` detecta binário, config, estado do OpenCode e do proxy,
configura o que faltar e confirma. Se o binário faltar, `make build` primeiro.

## Trocar o roteamento a partir de outro projeto / terminal

A troca é **global**: `setup-opencode` escreve em `~/.config/opencode/opencode.json`
(config do usuário, não do projeto). Por isso você pode rodar o comando em **qualquer**
projeto/instância/terminal que tenha o binário + `config.yaml` — o efeito é o mesmo
para todas as instâncias do OpenCode.

### Pré-requisito (no projeto de onde você vai rodar)

```bash
# binário + config presentes (copie do reductor se faltar):
cp -r reductor/bin outro-projeto/
cp    reductor/config.yaml outro-projeto/     # confira base_url (upstream) e listen (8080)
```

### Mapa da troca

| Passo | Comando | O que faz |
|-------|---------|-----------|
| 1. Troca completa (recomendado) | `./bin/contextgraph start -oc` | Menu: escolhe o provedor (Enter = primeiro com chave), marca o global p/ `8080` e **inicia o proxy em background** |
| 1b. Só marca | `./bin/contextgraph setup-opencode` | Marca o global p/ `8080`, preserva a URL original (rollback) |
| 2. Inicia o proxy | `./bin/contextgraph serve -c config.yaml` | Escuta em `8080` e encaminha ao `base_url` do config |
| 3. Verifica | `./bin/contextgraph status` | Mostra `✅ integração` + provedor marcado |
| 4. Confirma saúde | `curl -s http://127.0.0.1:8080/healthz` | Deve retornar `{"status":"ok"}` |
| 5. Reativar | reinicie o OpenCode | As chamadas passam a fluir pelo proxy |
| Reverter | `./bin/contextgraph teardown-opencode` | Devolve a `baseURL` original e remove a marca |

> `start -oc` já embute os passos 1b + 2 (usa a flag `--start`), então é o atalho:
> num terminal, dentro do outro projeto, um único comando faz a troca e sobe o proxy.

### Roteiro passo a passo (manual)

```bash
cd /caminho/para/outro-projeto

# 1. estado atual (antes)
./bin/contextgraph status

# 2. aponta o OpenCode global para o proxy (preserva URL original)
./bin/contextgraph setup-opencode          # ou: -p omniroute -l 127.0.0.1:8080

# 3. sobe o proxy em background (ou use 'start -oc' no lugar do passo 2+3)
./bin/contextgraph serve -c config.yaml &

# 4. verifica
./bin/contextgraph status                  # → ✅ integração configurada
curl -s http://127.0.0.1:8080/healthz      # → {"status":"ok"}

# 5. reinicie o OpenCode para as chamadas fluírem pelo proxy

# (para desfazer) ./bin/contextgraph teardown-opencode
```

### Cuidados

- **Só um proxy por porta.** Se um proxy já escuta em `8080`, outro `serve` falha com
  `address already in use`. A troca sendo global, basta **uma** instância do proxy no ar;
  os demais projetos só consomem.
- **Afeta todas as instâncias.** Como escreve na config global do usuário, qualquer
  OpenCode aberto passa a rotear pelo proxy. Reinicie-os.
- **Proxy tem que continuar no ar.** Se você derrubar o `serve`, as instâncias perdem o
  roteamento até religar (a config global continua apontando p/ `8080`).
- **`base_url` do `config.yaml` é o upstream real** (ex.: `http://127.0.0.1:20128/v1`),
  nunca a porta do próprio proxy (`listen`). Se `base_url` == `listen`, o proxy se
  encaminha a si mesmo.

## Medição de uso (tokens)

O log do proxy registra, por requisição (JSON, sem conteúdo de mensagens):
`prompt_tokens`, `completion_tokens`, `total_tokens` (campo `usage` do upstream —
no streaming, o proxy injeta `stream_options.include_usage=true` para receber o
chunk final), além de `model`, `build` (versão do binário) e `task`
(header `X-CG-Task`, opcional, para rotular experimentos).

```bash
# descrição (médias por build/task/model)
python3 scripts/analyze-usage.py proxy.jsonl
# saving% pareado controle x tratamento (+ Wilcoxon se scipy instalado)
python3 scripts/analyze-usage.py --control direct.jsonl --proxy proxied.jsonl
```

## Estrutura

```
cmd/contextgraph/   CLI (init, serve, start, setup/teardown-opencode, status)
internal/adapter/   HTTP (chi) + provedores LLM (OpenAI, Anthropic, local)
internal/core/      Interceptor, portas, pipeline
internal/opencode/  Leitura/marcação da config do OpenCode
internal/config/    YAML + overrides por ambiente
scripts/            verify-opencode.sh (E2E), analyze-usage.py (métricas de tokens)
```

## Testes

```bash
make test   # go test ./...
make vet    # go vet ./...
```
