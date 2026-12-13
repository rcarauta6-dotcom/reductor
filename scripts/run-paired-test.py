#!/usr/bin/env python3
"""Teste pareado N repetições: controle (direto) x tratamento (proxy).

Para cada iteração i (1..N), roda a MESMA requisição nos dois braços em
ordem alternada (mitiga drift do upstream ao longo do tempo):
  - direto:   POST no upstream (base_url da config) com a chave da config
  - proxy:    POST no proxy (listen da config) com header X-CG-Task

Grava `direto.jsonl` e `reductor.jsonl` no MESMO schema do log do proxy
(msg=requisicao), para o analyze-usage.py consumirem sem mudança. No final,
chama o analyze-usage.py para o saving% pareado.

Uso:
  python3 scripts/run-paired-test.py --config /caminho/config.yaml --n 50
"""

import argparse
import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone


def load_cfg(path):
    """Lê base_url, listen, provider e a 1a chave do provider (sem exigir pyyaml)."""
    try:
        import yaml  # opcional
        with open(path) as f:
            d = yaml.safe_load(f)
    except ImportError:
        d = {}
        in_keys = False
        cur_prov = None
        with open(path) as f:
            for line in f:
                s = line.strip()
                if s.startswith("base_url:"):
                    d["base_url"] = s.split(":", 1)[1].strip()
                elif s.startswith("listen:"):
                    d["listen"] = s.split(":", 1)[1].strip()
                elif s.startswith("provider:"):
                    d["provider"] = s.split(":", 1)[1].strip()
                if s == "keys:":
                    in_keys, cur_prov = True, None
                elif in_keys:
                    if s and not s.startswith("-") and not s.startswith(" "):
                        cur_prov = s.rstrip(":").strip()
                        d.setdefault("keys", {}).setdefault(cur_prov, [])
                    elif s.startswith("-") and cur_prov:
                        d["keys"][cur_prov].append(s.lstrip("- ").strip())
    prov = d.get("provider", "")
    key = (d.get("keys", {}).get(prov) or [None])[0]
    return d.get("base_url", ""), d.get("listen", "127.0.0.1:8080"), prov, key


def post(base, payload, key, task, timeout):
    url = base.rstrip("/") + "/chat/completions"
    body = json.dumps(payload).encode()
    req = urllib.request.Request(url, data=body, method="POST")
    req.add_header("Content-Type", "application/json")
    req.add_header("X-CG-Task", task)
    if key:
        req.add_header("Authorization", "Bearer " + key)
    t0 = time.time()
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            data = r.read()
            status = r.getcode()
    except urllib.error.HTTPError as e:
        data = e.read()
        status = e.code
    except Exception as e:  # conexão, timeout etc.
        return {"status": 0, "error": str(e), "duration_ms": int((time.time() - t0) * 1000)}, ""
    rec = {"status": status, "duration_ms": int((time.time() - t0) * 1000)}
    content = ""
    try:
        j = json.loads(data)
        u = j.get("usage") or {}
        rec["prompt_tokens"] = int(u.get("prompt_tokens", 0))
        rec["completion_tokens"] = int(u.get("completion_tokens", 0))
        rec["total_tokens"] = int(u.get("total_tokens", 0))
        if status == 200:
            ch = (j.get("choices") or [{}])[0]
            content = ((ch.get("message") or {}).get("content")) or ""
        elif status >= 400:
            rec["error"] = (j.get("error") or {}).get("message", str(j))[:120]
    except (ValueError, AttributeError):
        if status >= 400:
            rec["error"] = data[:120].decode("utf-8", "replace")
    return rec, content


def run_check(spec, content):
    """Avalia o check da tarefa contra a resposta. Especificação ausente = não vazia."""
    if not spec:
        return bool(content and content.strip())
    t = spec.get("type", "non_empty")
    c = (content or "")
    if t == "non_empty":
        return bool(c.strip())
    if t == "contains":
        return spec.get("value", "").lower() in c.lower()
    if t == "contains_any":
        return any(str(v).lower() in c.lower() for v in spec.get("values", []))
    if t == "regex":
        import re
        return re.search(spec.get("value", ""), c, re.I) is not None
    if t == "max_words":
        return len(c.split()) <= int(spec.get("value", 999)) and bool(c.strip())
    return False


