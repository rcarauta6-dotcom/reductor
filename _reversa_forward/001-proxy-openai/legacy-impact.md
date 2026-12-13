# Legacy Impact — 001-proxy-openai

**Âncla:** greenfield (`_reversa_sdd/sdd/proxy-openai.md`). Não há legado
neste repositório; nenhum arquivo pré-existente foi modificado.

## Arquivos criados

| Camada | Arquivos |
|---|---|
| CLI | `cmd/contextgraph/main.go`, `init.go`, `serve.go`, `serve_listen.go`, `provider_for.go` |
| Core | `internal/core/ports.go`, `intercept.go`, `intercept_apply.go`, `streamflag.go` |
| HTTP (entrada) | `internal/adapter/http/{server,chat,chat_stream,translate,middleware,bench_test}.go` |
| LLM (saída) | `internal/adapter/llm/{openai,openai_do,openai_invoke,openai_stream,local,anthropic,anthropic_invoke}.go` |
| Testes | `internal/adapter/llm/testprovider/{stub,handle,stub_sse,stub_data}.go` |
| Infra | `internal/config/config.go`, `internal/logging/logging.go`, `go.mod`, `go.sum`, `Makefile`, `.goreleaser.yaml`, `CONTEXTGRAPH.md` |

## Impacto no OpenCode (consumidor)

- `base_url` aponta para `http://127.0.0.1:8080/v1`; `compaction.auto: false`
  durante o período do proxy.
- Rollback: religar `base_url` direto ao provedor e reativar compactação.
- Nenhuma mudança de estado compartilhada; proxy stateless.
