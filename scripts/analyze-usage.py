#!/usr/bin/env python3
"""Agrega os logs JSONL do proxy ContextGraph (msg=requisicao) em estatísticas de tokens.

Uso:
  # descrição por (build, task, model)
  python3 scripts/analyze-usage.py proxy.jsonl

  # saving% por tarefa, pareado (controle x tratamento)
  python3 scripts/analyze-usage.py --control direct.jsonl --proxy proxied.jsonl

Os logs vêm do stderr do proxy (JSON, um objeto por linha). Os campos de uso
só existem quando o upstream retornou "usage" (OpenAI-compatíveis retornam).
"""

import argparse
import json
import statistics
import sys


def load(path):
    rows = []
    with open(path) as f:
        for line in f:
            line = line.strip()
            if not line:
                continue
            try:
                ev = json.loads(line)
            except json.JSONDecodeError:
                continue
            if ev.get("msg") != "requisicao":
                continue
            rows.append(ev)
    return rows


def describe(rows):
    groups = {}
    for r in rows:
        key = (r.get("build") or "?", r.get("task") or "?", r.get("model") or "?")
        groups.setdefault(key, []).append(r)

    if not groups:
        print("(nenhum evento de requisição encontrado)")
        return
    for key, rs in sorted(groups.items()):
        def stat(field):
            vals = [r.get(field, 0) for r in rs]
            if len(vals) == 1:
                return f"n=1 mean={vals[0]}"
            return (f"n={len(vals)} mean={statistics.mean(vals):.1f} "
                    f"median={statistics.median(vals)} stdev={statistics.stdev(vals):.1f} "
                    f"min={min(vals)} max={max(vals)}")

        print(f"build={key[0]}  task={key[1]}  model={key[2]}")
        print(f"  prompt_tokens:     {stat('prompt_tokens')}")
        print(f"  completion_tokens: {stat('completion_tokens')}")
        print(f"  total_tokens:      {stat('total_tokens')}")
        print(f"  duration_ms:       {stat('duration_ms')}")
        print()


def paired_savings(ctrl, proxy):
    def total_by_task(rows):
        out = {}
        for r in rows:
            key = (r.get("task") or "?", r.get("model") or "?")
            out[key] = out.get(key, 0) + r.get("total_tokens", 0)
        return out

    c, p = total_by_task(ctrl), total_by_task(proxy)
    common = sorted(set(c) & set(p))
    if not common:
        print("(nenhuma tarefa comum entre controle e tratamento)")
        return

    savings = []
    print(f"{'task/model':<40} {'control':>10} {'proxy':>10} {'saving%':>8}")
    pairs_c, pairs_p = [], []
    for k in common:
        s = (1 - p[k] / c[k]) * 100 if c[k] else float("nan")
        savings.append(s)
        pairs_c.append(c[k])
        pairs_p.append(p[k])
        print(f"{str(k):<40} {c[k]:>10} {p[k]:>10} {s:>8.1f}")

    print()
    print(f"média saving%  = {statistics.mean(savings):.2f}")
    print(f"mediana saving% = {statistics.median(savings):.2f}")
    if len(savings) > 1:
        print(f"stdev saving%  = {statistics.stdev(savings):.2f}")
    try:
        from scipy.stats import wilcoxon  # opcional
        res = wilcoxon(pairs_c, pairs_p)
        print(f"Wilcoxon pareado: p = {res.pvalue:.4g} (n={len(savings)})")
    except ImportError:
        print("scipy ausente: p-value não computado (pip install scipy para inferência formal)")


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("log", nargs="?", help="log JSONL do proxy (modo descrição)")
    ap.add_argument("--control", help="log do controle (direto, sem proxy)")
    ap.add_argument("--proxy", help="log do tratamento (via proxy)")
    args = ap.parse_args()

    if args.control and args.proxy:
        paired_savings(load(args.control), load(args.proxy))
        return
    if args.log:
        describe(load(args.log))
        return
    ap.print_help()
    sys.exit(2)


if __name__ == "__main__":
    main()
