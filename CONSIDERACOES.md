# Considerações — Posicionamento Competitivo e Diferenciais

> Análise comparativa do sistema **Reductor (Reversa + ContextGraph)** em relação a
> soluções existentes no mercado.
>
> **Base da análise:** `README.md`, `AGENTS.md` e `.agents/skills/*/SKILL.md` deste
> repositório. **Enquadramento:** estudo de doutorado.
> **Data da análise:** 14/12/2026.
>
> Nota: a lista de concorrentes reflete o estado da arte consolidado na data acima;
> o mercado de agentes de IA e gateways de LLM muda rapidamente e deve ser
> reavaliado antes de cada defesa/publicação.

---

## 1. O que o sistema é, na prática

| Parte | O que faz | Onde vive |
|-------|----------|-----------|
| **Reversa** | Catálogo de skills‑agentes de **SDD (Spec‑Driven Development)** cobrindo todo o ciclo: *reversa* (escavação do legado) → *ideação* → *forward* (spec→código) → *migração* → *bugs* → *refatoração* → *pricing* → *docs*, com rastreabilidade `SPEC↔CODE↔TEST↔BUG` | `.agents/skills/`, `AGENTS.md` |
| **ContextGraph** | Proxy Go, OpenAI‑compatível, multi‑provedor, **fail‑open**, com **redução determinística de contexto** (modos `smart` = IDF + recência; `trunc` = poda cega) e front de Pareto medido | `cmd/`, `internal/`, `bin/` |

O posicionamento não é "mais um agente de código" nem "mais um scanner de qualidade":
é um **sistema de engenharia reversa com governança e rastreabilidade**, mais um
**proxy de redução de contexto determinístico e mensurável**.

---

## 2. Mapa de concorrentes por categoria

| Categoria | Concorrentes típicos | Onde o sistema **perde** | Onde **ganha** |
|-----------|----------------------|--------------------------|----------------|
| Análise estática / qualidade | SonarQube, Checkmarx, Snyk, Coverity, CodeQL, Semgrep | Determinismo, décadas de maturidade, SLA enterprise, comunidade enorme | — |
| Mapeamento / documentação de dependência | Doxygen, CodeSee, NDepend, Understand, SourceTrail | Escala e adoção histórica | Rastreabilidade centrada em spec |
| Agentes de código (frente) | Copilot Workspace, Cursor, Claude Code, Codex, Devin, Cline, Aider, SWE‑agent, OpenHands | Autonomia, velocidade, "só funciona" | — |
| Orquestração multi‑agente genérica | AutoGen, CrewAI, LangGraph, OpenAI Swarm, LangChain | Prontidão e ecossistema | **Especialização** no ciclo legado→spec |
| Modernização de legado | Ferramentas MS/IBM, AlphaCodium, CodeTransformer (pesquisa) | Toolchain dedicada por linguagem | — |
| Gateways / gerenciamento de contexto LLM | LiteLLM, Portkey, OpenRouter | Roteamento/keys pronto | **Redução determinística + evidência experimental** |

---

## 3. Vantagens genuínas

1. **Ciclo fechado único** — nenhuma solução amarra *reversa → ideação → forward →
   migração → bugs → pricing* sob **uma** rastreabilidade. SDD de ponta a ponta.
2. **Governança humano‑no‑loop** — checkpoints bloqueantes, decisões humanas
   registradas (`decision.md`), menus de escolha. Diferencia‑se de agentes
   autônomos "sem freio".
3. **Escala epistêmica** — cada claim carrega confiança:
   🟢 CONFIRMADO / 🟡 INFERIDO / 🔴 LACUNA. Concorrentes de IA entregam tudo
   no mesmo tom.
4. **Imutabilidade do legado** — escreve apenas em pastas próprias; seguro sobre
   sistemas vivos.
5. **Portabilidade cross‑harness** — Agent Skills compatíveis com Claude Code,
   Codex, Cursor e Gemini CLI; não preso a uma engine.
6. **Pricing integrado** — time de precificação (esforço/valor/mercado), quase
   inexistente em ferramentas de desenvolvimento.
7. **ContextGraph como diferencial de pesquisa** — redução **determinística e
   fail‑open** com *front de Pareto* e *teste pareado* (Wilcoxon). Gateways de
   mercado roteam chaves; poucos medem a qualidade da compressão.

---

## 4. Desvantagens / limitações (visão crítica)

1. **Maturidade / ecossistema** — projeto novo, comunidade pequena, sem
   track‑record enterprise contra SonarQube/Checkmarx.
2. **Dependência de LLM** — a qualidade varia com o modelo; há mitigação (escala
   de confiança) mas **não** a verificação determinística de análise estática.
3. **Orquestração manual + gates humanos** — mais lento que sistemas
   totalmente autônomos; o "freio" é custo operacional.
4. **Sem verificação comportamental embutida** — o proxy reduz contexto mas não
   testa; a prova de regressão fica a cargo do host.
5. **Complexidade / onboarding alto** — dezenas de skills; curva de aprendizado
   pesada.
6. **Limites da redução** — os próprios benchmarks mostram que em corte profundo
   (p90) até `smart` + `recency` falha; não é panaceia.
7. **Sem SLA / suporte comercial** e padrão Agent Skills ainda novo, com
   adoção desigual entre engines.

---

## 5. Diferenciais (o "fosso")

- **SDD com rastreabilidade total + governança humana** — o combo que ninguém
  entrega inteiro.
- **Redução determinística de contexto com evidência de Pareto** — nicho
  acadêmico‑industrial pouco disputado; bom capítulo de tese.
- **Especialização em legado** (escavação, "soul", ADRs retroativos via Git,
  migração com decisão de paradigma) onde agentes genéricos são fracos.

---

## 6. Posicionamento (elevator pitch)

> O Reductor não compete com *análise estática* nem com *agentes autônomos de
> código*; ocupa o gap do **ciclo de vida completo legado→spec→migração com
> governança e rastreabilidade**, e o ContextGraph diferencia‑se pela
> **redução de contexto determinística e mensurável** — algo que gateways de
> mercado não fazem.

---

## 7. Lacunas de pesquisa (sugestões para a tese)

- **G1 — Comparação controlada SDD vs. agentes autônomos:** medir custo
  (tempo/tokens), taxa de retrabalho e confiança humana em migrações reais.
- **G2 — Eficácia da redução determinística de contexto:** estender o front de
  Pareto a mais tarefas, modelos e níveis de corte; publicar a suíte.
- **G3 — Adoção do padrão Agent Skills:** mapear compatibilidade real entre
  harnesses e custos de portabilidade.
- **G4 — Verificação comportamental:** adicionar oráculo legado (golden files)
  ao ContextGraph/pipeline para fechar a lacuna do §4.4.

---

*Documento gerado a partir da análise do repositório `reductor`. Atualizar a
data e as seções 2 e 7 antes de cada reavaliação.*
