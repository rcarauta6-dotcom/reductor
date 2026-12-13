# Actions: Integração com OpenCode (Parte 2)

> Identificador: `002-opencode-integration`
> Data: `2026-11-30`
> Roadmap: `_reversa_forward/002-opencode-integration/roadmap.md`
> Spec: `_reversa_sdd/sdd/opencode-integration.md`

## Resumo

| Métrica | Valor |
|---------|-------|
| Total de ações | 8 |
| Paralelizáveis (`[//]`) | 4 |
| Maior cadeia de dependência | 4 (T017→T019→T021→T022) |

## Fase 1, Módulo Opencode

| ID | Descrição | Dependências | Paralelismo | Arquivo alvo | Confidência | Status |
|----|-----------|--------------|-------------|--------------|-------------|--------|
| `[//]` T017 | Pacote `internal/opencode`: detecta config do OpenCode (~/.config/opencode/opencode.json), lê JSON, extrai provedores | - | `[//]` | `internal/opencode/config.go` | 🟢 | `[X]` |
| `[//]` T018 | Função `Setup()`: injeta `_contextgraph_marker` e redefine `baseURL` do provedor; preserva apiKey existente; escrita atômica via tmp+rename | T017 | `[//]` | `internal/opencode/config.go` | 🟡 | `[X]` |
| `[//]` T019 | Função `Teardown()`: remove `_contextgraph_marker`; restaura baseURL original quando disponível | T017 | `[//]` | `internal/opencode/config.go` | 🟡 | `[X]` |
| `[//]` T020 | Função `Status()`: retorna configured/provider/msg para diagnóstico; `PrintStatus()` para terminal | T017 | `[//]` | `internal/opencode/config.go` | 🟢 | `[X]` |

## Fase 2, CLI

| ID | Descrição | Dependências | Paralelismo | Arquivo alvo | Confidência | Status |
|----|-----------|--------------|-------------|--------------|-------------|--------|
| T021 | Comando `setup-opencode`: flags `--c`, `--p`, `--k`, `--l`, `--d` (dry-run); chama Setup() e imprime resultado + próximos passos | T018 | - | `cmd/contextgraph/setup_opencode.go` | 🟢 | `[X]` |
| T022 | Comando `teardown-opencode`: flag `--p`, `--d`; chama Teardown() | T019 | - | `cmd/contextgraph/setup_opencode.go` | 🟢 | `[X]` |
| T023 | Comando `start`: menu interativo (stdin) com opções OpenCode/Reversa/status/iniciar-proxy; flags `--oc`, `--rev`, `--s` (silent), `--n` (no-run) | T021, T022 | - | `cmd/contextgraph/start.go` | 🟡 | `[X]` |
| T024 | Registrar novos comandos no `main.go` e na função `usage()` | T021..T023 | - | `cmd/contextgraph/main.go` | 🟢 | `[X]` |

## Notas de execução

- A integração é 100% reversível por configuração — nenhum patch no OpenCode.
- O marker `_contextgraph_marker` permite que o teardown identifique automaticamente provadores configurados pelo ContextGraph.
- O comando `start` em modo silencioso (`-s`) detecta se já há integração ativa e continua sem perguntar.

## Histórico de alterações

| Data | Alteração | Autor |
|------|-----------|-------|
| 2026-11-30 | Versão inicial gerada por `/reversa-to-do` | reversa |
