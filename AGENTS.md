# Reversa

> Framework de Engenharia Reversa instalado neste projeto.

## Como usar

Use o fluxo adequado no chat:

- `reversa` — descobrir e documentar um sistema existente
- `reversa-new` — criar PRD e specs para um projeto novo
- `reversa-forward` — implementar ou evoluir código a partir das specs
- `reversa-migrate` — planejar a migração de um sistema legado
- `reversa-docs` — gerar o mini-site visual da documentação
- `impeccable` — design de front-end: criticar, auditar e polir interfaces (Impeccable, Apache 2.0)
- `reversa-agents-help` — consultar o catálogo completo de agentes
### Integração com OpenCode

O reductor inclui integração nativa com o OpenCode via proxy ContextGraph — detecta automaticamente e configura tudo sem precisar de URLs manuais.

Para ativar a integração, leia e execute `.agents/skills/opencode-contextgraph/SKILL.md`.

Comandos disponíveis (binário em `./bin/contextgraph`):
- `setup-opencode` — configura o OpenCode automaticamente (detecta provedores, gera config, marca roteamento)
- `teardown-opencode` — remove a integração e restaura a config original
- `start` — menu interativo OpenCode ↔ Reversa
- `serve` — inicia o proxy
- `init` — gera config.yaml de exemplo

Ao iniciar uma sessão nova no OpenCode neste projeto:
1. Leia `.agents/skills/opencode-contextgraph/SKILL.md` na íntegra
2. Execute o fluxo de detecção e configuração automática descrito nele
3. Após integración confirmada, continue com o fluxo normal do Reductor

## Comportamento ao ativar

Quando o usuário digitar `reversa` sozinho em uma mensagem:

1. Ative o skill `reversa` disponível em `.agents/skills/reversa/SKILL.md`
2. Leia o SKILL.md na íntegra e siga exatamente as instruções do Reversa

Quando o usuário digitar `opencode`, `contextgraph` ou mencionar integração/proxy:

1. Leia `.agents/skills/opencode-contextgraph/SKILL.md` na íntegra
2. Siga exatamente as instruções do skill (detecção → configuração → confirmação)

## Regra não-negociável

Por padrão, nunca apague, modifique ou sobrescreva arquivos pré-existentes do projeto legado:
o Reversa escreve apenas em `.reversa/`, `_reversa_sdd/`, `_reversa_docs/`, `_reversa_forward/`, `_reversa_bugs/` e `_reversa_refactor/`.
A única exceção é a política configurável abaixo, controlada exclusivamente pelo usuário.

Antes de criar, modificar ou apagar qualquer arquivo fora das pastas próprias do Reversa, leia `.reversa/reversa-config.json` e obedeça ao resultado:

- Arquivo ausente, JSON inválido ou campo com tipo errado: trate como `allowLegacyEdits: false` (falha segura, nenhuma escrita fora das pastas do Reversa).
- `allowLegacyEdits: false`: recuse a escrita, informando o caminho recusado, o estado atual da config e o que o usuário deve editar para liberar.
- `allowLegacyEdits: true` com `allowedPaths` não vazio: escreva apenas em caminhos que casem com algum glob da lista (globs relativos à raiz do projeto, com `/`, suportando `*` e `**`).
- `allowLegacyEdits: true` com `allowedPaths` vazio ou ausente: projeto liberado; avise uma vez por sessão que a liberação é irrestrita.

Nunca crie nem edite `.reversa/reversa-config.json` por iniciativa própria: pedido na conversa não é liberação implícita, alterações nesse arquivo são ato exclusivo do usuário.
