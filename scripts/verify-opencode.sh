#!/usr/bin/env bash
# verify-opencode.sh — verificação ponta a ponta da integração OpenCode ↔ ContextGraph
# Usa: curl, jq (opcional), bash 4+
set -euo pipefail

PROXY="http://127.0.0.1:8080"
PASS=0
FAIL=0
WARN=0

ok()   { PASS=$((PASS + 1)); echo "  ✅ $1"; }
fail() { FAIL=$((FAIL + 1)); echo "  ❌ $1"; }
warn() { WARN=$((WARN + 1)); echo "  ⚠  $1"; }

echo "╔══════════════════════════════════════════╗"
echo "║  Verificação E2E — Integração OpenCode   ║"
echo "╚══════════════════════════════════════════╝"
echo ""

# --- Pré-requisitos ---
echo "[Pré-requisitos]"

if ! command -v curl &>/dev/null; then
    fail "curl não instalado"
    exit 1
else
    ok "curl disponível"
fi

BINARY="${BINARY:-./bin/contextgraph}"
if [ ! -x "$BINARY" ]; then
    warn "binário não encontrado em $BINARY — tente 'make build' primeiro"
fi

# --- Status do proxy ---
echo ""
echo "[Proxy]"

if curl -sf "${PROXY}/healthz" &>/dev/null; then
    ok "Proxy respondendo em ${PROXY}/healthz"
else
    fail "Proxy não respondendo em ${PROXY}/healthz"
    echo "  Dica: rode './bin/contextgraph serve &' e tente novamente."
fi

# --- Verifica se OpenCode está configurado ---
echo ""
echo "[OpenCode config]"

OC_CONFIG="${OC_CONFIG:-${HOME}/.config/opencode/opencode.json}"
if [ ! -f "$OC_CONFIG" ]; then
    warn "Config do OpenCode não encontrada em $OC_CONFIG"
    echo "  Rode 'contextgraph setup-opencode' para configurar automaticamente."
else
    ok "Config do OpenCode encontrada em $OC_CONFIG"

    if command -v jq &>/dev/null; then
        # Checa se há provedor marcado pelo contextgraph
        MARKED=$(jq -r '[.provider | to_entries[] | select(.value.options._contextgraph_marker == "contextgraph-proxy") | .key] | first // empty' "$OC_CONFIG" 2>/dev/null || true)
        if [ -n "$MARKED" ]; then
            ok "Provedor '$MARKED' está marcado pelo ContextGraph"
        else
            warn "Nenhum provedor marcado pelo ContextGraph encontrado na config"
        fi

        BASE_URL=$(jq -r "[.provider | to_entries[] | select(.value.options._contextgraph_marker == \"contextgraph-proxy\") | .value.options.baseURL] | first // empty" "$OC_CONFIG" 2>/dev/null || true)
        if [ -n "$BASE_URL" ]; then
            EXPECTED="http://127.0.0.1:8080/v1"
            if [ "$BASE_URL" = "$EXPECTED" ]; then
                ok "base_url do provedor marcamento aponta para $EXPECTED"
            else
                fail "base_url é '$BASE_URL' (esperado '$EXPECTED')"
            fi
        fi
    else
        warn "jq não instalado — pulando verificação JSON avançada"
        grep -q '_contextgraph_marker' "$OC_CONFIG" && ok "Marca do ContextGraph encontrada na config" || warn "Marca do ContextGraph não encontrada"
    fi
fi

# --- Testa requisição JSON (não-streaming) ---
echo ""
echo "[Teste JSON — pass-through]"

JSON_RESP=$(curl -s -w "\n%{http_code}" "${PROXY}/v1/chat/completions" \
    -H 'Content-Type: application/json' \
    -d '{"model":"test","messages":[{"role":"user","content":"ping"}]}' 2>&1 || true)

HTTP_CODE=$(echo "$JSON_RESP" | tail -1)
BODY=$(echo "$JSON_RESP" | sed '$d')

if [ "$HTTP_CODE" = "200" ]; then
    ok "Requisição JSON retornou 200"
elif [ "$HTTP_CODE" = "400" ] || [ "$HTTP_CODE" = "401" ] || [ "$HTTP_CODE" = "429" ]; then
    warn "Requisição JSON retornou $HTTP_CODE (esperado: erro de modelo/chave, não de protocolo)"
else
    fail "Requisição JSON retornou $HTTP_CODE (esperado 200 ou erro de auth)"
fi

# --- Testa streaming SSE ---
echo ""
echo "[Teste SSE — streaming]"

SSE_OUT=$(mktemp /tmp/cg-verify-XXXXXX)
SSE_START=$(date +%s%N)

curl -s -N "${PROXY}/v1/chat/completions" \
    -H 'Content-Type: application/json' \
    -d '{"model":"test","stream":true,"messages":[{"role":"user","content":"ping"}]}' \
    >"$SSE_OUT" 2>/dev/null &
CURL_PID=$!

# Aguarda até 3 segundos pela resposta
for i in $(seq 1 30); do
    sleep 0.1
    if ! kill -0 "$CURL_PID" 2>/dev/null; then
        break
    fi
done

SSE_END=$(date +%s%N)
WAIT_MS=$(( (SSE_END - SSE_START) / 1000000 ))

kill "$CURL_PID" 2>/dev/null || true
wait "$CURL_PID" 2>/dev/null || true

if [ -s "$SSE_OUT" ]; then
    ok "Stream SSE produziu saída (${WAIT_MS}ms)"
    if head -1 "$SSE_OUT" | grep -q "^data:"; then
        ok "Formato SSE reconhecido (lines começam com 'data:')"
    else
        warn "Primeira linha não segue padrão SSE esperado ('data:...')"
    fi
else
    fail "Stream SSE não produjo saída em ${WAIT_MS}ms"
fi
rm -f "$SSE_OUT"

# --- Teste de erro JSON malformado ---
echo ""
echo "[Teste JSON malformado]"

BAD_RESP=$(curl -s -w "\n%{http_code}" "${PROXY}/v1/chat/completions" \
    -H 'Content-Type: application/json' \
    -d '{invalid json}' 2>&1 || true)
BAD_CODE=$(echo "$BAD_RESP" | tail -1)
if [ "$BAD_CODE" = "400" ]; then
    ok "JSON inválido retornou 400 como esperado"
else
    fail "JSON inválido retornou $BAD_CODE (esperado 400)"
fi

# --- Resumo ---
echo ""
echo "╔══════════════════════════════════════════╗"
TOTAL=$((PASS + FAIL + WARN))
echo "║  Resultado: $PASS/$TOTAL pass ✅  $FAIL fail ❌  $WARN warn ⚠  ║"
echo "╚══════════════════════════════════════════╝"

if [ "$FAIL" -gt 0 ]; then
    exit 1
fi
exit 0
