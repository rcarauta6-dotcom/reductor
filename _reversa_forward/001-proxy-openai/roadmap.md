# Roadmap: Proxy OpenAI-compatível (Parte 1)

> Identificador: `001-proxy-openai`
> Data: `2026-11-29`
> Requirements: `_reversa_forward/001-proxy-openai/requirements.md`
> Confidência: 🟢 CONFIRMADO, 🟡 INFERIDO, 🔴 LACUNA

## 1. Resumo da abordagem

O caminho técnico é um binário Go único `contextgraph` com arquitetura hexagonal: caso de uso central de interceptação/encaminhamento em `core`, adaptador de entrada HTTP (rota `/v1/chat/completions` + `/healthz`), adaptador de saída para provedores (porta `Provider` com adaptadores OpenAI, Anthropic e locais) e adaptador de configuração. Em regime pass-through, o payload segue inalterado e o streaming SSE é repassado evento a evento.

A compressão fica fora desta parte: o caso de uso aceita uma interface `Pipeline` com implementação no-op por padrão e fail-open (falha interna → payload original segue), deixando a porta aberta para as camadas L0–L5 da Parte 3 sem tocar no núcleo.

Configuração YAML com override por variáveis de ambiente, múltiplas chaves por provedor, observabilidade em JSON log por requisição, binário multiplataforma (linux/darwin/windows, amd64/arm64).

## 2. Princípios aplicados

| Princípio | Como a feature se relaciona | Status |
|-----------|------------------------------|--------|
| n/a | `.reversa/principles.md` inexistente; nenhum princípio ativo para checar | respeita |

## 3. Decisões técnicas

| ID | Decisão | Justificativa | Alternativas descartadas | Confidência |
|----|---------|----------------|--------------------------|-------------|
| D-01 | CLI com 2 subcomandos (`serve`, `init`) usando `flag` da stdlib | Escopo mínimo de 2 comandos não justifica dependência de CLI | cobra, urfave/cli | 🟡 |
| D-02 | Layout hexagonal: `cmd/`, `internal/core` (portas + casos de uso), `internal/adapter/http`, `internal/adapter/llm`, `internal/config` | ADR fixa hexagonal + Clean Architecture | MVC, camadas simples | 🟢 |
| D-03 | SSE com `net/http` + `http.Flusher`, streaming evento a evento sem buffering completo | ADR (cliente LLM via HTTP nativo) + RNF de memória | WebSockets, buffering em memória | 🟢 |
| D-04 | Locais (Ollama etc.) reutilizam o adaptador OpenAI-compatível via `base_url`; Anthropic tem adaptador próprio | Locais falam protocolo OpenAI; Anthropic é protocolo nativo distinto | Adaptador próprio p/ locais | 🟡 |
| D-05 | Múltiplas chaves por provedor na config; referência a variável de ambiente como alternativa | Decisão do usuário (clarify Q2); sem billing | Chave única; segredo em vault | 🟡 |
| D-06 | Interface `Pipeline` com implementação no-op (pass-through) e fail-open | Mitigação do ADR §6; prepara a Parte 3 sem acoplar | Compressão embutida no núcleo | 🟢 |
| D-07 | Configuração via YAML + override por env, sem validação de schema rígida | ADR (koanf ou viper); simples para usuário único | Schema JSON estrito | 🟢 |
| D-08 | Logs estruturados JSON (1 evento por requisição: duração, provedor, status) | ADR (slog); observabilidade mínima útil | Telemetria/OTel | 🟢 |
| D-09 | Testes com `httptest` + stubs de provedor; P95 < 50 ms medido em benchmark sem rede | ADR (testify + httptest); alvo fechado no clarify Q3 | Testes contra API real | 🟢 |
| D-10 | Release via Makefile + goreleaser (linux/darwin/windows, amd64/arm64) | ADR (portabilidade) | Script de build manual | 🟢 |

## 4. Premissas

