# ContextGraph (Parte 1) — Proxy OpenAI-compatível

Proxy leve em Go: mesmo contrato OpenAI (JSON + SSE), multi-provedor
(OpenAI, Anthropic, locais) e fail-open — falha interna nunca bloqueia.

## Requisitos

- Go 1.22+ (`go version`)
- Chave de API do provedor em variável de ambiente (ex.: `export OPENAI_API_KEY=...`)

## Início rápido

```bash
make build                       # bin/contextgraph
./bin/contextgraph init          # gera config.yaml
# edite config.yaml: provider, base_url, listen (padrão 127.0.0.1:8080)
./bin/contextgraph serve
```

## Integração com OpenCode

O reductor integra com o OpenCode via terminal. Ao iniciar, o menu pede qual
integração usar e continua na mesma tecnologia.

### Modo interativo (recomendado)

```bash
./bin/contextgraph start
```

O menu mostra:
- **1** → configura automaticamente o OpenCode para rotear pelo proxy
- **2** → continua no fluxo Reversa (engenharia reversa)
- **3** → exibe status atual das integrações
- **4** → inicia o proxy agora sem configurar cliente
- **0** → sai

### Configuração automática

```bash
# Configura o primeiro provedor encontrado no OpenCode
./bin/contextgraph setup-opencode

# Ou especifica provedor e porta
./bin/contextgraph setup-opencode --p omniroute --l 127.0.0.1:8080
```

Isso altera a config do OpenCode (`~/.config/opencode/opencode.json`):
- Define `baseURL` do provedor para `http://127.0.0.1:8080/v1`
- Marca com `_contextgraph_marker` para fácil identificação
- Preserva a chave de API existente quando possível

No OpenCode, desative também a compactação nativa:
```json
"compaction": {"auto": false}
```

### Verificação

```bash
# Verifica se o proxy está no ar e a integração configurada
./scripts/verify-opencode.sh
```

### Rollback

```bash
# Remove a marcação do ContextGraph da config do OpenCode
./bin/contextgraph teardown-opencode

# Ou manualmente: edite ~/.config/opencode/opencode.json e remova
# "_contextgraph_marker" dos provedores; restaure o baseURL original.
```

Aponte o `base_url` do OpenCode de volta ao provedor direto e religue a
compactação nativa; o proxy pode ser desligado sem efeito colateral.

## Comandos CLI

| Comando | Descrição |
|---------|-----------|
| `init` | Gera `config.yaml` de exemplo |
| `serve` | Inicia o proxy OpenAI-compatível |
| `start` | Menu interativo de integração (OpenCode / Reversa) |
| `setup-opencode` | Configura automaticamente o OpenCode para usar o proxy |
| `teardown-opencode` | Remove a integração com o OpenCode |

## Medição de uso (tokens)

Cada requisição logged carrega campos de medição (sem conteúdo de mensagens):

- `prompt_tokens` / `completion_tokens` / `total_tokens` — extraídos do campo
  `usage` do upstream (não-streaming: da resposta; streaming: do chunk final,
  obtido porque o proxy injeta `stream_options.include_usage=true`).
- `model`, `build` (versão do binário), `task` (header `X-CG-Task`, opcional).

Para rotular experimentos, envie o header `X-CG-Task` com o id da tarefa.
Agregação (médias, saving% pareado controle×tratamento, Wilcoxon se houver
scipy):

```bash
python3 scripts/analyze-usage.py proxy.jsonl                          # descrição
python3 scripts/analyze-usage.py --control a.jsonl --proxy b.jsonl    # saving%
```

## Testes

```bash
make test
make vet
```
