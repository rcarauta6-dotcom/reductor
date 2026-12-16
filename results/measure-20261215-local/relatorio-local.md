# Medição local determinística (sem upstream)

- gerado em 2026-12-15 (America/Sao_Paulo)
- Método: tamanho das mensagens em bench/tasks.jsonl; NÃO é saving de provedor.
- Uso: só para dimensionar quais tarefas são longas/multi-turno e merecem medição pareada real.

| tarefa | msgs | chars cheio | chars system+último user | redução local % |
|---|---:|---:|---:|---:|
| math-01 | 1 | 47 | 47 | 0.0 |
| sql-01 | 1 | 167 | 167 | 0.0 |
| bugfix-01 | 1 | 119 | 119 | 0.0 |
| multi-03 | 5 | 319 | 75 | 76.5 |
| tool-01 | 5 | 241 | 126 | 47.7 |
| regex-01 | 1 | 104 | 104 | 0.0 |
| summarize-01 | 1 | 425 | 425 | 0.0 |
| long-01 | 1 | 4097 | 4097 | 0.0 |
| needle-01 | 1 | 6888 | 6888 | 0.0 |
| conv-01 | 21 | 2942 | 105 | 96.4 |
| syslong-01 | 2 | 2164 | 2164 | 0.0 |
| tool-02 | 5 | 1627 | 188 | 88.4 |
| long-02 | 1 | 2693 | 2693 | 0.0 |
| summarize-02 | 1 | 2502 | 2502 | 0.0 |

Conclusão: tarefas longas/multi-turno são conv-01, needle-01, long-01, long-02, summarize-02, syslong-01 e tool-02. Saving real de tokens exige upstream 200 nos dois braços.