def run_suite(a, base_direct, base_proxy, prov, key):
    """Suíte de tarefas (bench/tasks.jsonl) x n repetições, nos dois braços."""
    tasks = [json.loads(l) for l in open(a.suite) if l.strip()]
    if a.only:
        keep = {x.strip() for x in a.only.split(",")}
        tasks = [t for t in tasks if t["id"] in keep]
    stats = {t["id"]: {"n": 0, "st_d": 0, "st_p": 0, "ck_d": 0, "ck_p": 0,
                       "pt_d": 0, "pt_p": 0, "tt_d": 0, "tt_p": 0} for t in tasks}
    fdir = open(os.path.join(a.out, "direto.jsonl"), "w")
    fprox = open(os.path.join(a.out, "reductor.jsonl"), "w")
    print(f"suíte={len(tasks)} tarefas  x n={a.n} reps  direto={base_direct}  proxy={base_proxy}")
    for t in tasks:
        for rep in range(1, a.n + 1):
            order = ("proxy", "direto") if rep % 2 else ("direto", "proxy")
            for arm in order:
                payload = {"model": a.model, "messages": t["messages"]}
                rec, content = post(base_proxy if arm == "proxy" else base_direct,
                                     payload, key, t["id"], a.timeout)
                ok = run_check(t.get("check"), content)
                s = stats[t["id"]]
                s["n"] += 1
                if arm == "direto":
                    s["st_d"] += rec["status"] == 200
                    s["ck_d"] += ok
                    s["pt_d"] += rec.get("prompt_tokens", 0)
                    s["tt_d"] += rec.get("total_tokens", 0)
                else:
                    s["st_p"] += rec["status"] == 200
                    s["ck_p"] += ok
                    s["pt_p"] += rec.get("prompt_tokens", 0)
                    s["tt_p"] += rec.get("total_tokens", 0)
                rec.update({"msg": "requisicao",
                             "time": datetime.now(timezone.utc).isoformat(),
                             "provider": prov, "build": arm, "streaming": False,
                             "model": a.model, "task": t["id"],
                             "rep": rep, "content_len": len(content),
                             "head": content[:160]})
                fprox.write(json.dumps(rec) + "\n") if arm == "proxy" else fdir.write(json.dumps(rec) + "\n")
                fprox.flush(); fdir.flush()
                print(f"[{t['id']:12s} r{rep}/{a.n}] {arm:5s} st={rec['status']} "
                      f"ck={'OK' if ok else '--'} pt={rec.get('prompt_tokens', 0)} ms={rec['duration_ms']}")
                time.sleep(a.sleep)
    fdir.close(); fprox.close()
    write_report(stats, tasks, a, base_direct, base_proxy, prov)


