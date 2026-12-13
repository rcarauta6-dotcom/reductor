# Regression Watch — 001-proxy-openai

Ponto de observação para as próximas evoluções (Parte 2 do proxy).

| # | Risco | Onde observar | Ação sugerida |
|---|---|---|---|
| RW-01 | `NoopPipeline` vira pipeline real (Parte 2) e uma falha interna vira bloqueio | `internal/core/intercept_apply.go` — `AplicarPipeline` | Manter fail-open: erro → payload original + warn; adicionar teste que injeta `Pipeline` que falha e asserts pass-through |
| RW-02 | Tradução OpenAI↔Anthropic (hoje pass-through nativo) quebra contratos | `internal/adapter/llm/anthropic*.go` | Antes de traduzir schemas, fixar golden files de entrada/saída |
| RW-03 | P95 pass-through regressa > 50 ms | `internal/adapter/http/bench_test.go` | Rode `go test ./internal/adapter/http/` em todo merge |
| RW-04 | Headers de auth vazam para logs | `internal/logging/logging.go` — `RequestEvent` | Log nunca carrega API keys (hoje só provider/status/duração); revisar em code review |
| RW-05 | Porta ocupada (EC-05) sem mensagem clara | `cmd/contextgraph/serve_listen.go` — `net.Listen` | Mensagem de erro já cita `EC-05`; manter em testes de smoke |
| RW-06 | Cancelamento de cliente não propaga (EC-06) | Adaptadores `Invoke`/`InvokeStream` (ctx) | Teste: abortar request e assertar cancelamento upstream |
| RW-07 | `go.sum`/dependências | `go.mod` (chi v5, yaml.v3) | `make test` em CI antes de bump de dependência |

**Critério geral:** nenhuma mudança de semântica de rota pública
(`/v1/chat/completions`, `/healthz`) sem novo teste em `adapter/http`.
