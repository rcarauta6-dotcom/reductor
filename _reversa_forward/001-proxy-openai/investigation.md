# Investigation: Proxy OpenAI-compatível (Parte 1)

> Identificador: `001-proxy-openai`
> Data: `2026-11-29`
> Autor: reversa-plan

## 1. Pesquisa de fundo

### 1.1 Alternativas de runtime avaliadas (ADR `newproject-brief.md#1`)

| Opção | Veredito | Motivo |
|-------|----------|--------|
| Go 1.22+ (escolhido) | 🟢 aprovado | Binário único, leve, net/http + SSE nativo, sem CGO |
| Python | rejeitado | GIL, dependências pesadas, binário multi-arquivo |
| Rust | rejeitado | Custo de build/ferramental alto para o escopo |
| Gin/Echo | rejeitado | Frameworks web pesados proíbidos pelo ADR |
| net/http + chi | 🟢 adotado | Router leve; flusher nativo p/ SSE |

### 1.2 Streaming SSE em Go

`http.Flusher` no response writer força cada evento a sair na hora, sem buffer em memória. Requisito direto da RNF de memória (sem buffering de stream SSE). Padrão: ler linha a linha do upstream (`bufio.Scanner` / `ReadString`) e flushar evento a evento.

| koanf vs viper (config YAML + env) | koanf 🟡 | koanf: API mais enxuta, zero dependências; viper: mais features. ADR aceita os dois; decisão final no coding |

### 1.3 Protocolos de provedores

- **OpenAI-compatível** (OpenAI, OpenRouter, locais tipo Ollama): POST chat completions, resposta JSON ou SSE evento a evento.
- **Anthropic**: endpoint de mensagens próprio, streaming por eventos JSON com tipos de evento distintos. Exige adaptador próprio (D-04).
- **Locais**: reutilizam o adaptador OpenAI-compatível apontando `base_url` local (D-04).

## 2. Padrões aplicáveis

- **Ports & Adapters (hexagonal)**: núcleo depende de portas (`Provider`, `Pipeline`, `Config`); adaptadores trocáveis.
- **Fail-open**: falha interna nunca bloqueia; payload original segue ao provedor.
- **Testes por contrato**: um stub de provedor por protocolo (OpenAI, Anthropic); `httptest` isola a rede.
- **Testes tabulares**: casos de edge (JSON inválido, porta ocupada, timeout) como tabelas de casos.

## 3. Fontes externas

- Go `net/http` — `Flusher`: https://pkg.go.dev/net/http#Flusher
- OpenAI Chat Completions API (streaming): https://platform.openai.com/docs/api-reference/chat
- Anthropic Messages API (streaming): https://docs.anthropic.com/en/api/messages
- goreleaser: https://goreleaser.com

## 4. Histórico

| Data | Alteração | Autor |
|------|-----------|-------|
| 2026-11-29 | Versão inicial gerada por `/reversa-plan` | reversa |
