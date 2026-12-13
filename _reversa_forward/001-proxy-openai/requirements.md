# Requirements: Proxy OpenAI-compatível (Parte 1)

> Identificador: `001-proxy-openai`
> Data: `2026-11-29`
> Pasta da extração reversa: `_reversa_sdd/`
> Confidência: 🟢 CONFIRMADO, 🟡 INFERIDO, 🔴 LACUNA / DÚVIDA

## 1. Resumo executivo

- Entrega o binário `contextgraph` (Go) que expõe `/v1/chat/completions` compatível com o protocolo OpenAI, com streaming SSE (Server-Sent Events), encaminhando ao provedor configurado em modo pass-through (reencaminhamento sem modificação de bytes).
- Para Renato (dev OpenCode, sessão única, loopback): pré-requisito para apontar o OpenCode ao proxy e desativar a compactação nativa.
- Resolve o problema de que, sem o proxy no ar, não há como plugar as camadas de compressão (Parte 3) nem de integrar o OpenCode (Parte 2) sem perda de decisões.
- A Parte 1 não comprime: as camadas L0–L5 chegam depois, com flags desligadas por padrão.

## 2. Contexto a partir do legado

> Projeto greenfield: as "fontes da pipeline" são os artefatos do `/reversa-new` em `_reversa_sdd/`.

| Fonte | Trecho relevante | Confidência |
|-------|------------------|-------------|
| `_reversa_sdd/prd.md#4` (escopo in) | Proxy `contextgraph` Go 1.22+, `/v1/chat/completions` + SSE; marcos "em partes" (Parte 1 = proxy no ar + OpenCode apontando para ele) | 🟡 |
| `_reversa_sdd/prd.md#5` (não-objetivos) | Sem multiusuário/GUI; sem alterar OpenCode; exclusão de chaves/billing ainda a confirmar | 🟡 |
| `_reversa_sdd/sdd/proxy-openai.md#6` (RFs) | RF-01 a RF-08 com critérios de aceite; fail-open obrigatório | 🟡 |
| `_reversa_sdd/sdd/proxy-openai.md#7` (RNFs) | P95 de pass-through (valor ABERTO, referência < 50 ms); portabilidade; logs estruturados | 🟡 |
| `_reversa_sdd/sdd/proxy-openai.md#11` (edge cases) | EC-01 a EC-06 (provedor fora, JSON inválido, config ausente, falha interna, porta ocupada, cliente desconecta) | 🟡 |
| `_reversa_sdd/newproject-brief.md#2` (ADR) | Stack fixa: Go 1.22+, binário único, sem CGO, cliente LLM via HTTP nativo, config YAML + env | 🟢 |
| `_reversa_sdd/personas.md#1` | Persona Renato: dev avançado, OpenCode, sessões de horas, janela grande | 🟡 |

## 3. Personas e cenários de uso

| Persona | Objetivo | Cenário-chave |
|---------|----------|---------------|
| Renato (Dev OpenCode) | Rode sessões longas sem perda de contexto e sem break do fluxo | Rode `contextgraph serve`, aponte `base_url` do OpenCode para `127.0.0.1:8080` e a sessão flua com streaming SSE |

## 4. Regras de negócio novas ou alteradas

> Projeto greenfield: não há `domain.md`; todas as regras são **novas** e ancoradas nas fontes acima.

1. **RN-01:** O proxy escuta exclusivamente em loopback (`127.0.0.1`); não há autenticação, pois o uso é de usuário único. 🟡
   - Origem: `_reversa_sdd/sdd/proxy-openai.md#12`
   - Tipo: nova
2. **RN-02:** Em regime pass-through, o payload segue byte a byte idêntico; qualquer falha interna faz fail-open (encaminha a requisição original sem modificações) e registra warning estruturado. 🟡
   - Origem: `_reversa_sdd/sdd/proxy-openai.md#6` (RF-03, RF-04) e ADR (mitigação de risco de fidelidade)
   - Tipo: nova
3. **RN-03:** A configuração suporta múltiplas chaves de API por provedor; para chaves sensíveis, pode ser usada referência a variável de ambiente como alternativa em vez de gravar a chave no arquivo. 🟡
   - Origem: decisão do usuário na sessão de esclarecimentos de 2026-11-29 (Q2)
   - Tipo: nova
