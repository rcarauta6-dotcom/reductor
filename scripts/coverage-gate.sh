#!/usr/bin/env bash
#
# Gate de cobertura: exige que a cobertura total (statements) do módulo
# inteiro esteja acima de um piso. Piso = $COVER_MIN (default 60).
#
# Uso local:   bash scripts/coverage-gate.sh
# Com piso:    COVER_MIN=65 bash scripts/coverage-gate.sh
# Makefile:    make cover   (e  make cover COVER_MIN=65)
#
# É aditivo: não altera a lógica de redução em nada — só mede e compara.

set -uo pipefail

COVER_MIN="${COVER_MIN:-60}"
PROFILE="${TMPDIR:-/tmp}/contextgraph-cover-$$.out"
trap 'rm -f "$PROFILE"' EXIT

echo "== gate de cobertura (statements, piso ${COVER_MIN}%) =="
if ! go test -timeout 120s -coverprofile="$PROFILE" ./...; then
  echo "FAIL: tests não passaram (sem medir cobertura)"
  exit 1
fi

total_line="$(go tool cover -func="$PROFILE" | grep '^total:')"
pct="$(printf '%s' "$total_line" | grep -oE '[0-9]+(\.[0-9]+)?' | tail -n1)"

if [ -z "$pct" ]; then
  echo "FAIL: não foi possível ler a cobertura total do profile"
  exit 1
fi

echo "cobertura total: ${pct}%  (piso ${COVER_MIN}%)"

pass="$(awk -v p="$pct" -v m="$COVER_MIN" 'BEGIN { print (p+0 >= m+0) ? 1 : 0 }')"
if [ "$pass" -eq 1 ]; then
  echo "gate de cobertura: OK"
  exit 0
fi

echo "gate de cobertura: FAIL — ${pct}% < piso ${COVER_MIN}%"
exit 1
