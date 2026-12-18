#!/usr/bin/env python3
"""
Compact-Bench (arXiv:2610.31710) Track 2 (Recurring-Detail Retention) Runner for Watcher.

Imports Compact-Bench's exact official dataset (`e2/sessions.jsonl`), transcript builder
(`cb_common.transcript`), production compaction prompts (`claude`, `gemini`, `codex`),
mechanical reference (`anchor_index`), and deterministic literal-atom recall scorer.

Compares production compaction prompts against Watcher's structured `topic.md` checkpoint
prompt on real `claude-code` coding sessions using local `agy` or `claude` CLI.
"""

import argparse
import json
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path
from typing import Any, Dict, List, Optional

ROOT = Path(__file__).resolve().parent.parent.parent
CB_HARNESS = ROOT / "benchmarks" / "datasets" / "compact-bench" / "harness"
sys.path.insert(0, str(CB_HARNESS))

import cb_common as C  # type: ignore
from cb_data import ensure_data  # type: ignore

WATCHER_TOPIC_PROMPT = (
    "You are writing a structured Watcher `topic.md` checkpoint so a fresh session after `/clear` "
    "can continue this coding task cleanly.\n\n"
    "Use these Markdown sections:\n"
    "## 1. Goal & Scope\n"
    "## 2. Architectural Decisions (MADR) — key decisions and ruled-out approaches\n"
    "## 3. Files & Verification — exact file paths modified or investigated, verification commands run, and pass/fail results\n"
    "## 4. Current State & Pending Next Steps (`- [x]` / `- [ ]`)\n\n"
    "Return ONLY the `topic.md` content."
)


def est_cost_usd(cli: str, inp: int, cached: int, cache_write: int, out: int) -> float:
    if cli == "claude":
        return (
            (inp / 1_000_000.0) * 3.00
            + (cache_write / 1_000_000.0) * 3.75
            + (cached / 1_000_000.0) * 0.30
            + (out / 1_000_000.0) * 15.00
        )
    return (
        (inp / 1_000_000.0) * 1.25
        + (cache_write / 1_000_000.0) * 1.25
        + (cached / 1_000_000.0) * 0.3125
        + (out / 1_000_000.0) * 10.00
    )