4. **RN-04:** Se o cliente desconecta no meio de um streaming SSE, o stream upstream é cancelado e os recursos liberados. 🟡
   - Origem: `_reversa_sdd/sdd/proxy-openai.md#11` (EC-06)
   - Tipo: nova

## 5. Requisitos Funcionais

| ID | Requisito | Prioridade | Critério de aceite | Confidência |
|----|-----------|------------|--------------------|-------------|
| RF-01 | O sistema deve expor POST `/v1/chat/completions` no listener configurado (padrão `127.0.0.1:8080`), aceitando o schema OpenAI de chat completions | Must | Requisição OpenAI válida retorna 200 e corpo compatível com o schema OpenAI | 🟡 |
| RF-02 | O sistema deve suportar streaming SSE quando `stream: true`, emitindo cada evento assim que chega, sem aguardar a resposta completa | Must | Com `stream: true`, o primeiro evento SSE é emitido antes do fim da resposta do provedor | 🟡 |
| RF-03 | O sistema deve encaminhar a requisição ao provedor configurado e reenviar a resposta do provedor ao cliente, sem modificar o payload | Must | Em pass-through, o corpo respondido é idêntico ao corpo do provedor | 🟡 |
| RF-04 | O sistema deve, em qualquer falha interna do pipeline, encaminhar a requisição original sem modificações (fail-open) e registrar warning estruturado | Must | Com falha interna simulada, o cliente recebe a resposta do provedor para o payload não modificado | 🟡 |
| RF-05 | O binário deve fornecer `contextgraph serve` (inicia o proxy) e `contextgraph init` (gera config YAML de exemplo) | Must | Os dois comandos existem, terminam com código 0 e produzem os artefatos esperados | 🟡 |
| RF-06 | O sistema deve carregar configuração via YAML com override por variáveis de ambiente | Should | Chave sobreposta é resolvida pelo valor da variável de ambiente | 🟡 |
| RF-07 | O adaptador de provedor deve ser extensível (novo provedor plugável) sem alterar o núcleo; a Parte 1 fornece adaptadores para OpenAI (protocolo OpenAI), Anthropic (nativo) e locais (protocolo OpenAI) | Should | Um stub de provedor alternativo compila e passa o teste de integração sem tocar no core | 🟡 |
| RF-08 | O sistema deve responder 400 com erro JSON estruturado para JSON malformado em `/v1/chat/completions` | Could | POST com corpo inválido retorna 400 e nada é encaminhado ao provedor | 🟡 |
| RF-09 | O sistema deve responder GET `/healthz` com 200 para monitorar disponibilidade | Should | GET `/healthz` retorna 200 enquanto o proxy está ativo | 🟡 |

## 6. Requisitos Não Funcionais

| Tipo | Requisito | Evidência ou justificativa | Confidência |
|------|-----------|----------------------------|-------------|
| Desempenho | Latência P95 (percentil 95) em pass-through, sem chamar LLM, abaixo de 50 ms | Alvo fechado na sessão de esclarecimentos de 2026-11-29 (Q3) | 🟡 |
| Portabilidade | Binário único para linux/darwin/windows, amd64/arm64 | Restrição técnica do ADR (stack fixa) | 🟢 |
| Observabilidade | Logs estruturados em JSON: 1 evento por requisição com duração, provedor e status | ADR (stack fixa) + spec RNF-03 | 🟢 |
| Memória | Sem buffering completo de streams SSE | Spec RNF-04 (limite ABERTO) | 🟡 |
| Segurança | Escuta somente em loopback; sem autenticação; múltiplas chaves de API por provedor suportadas na config, com referência a variável de ambiente como alternativa para chaves sensíveis | Sessão de esclarecimentos 2026-11-29 (Q2) | 🟡 |

## 7. Critérios de Aceitação

