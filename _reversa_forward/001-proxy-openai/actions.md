# Actions: Proxy OpenAI-compatível (Parte 1)

> Identificador: `001-proxy-openai`
> Data: `2026-11-29`
> Roadmap: `_reversa_forward/001-proxy-openai/roadmap.md`

## Resumo

| Métrica | Valor |
|---------|-------|
| Total de ações | 16 |
| Paralelizáveis (`[//]`) | 10 |
| Maior cadeia de dependência | 6 (T001→T005→T007→T011→T012→T013) |

## Fase 1, Preparação

| ID | Descrição | Dependências | Paralelismo | Arquivo alvo | Confidência | Status |
|----|-----------|--------------|-------------|--------------|-------------|--------|
| T001 | Scaffolding Go: `go.mod` (1.22), pastas `cmd/` e `internal/` (core, adapter/http, adapter/llm, config), `Makefile` com build/test | - | - | `go.mod` | 🟢 | `[X]` |
| `[//]` T002 | Pacote `config`: YAML + override por variável de ambiente; suporte a múltiplas chaves por provedor; validação mínima | T001 | `[//]` | `internal/config/config.go` | 🟡 | `[X]` |
| `[//]` T003 | Pacote de logging: slog JSON com evento por requisição (duração, provedor, status), sem conteúdo de mensagens | T001 | `[//]` | `internal/logging/logging.go` | 🟢 | `[X]` |
| T004 | CLI `serve` e `init` (flag stdlib): `init` gera `config.yaml` de exemplo; `serve` sem config → erro claro (EC-03) | T001, T002 | - | `cmd/contextgraph/main.go` | 🟡 | `[X]` |

## Fase 2, Testes

| ID | Descrição | Dependências | Paralelismo | Arquivo alvo | Confidência | Status |
|----|-----------|--------------|-------------|--------------|-------------|--------|
| `[//]` T005 | Portas do core: interfaces `Provider`, `Pipeline` (no-op), `Config`; caso de uso em branco compilável | T001 | `[//]` | `internal/core/ports.go` | 🟢 | `[X]` |
| `[//]` T006 | Stub de provedor OpenAI-compatível para testes (`httptest`), com JSON e SSE, para uso em todos os testes | T005 | `[//]` | `internal/adapter/llm/testprovider/stub.go` | 🟡 | `[X]` |

## Fase 3, Núcleo

| ID | Descrição | Dependências | Paralelismo | Arquivo alvo | Confidência | Status |
|----|-----------|--------------|-------------|--------------|-------------|--------|
| T007 | Adaptador OpenAI-compatível: chat completions JSON + SSE evento a evento com `http.Flusher`, sem buffering | T005, T006 | - | `internal/adapter/llm/openai.go` | 🟢 | `[X]` |
| `[//]` T008 | Adaptador de locais (Ollama etc.): reutiliza OpenAI-compatível via `base_url` configurada | T007 | `[//]` | `internal/adapter/llm/local.go` | 🟡 | `[X]` |
| `[//]` T009 | Adaptador Anthropic (nativo): endpoint de mensagens + streaming de eventos | T005, T006 | `[//]` | `internal/adapter/llm/anthropic.go` | 🟡 | `[X]` |
| `[//]` T010 | Caso de uso `InterceptorRequisicao`: valida JSON (400), seleciona provedor pela config, fail-open na falha do pipeline | T005 | `[//]` | `internal/core/intercept.go` | 🟢 | `[X]` |

## Fase 4, Integração

| ID | Descrição | Dependências | Paralelismo | Arquivo alvo | Confidência | Status |
|----|-----------|--------------|-------------|--------------|-------------|--------|
| T011 | Adaptador HTTP de entrada: chi, rota `/v1/chat/completions` (JSON + SSE) e `/healthz` | T010, T007 | - | `internal/adapter/http/server.go` | 🟢 | `[X]` |
| T012 | Wire em `serve`: config + provedores + pipeline no-op + HTTP; porta ocupada → erro claro (EC-05); cliente desconecta → cancela upstream (EC-06) | T004, T011 | - | `cmd/contextgraph/serve.go` | 🟡 | `[X]` |
| T013 | Benchmark P95 pass-through < 50 ms com stub (sem rede); registro do número na entrega | T011, T012 | - | `internal/adapter/http/bench_test.go` | 🟢 | `[X]` |
| `[//]` T014 | Release: `Makefile` target release + `.goreleaser.yaml` (linux/darwin/windows, amd64/arm64) | T001 | `[//]` | `.goreleaser.yaml` | 🟢 | `[X]` |

## Fase 5, Polimento

| ID | Descrição | Dependências | Paralelismo | Arquivo alvo | Confidência | Status |
|----|-----------|--------------|-------------|--------------|-------------|--------|
| `[//]` T015 | Mensagens de erro amigáveis (EC-01..EC-05) + aviso de falha fail-open no log | T011, T003 | `[//]` | `internal/adapter/http/middleware.go` | 🟢 | `[X]` |
| `[//]` T016 | `CONTEXTGRAPH.md` na raiz: quickstart (init/serve/config), rollback e rollback do OpenCode | T004 | `[//]` | `CONTEXTGRAPH.md` | 🟢 | `[X]` |

## Notas de execução

_Reservado para `/reversa-coding` registrar avisos ou observações que surgiram durante a execução._

## Histórico de alterações

| Data | Alteração | Autor |
|------|-----------|-------|
| 2026-11-29 | Versão inicial gerada por `/reversa-to-do` | reversa |
