# Relatorio da massa de teste

- direto: http://127.0.0.1:20128/v1  |  proxy: http://127.0.0.1:18080/v1  |  provider: 9router
- model: agnes-2.5-flash  |  reps por tarefa: 1
- gerado em 2026-12-16T01:22:00.437482+00:00

| tarefa | reps | 200s dir/prox | check dir/prox | prompt medio dir/prox | saving% prompt | deu certo |
|---|---|---|---|---|---|---|
| long-01 | 1 | 0/0 | 0%/0% | 0/0 | +0.0 | NAO |

Legenda: `check` = respostas que passaram no criterio da tarefa; `saving% prompt` = 1 - (medio proxy / medio direto); `deu certo` = 100% status 200 e >= 50% check nos dois bracos.

Chamar depois para o saving% pareado agregado:
  python3 scripts/analyze-usage.py --control results/measure-20261215-preflight/direto.jsonl --proxy results/measure-20261215-preflight/reductor.jsonl