```gherkin
Cenário: Requisição válida em pass-through
  Dado `contextgraph serve` está ativo em 127.0.0.1:8080 com provedor configurado
  Quando o OpenCode faz POST em /v1/chat/completions com payload válido e `stream: false`
  Então a resposta é 200 e o corpo é idêntico ao corpo do provedor

Cenário: Streaming SSE
  Dado o proxy está ativo
  Quando o cliente faz POST em /v1/chat/completions com `stream: true`
  Então o primeiro evento SSE é emitido sem aguardar a resposta completa do provedor

Cenário: JSON malformado
  Dado o proxy está ativo
  Quando o cliente faz POST em /v1/chat/completions com corpo JSON inválido
  Então a resposta é 400 com erro JSON estruturado e nada é encaminhado ao provedor

Cenário: Provedor indisponível
  Dado o provedor upstream responde 5xx ou estoura o timeout
  Quando o cliente faz POST em /v1/chat/completions
  Então a resposta é 502/504 com log estruturado contendo duração, provedor e status

Cenário: Falha interna (fail-open)
  Dado uma etapa interna do pipeline retorna erro
  Quando o cliente faz POST em /v1/chat/completions
  Então o payload original é encaminhado ao provedor e um warning estruturado é registrado

Cenário: Configuração ausente
  Dado o arquivo de configuração não existe
  Quando o usuário executa `contextgraph serve`
  Então o binário termina com código não-zero e instruções claras para rodar `contextgraph init`

Cenário: Geração da configuração
  Dado um ambiente sem arquivo de configuração
  Quando o usuário executa `contextgraph init`
  Então um arquivo YAML de exemplo é gerado, com provedor, porta e referência de variável de ambiente para a chave

Cenário: Override por variável de ambiente
  Dado a configuração YAML define um valor para uma chave
  E a variável de ambiente correspondente define outro valor
  Quando `contextgraph serve` inicia
  Então o valor da variável de ambiente prevalece

Cenário: Cliente desconecta no streaming
  Dado uma resposta SSE está em andamento
  Quando o cliente derruba a conexão
  Então o stream upstream é cancelado e os recursos são liberados, com log

Cenário: Provedor alternativo extensível
  Dado a configuração registra um provedor alternativo
  Quando o cliente faz POST em /v1/chat/completions
  Então o corpo respondido é o corpo do provedor alternativo, sem alteração no núcleo

Cenário: Porta em uso
  Dado outra aplicação já escuta na porta configurada
  Quando o usuário executa `contextgraph serve`
  Então o binário termina com código não-zero e erro claro indicando a porta em uso

Cenário: Verificação de saúde
  Dado o proxy está ativo
  Quando o cliente faz GET em /healthz
  Então a resposta é 200 com corpo `ok`
```

## 8. Prioridade MoSCoW

| Item | MoSCoW | Justificativa |
|------|--------|---------------|
| RF-01, RF-02, RF-03 | Must | Núcleo da Parte 1: rota OpenAI, SSE e pass-through |
| RF-04 | Must | Fail-open é mitigação de risco do ADR (nunca perder a requisição original) |
| RF-05 | Must | Sem o CLI não há como iniciar nem configurar o proxy |
| RF-06, RF-07, RF-09 | Should | Configurabilidade, extensibilidade e monitoramento |
| RF-08 | Could | Validação de entrada; não bloqueia o fluxo principal |
| RNF de desempenho | Should | P95 é alvo de medição; valor a fechar nas Lacunas |

## 9. Esclarecimentos

### Sessão 2026-11-29

- **Q:** Qual escopo de provedores a Parte 1 suporta?
  **R:** OpenAI (protocolo OpenAI) + Anthropic (nativo) + locais (protocolo OpenAI).
- **Q:** A exclusão de gestão de chaves API e billing é definitiva?
  **R:** Billing/charge é definitivamente fora de escopo. A configuração suporta múltiplas chaves por provedor, com referência a variável de ambiente como alternativa para chaves sensíveis.
- **Q:** Qual o alvo de P95 de overhead em pass-through?
  **R:** P95 < 50 ms (sem chamar LLM).

## 10. Lacunas

n/a — todas as lacunas foram resolvidas na sessão de esclarecimentos de 2026-11-29.

## 11. Histórico de alterações

| Data | Alteração | Autor |
|------|-----------|-------|
| 2026-11-29 | Versão inicial gerada por `/reversa-requirements` | reversa |
| 2026-11-29 | Sessão de esclarecimentos: resolv. Q1 (provedores), Q2 (chaves), Q3 (P95); atualiz. RF-07, RN-03, RNF; zerou Lacunas | reversa-clarify |