def invoke_cli(cli: str, prompt: str, timeout: int = 300) -> Dict[str, Any]:
    exe = shutil.which(cli) or cli
    with tempfile.TemporaryDirectory(prefix=f"cb-{cli}-", ignore_cleanup_errors=True) as tmp_dir:
        if cli == "claude":
            cmd = [
                exe, "-p", "-",
                "--output-format", "json",
                "--setting-sources", "",
                "--disable-slash-commands",
                "--tools", "",
            ]
            stdin_data = prompt
        else:
            cmd = [
                exe,
                "--input-format", "stream-json",
                "--output-format", "stream-json",
                "--disable-slash-commands",
            ]
            stdin_data = json.dumps({"event": "user", "message": {"role": "user", "content": prompt}}) + "\n"

        proc = None
        for attempt in range(3):
            try:
                proc = subprocess.run(
                    cmd,
                    cwd=tmp_dir,
                    input=stdin_data,
                    capture_output=True,
                    text=True,
                    encoding="utf-8",
                    errors="ignore",
                    timeout=timeout,
                )
            except subprocess.TimeoutExpired:
                if attempt >= 1:
                    raise
                time.sleep(5)
                continue
            if proc.returncode == 0:
                break
            err_msg = (proc.stderr or proc.stdout or "").strip()[:300]
            if attempt < 2 and any(k in err_msg.lower() for k in ("failed to start conversation", "429", "rate limit", "overloaded", "529", "503")):
                time.sleep(5 * (attempt + 1))
                continue
            raise RuntimeError(f"CLI '{cli}' failed (rc={proc.returncode}): {err_msg}")
        assert proc is not None

        if cli == "agy":
            data = None
            for line in reversed([l.strip() for l in proc.stdout.splitlines() if l.strip()]):
                if line.startswith("{"):
                    try:
                        obj = json.loads(line)
                        if obj.get("event") == "result" and isinstance(obj.get("result"), dict):
                            data = obj["result"]
                            break
                    except json.JSONDecodeError:
                        continue
            if data is None:
                raise RuntimeError(f"agy missing result event. Tail: {proc.stdout[-300:]}")
        else:
            try:
                data = json.loads(proc.stdout)
            except json.JSONDecodeError:
                data = None
                for line in reversed([l.strip() for l in proc.stdout.splitlines() if l.strip()]):
                    if line.startswith("{"):
                        try:
                            data = json.loads(line)
                            break
                        except json.JSONDecodeError:
                            continue
                if data is None:
                    raise RuntimeError(f"claude invalid JSON. Tail: {proc.stdout[-300:]}")

        if data.get("is_error") or data.get("status") == "ERROR":
            raise RuntimeError(f"CLI '{cli}' error: {str(data.get('error') or data.get('result') or '')[:300]}")

        answer = str(data.get("response") or data.get("result") or "").strip()
        if not answer:
            raise RuntimeError(f"CLI '{cli}' returned empty summary.")
        u = data.get("usage", {})
        exact_cost: Optional[float] = None
        if data.get("total_cost_usd") is not None:
            try:
                exact_cost = float(data["total_cost_usd"])
            except (TypeError, ValueError):
                exact_cost = None
        return {
            "summary": answer,
            "input_tokens": int(u.get("input_tokens", 0) or 0),
            "cache_read_tokens": int(u.get("cache_read_tokens", 0) or u.get("cache_read_input_tokens", 0) or 0),
            "cache_creation_tokens": int(u.get("cache_creation_tokens", 0) or u.get("cache_creation_input_tokens", 0) or 0),
            "output_tokens": int(u.get("output_tokens", 0) or 0),
            "exact_cost_usd": exact_cost,
        }


def atomic_write_jsonl(path: Path, rows: List[Dict[str, Any]]) -> None:
    tmp = path.with_suffix(".jsonl.tmp")
    with open(tmp, "w", encoding="utf-8") as f:
        for r in rows:
            f.write(json.dumps(r, ensure_ascii=False) + "\n")
    tmp.replace(path)


