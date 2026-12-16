# Medição 2026-12-15 — conclusão honesta

## O que foi medido

1. **Pré-voo com provedor real (upstream 127.0.0.1:20128/v1)**
   - `results/measure-20261215-preflight/`: direto e proxy ambos `404`
     `No active credentials for provider: openai` para `agnes-2.5-flash`.
   - O catálogo atual do upstream (118 modelos) não contém `agnes-2.5-flash`.
   - Tentativas com modelos do catálogo retornaram 401/403/410/503/timeout.
   - Logo, **não há saving real de provedor publicável hoje** com esse upstream.

2. **Determinístico local (sem rede)**
   - `results/measure-20261215-local/relatorio-local.md`
   - Serve só para dimensionar tarefas longas/multi-turno.
   - Não é evidência de economia cobrada pelo provedor.

3. **Stub local (validação de encanamento, NÃO provedor real)**
   - `results/measure-20261215-stub/`
   - Proxy novo em 18080 + stub em 18081: 200 nos dois braços.
   - `conv-01` saving de prompt +48.4% e `tool-02` +46.6% nesse stub.
   - `check` 0% porque o stub não implementa os critérios das tarefas.
   - Portanto: prova que proxy+script funcionam; **não prova saving% real**.

## Comportamental (testes Go, com timeout)

- `TestExtrairTiposEDedup`, `TestGrafoPipelineExtraiAutomaticamente` e
  `TestGrafoPipelineComprimeEEstaCongelado` passam.
- Isso prova extração → projeção → freeze/marcador em teste, sem upstream.

## Para obter o número publicável

1. Apontar `base_url` para um upstream/modelo que retorne 200 com usage.
2. Rodar o pareado completo (direto × proxy) na mesma janela.
3. Só então reportar saving% e checks; o relatório antigo de 08/12 (+100% com proxy 0/5) deve ser descartado.