def write_report(stats, tasks, a, base_direct, base_proxy, prov):
    """relatorio.md: o que deu certo por tarefa."""
    lines = ["# Relatorio da massa de teste", "",
             f"- direto: {base_direct}  |  proxy: {base_proxy}  |  provider: {prov}",
             f"- model: {a.model}  |  reps por tarefa: {a.n}",
             f"- gerado em {datetime.now(timezone.utc).isoformat()}", "",
             "| tarefa | reps | 200s dir/prox | check dir/prox | prompt medio dir/prox | saving% prompt | deu certo |",
             "|---|---|---|---|---|---|---|"]
    for t in tasks:
        s = stats[t["id"]]
        reps = s["n"] // 2 or 1
        pd, pp = s["pt_d"] / (s["st_d"] or 1), s["pt_p"] / (s["st_p"] or 1)
        saving = (1 - pp / pd) * 100 if pd else 0.0
        ck = s["ck_d"] * 100 // reps, s["ck_p"] * 100 // reps
        certo = (s["st_d"] == reps) and (s["st_p"] == reps) and \
                (s["ck_d"] >= (reps + 1) // 2) and (s["ck_p"] >= (reps + 1) // 2)
        lines.append(f"| {t['id']} | {reps} | {s['st_d']}/{s['st_p']} | {ck[0]}%/{ck[1]}% | "
                     f"{pd:.0f}/{pp:.0f} | {saving:+.1f} | {'SIM' if certo else 'NAO'} |")
    lines += ["", "Legenda: `check` = respostas que passaram no criterio da tarefa; "
                "`saving% prompt` = 1 - (medio proxy / medio direto); `deu certo` = 100% status 200 "
                "e >= 50% check nos dois bracos.",
              "", "Chamar depois para o saving% pareado agregado:",
              f"  python3 scripts/analyze-usage.py --control {a.out}/direto.jsonl --proxy {a.out}/reductor.jsonl"]
    path = os.path.join(a.out, "relatorio.md")
    open(path, "w").write("\n".join(lines) + "\n")
    print(f"\nrelatorio: {path}")
    print("\n".join(lines))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--config", required=True, help="config.yaml do proxy")
    ap.add_argument("--n", type=int, default=50, help="repetições por braço (padrão 50)")
    ap.add_argument("--model", default="agnes-2.5-flash")
    ap.add_argument("--prompt", default="Responda apenas: ok")
    ap.add_argument("--task", default="exp")
    ap.add_argument("--out", default="results", help="diretório de saída")
    ap.add_argument("--sleep", type=float, default=0.5)
    ap.add_argument("--timeout", type=int, default=90)
    ap.add_argument("--suite", help="JSONL de tarefas (bench/tasks.jsonl) — modo massa de teste")
    ap.add_argument("--only", help="filtro: apenas ids de tarefa (separados por vírgula)")
    a = ap.parse_args()

    base_direct, listen, prov, key = load_cfg(a.config)
    base_direct = base_direct or "http://127.0.0.1:20128/v1"
    base_proxy = "http://" + listen + "/v1"
    os.makedirs(a.out, exist_ok=True)

    if a.suite:
        run_suite(a, base_direct, base_proxy, prov, key)
        here = os.path.dirname(os.path.abspath(__file__))
        print("\n=== saving% pareado ===")
        subprocess.run([sys.executable, os.path.join(here, "analyze-usage.py"),
                        "--control", os.path.join(a.out, "direto.jsonl"),
                        "--proxy", os.path.join(a.out, "reductor.jsonl")])
        return

    fdir = open(os.path.join(a.out, "direto.jsonl"), "w")
    fprox = open(os.path.join(a.out, "reductor.jsonl"), "w")
    payload = {"model": a.model, "messages": [{"role": "user", "content": a.prompt}]}

    okd = okp = 0
    print(f"braços: direto={base_direct}  proxy={base_proxy}  provider={prov}  n={a.n}")
    for i in range(1, a.n + 1):
        task = f"{a.task}-i{i}"
        # alternado p/ mitigar drift: ímpar começa no proxy, par no direto
        order = ("proxy", "direto") if i % 2 else ("direto", "proxy")
        for arm in order:
            rec, _content = post(base_proxy if arm == "proxy" else base_direct,
                                 payload, key, task, a.timeout)
            rec.update({"msg": "requisicao",
                        "time": datetime.now(timezone.utc).isoformat(),
                        "provider": prov,
                        "build": arm,
                        "streaming": False,
                        "model": a.model,
                        "task": task})
            f = fprox if arm == "proxy" else fdir
            f.write(json.dumps(rec) + "\n")
            f.flush()
            okd += 1 if arm == "direto" and rec["status"] == 200 else 0
            okp += 1 if arm == "proxy" and rec["status"] == 200 else 0
            tok = rec.get("total_tokens", 0)
            print(f"[{i:>2}/{a.n}] {arm:5s} {task:12s} st={rec['status']} tot={tok} ms={rec['duration_ms']}")
            time.sleep(a.sleep)
    fdir.close()
    fprox.close()
    print(f"\n200s: direto={okd}/{a.n}  proxy={okp}/{a.n}")

    here = os.path.dirname(os.path.abspath(__file__))
    print("\n=== saving% pareado ===")
    subprocess.run([sys.executable, os.path.join(here, "analyze-usage.py"),
                    "--control", os.path.join(a.out, "direto.jsonl"),
                    "--proxy", os.path.join(a.out, "reductor.jsonl")])


if __name__ == "__main__":
    main()