n/a — nenhum `[DÚVIDA]` pendente; todas as lacunas foram resolvidas na sessão de esclarecimentos de 2026-11-29.

## 5. Delta arquitetural

> Projeto greenfield: todos os componentes são novos; as fontes são as specs SDD em `_reversa_sdd/sdd/`.

| Componente | Arquivo de origem | Tipo de mudança | Resumo |
|------------|-------------------|-----------------|--------|
| `cmd/contextgraph` (CLI serve/init) | `_reversa_sdd/sdd/proxy-openai.md#8` | componente-novo | Binário único; init gera config YAML de exemplo |
| Adaptador de entrada HTTP | `_reversa_sdd/sdd/proxy-openai.md#8` | componente-novo | Chi; rotas `/v1/chat/completions` e `/healthz`; streaming SSE |
| Adaptador de saída LLM | `_reversa_sdd/sdd/proxy-openai.md#8` | componente-novo | Cliente por provedor (OpenAI, Anthropic, locais); porta `Provider` |
| Caso de uso `InterceptorRequisicao` | `_reversa_sdd/sdd/proxy-openai.md#8` | componente-novo | Valida, encaminha, fail-open |
| Porta `Pipeline` (no-op em Parte 1) | `_reversa_sdd/sdd/proxy-openai.md#6` (RF-04) | contrato-novo | Porta para o `compression-pipeline` (Parte 3) |
| Config (YAML + env) | `_reversa_sdd/sdd/proxy-openai.md#9` | componente-novo | `internal/config`; múltiplas chaves por provedor |

## 6. Delta no modelo de dados

- Resumo das mudanças: sem dados persistidos nesta parte; o único estado é o arquivo de configuração do usuário (gerado por `contextgraph init`). O grafo de conhecimento (SQLite) é do componente `knowledge-graph` (Parte 2).
- Detalhe completo em: `_reversa_forward/001-proxy-openai/data-delta.md`

## 7. Delta de contratos externos

| Contrato | Tipo | Arquivo de detalhe |
|----------|------|--------------------|
| `http-chat-completions` (rotas públicas do proxy + contratos upstream OpenAI/Anthropic) | HTTP | `_reversa_forward/001-proxy-openai/interfaces/http-chat-completions.md` |

## 8. Plano de migração

n/a — projeto greenfield; não há legado para migrar. O rollback operacional é apontar o `base_url` do OpenCode de volta ao provedor direto.

## 9. Riscos e mitigações

| Risco | Impacto | Probabilidade | Mitigação |
|-------|---------|---------------|-----------|
| Incompatibilidade OpenCode↔proxy (SSE/base_url) quebra o fluxo | alto | média | Testes de integração cedo com OpenCode real; fail-open encaminha o original (`_reversa_sdd/prd.md#8`) |
| Divergência de protocolo do adaptador Anthropic (formato de streaming distinto) | médio | média | OpenAI como referência; stubs por provedor; teste por contrato |
| P95 < 50 ms não atingido em máquinas lentas | baixo | baixa | Medir em benchmark com `httptest`; alvo é referência de CI, não meta de campo |
| Porta ocupada / config inválida bloqueia o arranque | baixo | baixa | Erros claros com instrução (EC-03/EC-05 da spec) |
| Escopo crescer (3 famílias de provedores) atrasa a Parte 1 | médio | média | Sequência de execução: OpenAI → locais → Anthropic; cada um é um stub testável isolado |

## 10. Critério de pronto

- [ ] Todas as ações do `actions.md` marcadas `[X]`
- [ ] `cross-check.md` (se executado) sem CRITICAL nem HIGH
- [ ] `regression-watch.md` gerado
- [ ] Re-extração reversa executada e sem regressão vermelha (recomendado, não obrigatório)

## 11. Histórico de alterações

| Data | Alteração | Autor |
|------|-----------|-------|
| 2026-11-29 | Versão inicial gerada por `/reversa-plan` | reversa |
