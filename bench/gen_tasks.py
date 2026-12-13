import json

multi = {"id": "multi-03", "name": "Multiturno Git", "tags": ["medium", "conversation"],
         "check": {"type": "contains", "value": "git"},
         "messages": [
             {"role": "user", "content": "Qual o comando para desfazer um commit sem perder o trabalho?"},
             {"role": "assistant", "content": "Use git revert HEAD para anular o ultimo commit com um commit novo."},
             {"role": "user", "content": "E se eu quiser voltar 3 commits mantendo as mudancas no staging?"},
             {"role": "assistant", "content": "git reset --soft HEAD~3 mantem as mudancas no index."},
             {"role": "user", "content": "Resuma em uma frase o que aprendemos nesta conversa sobre desfazer commits."}]}
print(json.dumps(multi, ensure_ascii=False))

tool = {"id": "tool-01", "name": "Ferramenta + resultado", "tags": ["medium", "tool"],
        "check": {"type": "contains", "value": "relatorio.pdf"},
        "messages": [
            {"role": "system", "content": "Voce e um assistente. Use a ferramenta ls quando precisar listar arquivos."},
            {"role": "user", "content": "Qual e o maior arquivo nesta pasta?"},
            {"role": "assistant", "content": "", "tool_calls": [{"id": "c1", "type": "function", "function": {"name": "ls", "arguments": "{}"}}]},
            {"role": "tool", "tool_call_id": "c1", "content": "docs/  relatorio.pdf (452341 bytes)  main.go (1024 bytes)  README.md (812 bytes)"},
            {"role": "user", "content": "Com base no resultado acima, qual arquivo e o maior?"}]}
print(json.dumps(tool, ensure_ascii=False))

regex = {"id": "regex-01", "name": "Explicar regex", "tags": ["small", "deterministic"],
         "check": {"type": "contains", "value": "3"},
         "messages": [{"role": "user", "content": "Quantos digitos o prefixo deve ter para casar com a expressao regular ^\\d{3}-? Responda so com o numero."}]}
print(json.dumps(regex, ensure_ascii=False))

summarize = {"id": "summarize-01", "name": "Resumo curto", "tags": ["medium", "writing"],
             "check": {"type": "max_words", "value": 15},
             "messages": [{"role": "user", "content": "Texto: O time de engenharia descobriu que 40% das chamadas de API repetem o mesmo contexto de conversa, o que eleva o custo por pedido. A solucao proposta e um proxy que compacta o historico mantendo as informacoes essenciais, medido por comparacao pareada entre chamada direta e chamada pelo proxy. O experimento usa 50 repeticoes por tarefa, com teste de Wilcoxon para validade estatistica. Resuma em no maximo 15 palavras."}]}
print(json.dumps(summarize, ensure_ascii=False))
