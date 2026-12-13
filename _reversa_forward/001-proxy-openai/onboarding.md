# Onboarding: Proxy OpenAI-compatível (Parte 1)

> Identificador: `001-proxy-openai`
> Data: `2026-11-29`
> Autor: reversa-plan

Passo a passo executável para testar a feature pela primeira vez (humano):

## 1. Pré-requisitos

- Go 1.22+ instalado (`go version` confirma)
- Uma chave de API válida do provedor escolhido (ex.: OpenAI) em uma variável de ambiente, ex.: `export OPENAI_API_KEY=...`

## 2. Build

```bash
make build          # ou: go build -o bin/contextgraph ./cmd/contextgraph
```

## 3. Configuração

```bash
./bin/contextgraph init          # gera config.yaml de exemplo
# edite config.yaml: provider, base_url_provedor, listen (padrão 127.0.0.1:8080)
```

## 4. Iniciar o proxy

```bash
./bin/contextgraph serve
# esperado: log de escuta ativa em 127.0.0.1:8080
```

## 5. Testes manuais

```bash
# saúde
curl http://127.0.0.1:8080/healthz            # esperado: 200 "ok"

# chat (não stream)
curl -s http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"oi"}]}'
# esperado: 200, corpo JSON compatível OpenAI (pass-through)

# chat (streaming)
curl -N http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"gpt-4o-mini","stream":true,"messages":[{"role":"user","content":"oi"}]}'
# esperado: eventos SSE chegando em tempo real

# JSON inválido
curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/v1/chat/completions \
  -d '{json inválido'
# esperado: 400

# provedor fora
# (aponte base_url para porta morta) → 502/504
```

## 6. Integração com OpenCode (validação final)

1. No OpenCode: `base_url` → `http://127.0.0.1:8080/v1`
2. No OpenCode: `"compaction": {"auto": false}`
3. Rode uma sessão curta; confirme streaming e ausência de compactação nativa.

## 7. Rollback

Desaponte `base_url` do OpenCode para o provedor direto e religue a compactação nativa. O proxy pode ser desligado sem efeito no cliente.

## Histórico

| Data | Alteração | Autor |
|------|-----------|-------|
| 2026-11-29 | Versão inicial gerada por `/reversa-plan` | reversa |
