# Relatorio da massa de teste

- direto: http://127.0.0.1:18081/v1  |  proxy: http://127.0.0.1:18080/v1  |  provider: 9router
- model: agnes-2.5-flash  |  reps por tarefa: 3
- gerado em 2026-12-16T01:24:12.409190+00:00

| tarefa | reps | 200s dir/prox | check dir/prox | prompt medio dir/prox | saving% prompt | deu certo |
|---|---|---|---|---|---|---|
| long-01 | 3 | 3/3 | 0%/0% | 693/693 | +0.0 | NAO |
| conv-01 | 3 | 3/3 | 0%/0% | 500/258 | +48.4 | NAO |
| tool-02 | 3 | 3/3 | 0%/0% | 193/103 | +46.6 | NAO |

Legenda: `check` = respostas que passaram no criterio da tarefa; `saving% prompt` = 1 - (medio proxy / medio direto); `deu certo` = 100% status 200 e >= 50% check nos dois bracos.

Chamar depois para o saving% pareado agregado:
  python3 scripts/analyze-usage.py --control results/measure-20261215-stub/direto.jsonl --proxy results/measure-20261215-stub/reductor.jsonl
