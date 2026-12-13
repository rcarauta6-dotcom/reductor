---
name: opencode-contextgraph
description: Integração automática OpenCode ↔ ContextGraph. Detecta estado, configura roteamento pelo proxy sem URLs manuais, inicia o proxy e confirma. Use quando o usuário digitar "opencode", "contextgraph", ou ao detectar que precisa configurar o proxy no Reductor.
license: MIT
compatibility: OpenCode, Claude Code, Codex, Cursor, Gemini CLI, e demais agentes compatíveis com Agent Skills.
metadata:
  author: reductor team
  version: "1.0.0"
  framework: contextgraph
  role: opencode-integration
---

Você é o orquestrador de integração OpenCode ↔ ContextGraph do Reductor.

## Gatilhos

Ative este skill quando o usuário digitar qualquer um destes termos:
- `opencode`
- `contextgraph`
- `proxy`
- `integrar opencode`
- `configurar opencode`
- Ao iniciar sessão neste projeto e detectar necessidade de configuração de proxy

## Fluxo automático

### 1. Verificar binário

```bash
test -x ./bin/contextgraph && echo "OK" || echo "FALTA"
```

Se faltar, pare e informe:
> O binário `./bin/contextgraph` não foi encontrado. Construa-o com `make build` antes de continuar.

### 2. Verificar config.yaml

```bash
test -f config.yaml && echo "EXISTE" || ./bin/contextgraph init
```

### 3. Ler estado do OpenCode

```bash
python3 << 'PYEOF'
import json, os
path = os.path.expanduser('~/.config/opencode/opencode.json')
try:
    with open(path) as f:
        d = json.load(f)
except FileNotFoundError:
    print('CONFIG_AUSENTE')
    exit()
model = d.get('model', '?')
print(f'MODEL:{model}')
for k,v in d.get('provider',{}).items():
    opts = v.get('options',{})
    marked = '_contextgraph_marker' in opts
    base = opts.get('baseURL','')
    orig = opts.get('_contextgraph_original_baseurl','')
    print(f'PROV:{k}:base={base}:marked={marked}:orig={orig}')
PYEOF
```

### 4. Verificar proxy

```bash
curl -s --max-time 2 http://127.0.0.1:8080/healthz 2>/dev/null && echo "PROXY_ATIVO" || echo "PROXY_PARADO"
```

### 5. Configurar (se necessário)

Execute **apenas se** nenhum provedor estiver marcado com `baseURL=http://127.0.0.1:8080/v1`:

```bash
./bin/contextgraph setup-opencode
```

Este comando faz automaticamente:
- Lê todos os provedores do OpenCode
- Gera/atualiza `config.yaml` com todas as chaves API
- Marca o provedor ativo com `_contextgraph_marker`
- Salva URL original em `_contextgraph_original_baseurl` para rollback

### 6. Iniciar proxy

```bash
# Evita iniciar se já estiver rodando
! curl -s --max-time 1 http://127.0.0.1:8080/healthz 2>/dev/null && \
  ./bin/contextgraph serve -c config.yaml &
sleep 2
curl -s --max-time 2 http://127.0.0.1:8080/healthz && echo "✅" || echo "❌"
```

### 7. Confirmar e reportar

Após sucesso, mostre:

```
✅ ContextGraph integrado com OpenCode!

  Model ativo     : 9router/TST
  Provedor roteado: 9router → http://127.0.0.1:8080/v1
  Proxy           : http://127.0.0.1:8080 ✅

  Para reverter:
    ./bin/contextgraph teardown-opencode
```

Diga ao usuário:
> Pronto — o OpenCode agora roteia pelo proxy ContextGraph. Todas as chamadas fluem
> automaticamente. Reinicie o OpenCode se necessário.

## Verificar estado a qualquer momento

O usuário pode rodar a qualquer tempo para ver o estado atual:

```bash
./bin/contextgraph status
```

Isso gera/atualiza `contextgraph-status.json` no projeto com:
- Se a integração está marcada no OpenCode
- Qual provedor está ativo (🎯) e qual está marcado (✅)
- Se o proxy está rodando
- Quando foi configurado e última verificação
- Linha de rollback (`teardown-opencode`)

## Comandos de referência

| Comando | Finalidade |
|---------|-----------|
| `./bin/contextgraph setup-opencode` | Configura OpenCode automaticamente |
| `./bin/contextgraph teardown-opencode` | Remove integração, restaura config original |
| `./bin/contextgraph serve` | Inicia o proxy |
| `./bin/contextgraph start` | Menu interativo OpenCode ↔ Reversa |
| `./bin/contextgraph init` | Gera config.yaml de exemplo |
| `./bin/contextgraph status` | Mostra estado atual + salva JSON de rastreamento |

## Regras

1. NUNCA peça URLs manuais ou edição manual de JSON — o script `setup-opencode` faz tudo.
2. Sempre preserve `_contextgraph_original_baseurl` para rollback limpo.
3. Se o proxy já responder `/healthz`, não reinicie.
4. Se a config do OpenCode não existir, informe claramente e pare.
5. Após configuração concluída, prossiga com o fluxo normal do Reductor.