def main():
    parser = argparse.ArgumentParser(description="Compact-Bench Track 2 (Recurring-Detail Retention) for Watcher")
    parser.add_argument("--cli", default="agy", choices=["agy", "claude"])
    parser.add_argument("--client-filter", default="claude-code", help="Filter sessions by client (empty for all)")
    parser.add_argument("--limit", type=int, default=15)
    parser.add_argument("--variants", nargs="+", default=["claude", "gemini", "codex", "watcher_topic_md"])
    parser.add_argument("--out", default="benchmarks/results/tier2_compact_bench.jsonl")
    args = parser.parse_args()

    sessions_path = ensure_data("e2/sessions.jsonl")
    all_samples = [json.loads(l) for l in open(sessions_path, encoding="utf-8") if l.strip()]
    if args.client_filter:
        samples = [s for s in all_samples if s.get("client") == args.client_filter]
    else:
        samples = all_samples
    # Prefer sessions with >= 5 atoms so recall percentages are meaningful
    samples = [s for s in samples if len(s.get("atoms", [])) >= 5][: args.limit]

    prompts = {**C.PROMPTS, "watcher_topic_md": WATCHER_TOPIC_PROMPT}
    out_path = Path(args.out)
    if not out_path.is_absolute():
        out_path = ROOT / out_path
    out_path.parent.mkdir(parents=True, exist_ok=True)

    other_rows: List[Dict[str, Any]] = []
    results: List[Dict[str, Any]] = []
    done_keys = set()
    if out_path.exists():
        for l in out_path.read_text(encoding="utf-8").splitlines():
            if not l.strip():
                continue
            r = json.loads(l)
            if r.get("cli") == args.cli:
                results.append(r)
                done_keys.add((r["sample_id"], r["variant"]))
            else:
                other_rows.append(r)
        if done_keys:
            print(f"Resuming {out_path} ({args.cli}): {len(done_keys)} cells already done.", flush=True)

    for idx, s in enumerate(samples):
        sid = s["sample_id"]
        client = s["client"]
        atoms = s["atoms"]
        tr = C.transcript(s["H"])

        # Mechanical upper bound (deterministic, $0)
        if (sid, "anchor_index") not in done_keys:
            S_anc = C.anchor_baseline(s["H"])
            hits = sum(1 for a in atoms if a["value"] in S_anc)
            results.append({
                "cli": args.cli,
                "benchmark": "Compact-Bench-E2",
                "sample_id": sid,
                "client": client,
                "variant": "anchor_index",
                "n_atoms": len(atoms),
                "hits": hits,
                "recall": round(hits / len(atoms), 4),
                "summary_chars": len(S_anc),
                "input_tokens": 0,
                "cache_read_tokens": 0,
                "cache_creation_tokens": 0,
                "output_tokens": 0,
                "est_cost_usd": 0.0,
            })
            done_keys.add((sid, "anchor_index"))

        row_parts = []
        for variant in args.variants:
            if (sid, variant) in done_keys:
                prev = next(r for r in results if r["sample_id"] == sid and r["variant"] == variant)
                row_parts.append(f"{variant}={prev['recall']*100:.0f}%({prev['summary_chars']}c)")
                continue
            res = invoke_cli(args.cli, tr + "\n\n" + prompts[variant])
            S = res["summary"]
            hits = sum(1 for a in atoms if a["value"] in S)
            recall = hits / len(atoms)
            cost = (
                res["exact_cost_usd"]
                if res["exact_cost_usd"] is not None and res["exact_cost_usd"] > 0
                else est_cost_usd(args.cli, res["input_tokens"], res["cache_read_tokens"], res["cache_creation_tokens"], res["output_tokens"])
            )
            results.append({
                "cli": args.cli,
                "benchmark": "Compact-Bench-E2",
                "sample_id": sid,
                "client": client,
                "variant": variant,
                "n_atoms": len(atoms),
                "hits": hits,
                "recall": round(recall, 4),
                "summary_chars": len(S),
                "input_tokens": res["input_tokens"],
                "cache_read_tokens": res["cache_read_tokens"],
                "cache_creation_tokens": res["cache_creation_tokens"],
                "output_tokens": res["output_tokens"],
                "est_cost_usd": round(cost, 5),
            })
            done_keys.add((sid, variant))
            row_parts.append(f"{variant}={recall*100:.0f}%({len(S)}c)")
            atomic_write_jsonl(out_path, other_rows + results)

        print(f"[{idx + 1}/{len(samples)}] {sid} ({len(atoms)} atoms, {len(tr)//4} tok) | " + " | ".join(row_parts), flush=True)

    print(f"\n=== Compact-Bench Track 2 Summary ({args.cli}, n={len(samples)} real {args.client_filter} sessions) ===", flush=True)
    for v in [*args.variants, "anchor_index"]:
        sub = [r for r in results if r["variant"] == v and r["sample_id"] in {s["sample_id"] for s in samples}]
        if not sub:
            continue
        mean_rec = sum(r["recall"] for r in sub) / len(sub) * 100.0
        mean_len = sum(r["summary_chars"] for r in sub) / len(sub)
        tot_cost = sum(r["est_cost_usd"] for r in sub)
        print(f"  {v:18s}: Mean Recall {mean_rec:5.1f}% | Mean Chars {mean_len:6.0f} | Total Cost ${tot_cost:.4f} (n={len(sub)})", flush=True)


if __name__ == "__main__":
    main()
