# Relatorio da massa de teste

- direto: http://localhost:20128/v1  |  proxy: http://127.0.0.1:8080/v1  |  provider: omniroute
- model: agnes-2.5-flash  |  reps por tarefa: 5
- gerado em 2026-12-08T14:40:07.565456+00:00

| tarefa | reps | 200s dir/prox | check dir/prox | prompt medio dir/prox | saving% prompt | deu certo |
|---|---|---|---|---|---|---|
| math-01 | 5 | 5/0 | 100%/0% | 330/0 | +100.0 | NAO |
| sql-01 | 5 | 5/0 | 100%/0% | 358/0 | +100.0 | NAO |
| bugfix-01 | 5 | 5/0 | 20%/0% | 346/0 | +100.0 | NAO |
| multi-03 | 5 | 5/0 | 100%/0% | 409/0 | +100.0 | NAO |
| tool-01 | 5 | 5/0 | 100%/0% | 415/0 | +100.0 | NAO |
| regex-01 | 5 | 5/0 | 100%/0% | 344/0 | +100.0 | NAO |
| summarize-01 | 5 | 5/0 | 100%/0% | 418/0 | +100.0 | NAO |
| long-01 | 5 | 5/0 | 100%/0% | 1606/0 | +100.0 | NAO |

Legenda: `check` = respostas que passaram no criterio da tarefa; `saving% prompt` = 1 - (medio proxy / medio direto); `deu certo` = 100% status 200 e >= 50% check nos dois bracos.

Chamar depois para o saving% pareado agregado:
  python3 scripts/analyze-usage.py --control results/direto.jsonl --proxy results/reductor.jsonl
