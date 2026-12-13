# Changelog

All notable changes to the `reductor` project will be documented in this file.

## [Unreleased]

### Added
- Endpoint `GET /v1/models` — lista OpenAI-compatível (proxied do upstream com fallback para lista vazia)
- **Timeout de streaming separado** (`timeout_stream`): adapters agora usam cliente sem `Timeout` global + deadline via contexto, evitando corte de respostas SSE longas
- **Testes E2E Anthropic** com `httptest`: invoke não-stream, streaming (chunks + usage + único `[DONE]`), listagem de modelos e ponta a ponta via handler HTTP (cliente → proxy → upstream Anthropic fake)
- **LICENSE** file (MIT) with author attribution
- **.github/workflows/ci.yml** — GitHub Actions CI/CD pipeline (build, test, vet, release)
- **Subcomando `version`/`--version`** — exibe hash git via Makefile ldflags
- **Limite de tamanho do corpo da requisição** (10 MB) via `http.MaxBytesHandler` em todos os endpoints
- **Validação `base_url != listen`** em `config.Validate()` — impede proxy se auto-encaminhar
- **Tradução OpenAI↔Anthropic** no adapter Anthropic:
  - Request: extração de `system`, merge de mensagens, imagens (`data:`/http URLs), `tool_calls` → `tool_use`, `role: "tool"` → `user` + `tool_result`, suporte a `tools`/`tool_choice`, remoção de campos não suportados
  - Response: mapeamento de `content`, `finish_reason` (end_turn→stop, max_tokens→length, stop_sequence→stop, tool_use→tool_calls), `usage` (prompt/completion/total tokens)
  - Streaming: chunks iniciais com `role: assistant`, deltas de texto/ferramentas, `finish_reason` + chunk de `usage` + `[DONE]`
- **Testes expandidos**:
  - `internal/config/config_test.go`: 7 testes (load, env overrides, self-loop, normalizeReduce, KeyFor)
  - `internal/adapter/llm/anthropic_translate_test.go`: 27 testes de tradução de request/response/stream
  - Cobertura: config 0%→80.2%, opencode 0%→69.7%, llm 22.5%→28.6%

### Fixed
- **`.goreleaser.yaml`**: corrigido `../LICENSE` → `LICENSE`
- **`.gitignore`**: adicionado `.github/modernize/` (hooks de telemetria externos)
- **`config.yaml`**: já protegida pelo `.gitignore`
- **Semantic imports e vet**: `go vet ./...` passa limpo

### Changed
- **`cmd/contextgraph/main.go`**: adicionado dispatch `version`/`--version`/`-v` e listagem no `usage()`
- **`internal/config/config.go`**: adicionada função `checkSelfLoop()` + validação em `Validate()`
- **`internal/adapter/llm/anthropic.go`**: adapter agora traduz request/response/stream OpenAI↔Anthropic
- **`internal/adapter/llm/anthropic_invoke.go`**: `Invoke` e `InvokeStream` usam a tradução interna
- **`internal/adapter/llm/anthropic_translate.go`**: nova arquivo com funções de tradução request/response/stream
- **`internal/adapter/llm/anthropic_translate_test.go`**: 27 testes unitários de tradução

## [0.1.0] - 2026-12-13
- **first commit**: repositório inicial do ContextGraph (proxy OpenAI-compatível) com estrutura Reversa (79 skills), sem LICENSE, sem CI, sem validação de self-loop, sem versionamento CLI, sem tradução OpenAI↔Anthropic, cobertura de testes inexistente.