# Data Delta: Proxy OpenAI-compatível (Parte 1)

> Identificador: `001-proxy-openai`
> Data: `2026-11-29`
> Autor: reversa-plan

## Resumo

**Nenhuma persistência nesta parte.** O componente `knowledge-graph` (SQLite, Parte 2) é que introduz o modelo de dados; o proxy da Parte 1 é stateless.

## Diff conceitual sobre o modelo extraído

| Objeto | Origem | Status |
|--------|--------|--------|
| `Config` (arquivo YAML do usuário) | `_reversa_sdd/sdd/proxy-openai.md#9` | novo — estado único da parte |
| `GrafoDeConhecimento` / `nos` / `arestas` | `_reversa_sdd/sdd/knowledge-graph.md#9` | adiado — Parte 2, fora deste delta |

## Novos campos

`Config` (referência `_reversa_sdd/sdd/proxy-openai.md#9`, estendido pela decisão de clarify Q2):

| Campo | Tipo | Observação |
|-------|------|-----------|
| `provider` | string | provedor padrão (ex.: `openai`, `anthropic`, `local`) |
| `base_url_provedor` | string | URL do endpoint do provedor |
| `keys` | mapa provider → lista | múltiplas chaves por provedor (Q2); referência a variável de ambiente suportada |
| `listen` | string | ex.: `127.0.0.1:8080` |

## Campos removidos

n/a — não há modelo pré-existente.

## Migrações necessárias

n/a — sem banco nesta parte. A futura migração do `knowledge-graph` (schema v1: `sacoes`, `nos`, `arestas`) é de responsabilidade da Parte 2 (`_reversa_sdd/sdd/knowledge-graph.md#9`).

## Histórico

| Data | Alteração | Autor |
|------|-----------|-------|
| 2026-11-29 | Versão inicial gerada por `/reversa-plan` | reversa |
