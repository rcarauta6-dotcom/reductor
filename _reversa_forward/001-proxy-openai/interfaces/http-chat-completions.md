# Contrato: HTTP Chat Completions (proxy público + upstream)

> Identificador: `001-proxy-openai`
> Data: `2026-11-29`
> Autor: reversa-plan
> Contrato: HTTP (público do proxy + upstream OpenAI/Anthropic)

## 1. Contrato público do proxy

### POST `/v1/chat/completions`

**Request** (schema OpenAI de chat completions):

| Campo | Tipo | Obrigatório | Observação |
|-------|------|-------------|------------|
| `model` | string | sim | seleciona o modelo; mapeado ao provedor configurado |
| `messages` | array | sim | papel/conteúdo; campos extras são tolerados (ignorados + log) |
| `stream` | bool | não | `true` → resposta em SSE evento a evento |
| demais | — | não | repassados ao provedor (pass-through de campos extras) |

**Response 200 (JSON)**: corpo idêntico ao do provedor (pass-through).

**Response 200 (SSE, quando `stream: true`)**: eventos SSE repassados em tempo real; evento final de fim de stream preservado.

**Erros**:

| Status | Trigger | Corpo |
|--------|---------|-------|
| 400 | JSON malformado | erro JSON estruturado; nada vai ao provedor |
| 502 | provedor responde 5xx | erro traduzido + log estruturado |
| 504 | timeout do provedor | erro traduzido + log estruturado |

**Idempotência**: POST sem idempotência garantida (natureza de chat); sem retry automático interno.
**Timeouts**: timeout de conexão/leitura configurável (default sugerido: 10 min para streaming longo, 30 s para não-stream).
**Fail-open**: qualquer falha interna do pipeline → o payload ORIGINAL segue ao provedor; warning logado.

### GET `/healthz`

- 200 `ok` enquanto o proxy está ativo. Sem dependência de provedor.

## 2. Contratos upstream (consumidos pelo proxy)

- **OpenAI-compatível** (inclui locais): POST chat completions; resposta JSON ou SSE. Contrato: https://platform.openai.com/docs/api-reference/chat
- **Anthropic**: POST messages; streaming por eventos JSON. Contrato: https://docs.anthropic.com/en/api/messages

## 3. Histórico

| Data | Alteração | Autor |
|------|-----------|-------|
| 2026-11-29 | Versão inicial gerada por `/reversa-plan` | reversa |
