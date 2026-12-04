#!/usr/bin/env python3
"""
Multi-Round Compaction Drift Test ("Telephone Game" vs. Structured Checkpointing).

Evaluates BOTH Quality (Accuracy %) AND Cost (Input/Output tokens + Compaction overhead)
across 3 memory categories (`knowledge-update`, `multi-session`, `temporal-reasoning`):
  - `compaction_1x`: 1 round of prose auto-compaction
  - `compaction_3x`: 3 sequential rounds of prose auto-compaction (200-300 turn drift)
  - `structured_checkpoint`: Structured `topic.md` preserved across turns without prose re-compression
"""

import argparse
import json
import tempfile
from pathlib import Path
from typing import Tuple

from run_longmemeval import build_topic_md_from_sessions, run_cli_prompt, is_answer_correct


def compact_prose(cli: str, text: str, round_idx: int, cwd: str) -> Tuple[str, int, int]:
    prompt = (
        f"You are performing context compaction (round {round_idx}). "
        "Compress the following session state into a concise ~120-word summary paragraph "
        "preserving key context so work can continue:\n\n" + text
    )
    res = run_cli_prompt(cli, prompt, cwd)
    return res.get("answer", "").strip(), res.get("input_tokens", 0), res.get("output_tokens", 0)


def est_cost_usd(inp: int, cached: int, out: int) -> float:
    return (inp / 1_000_000.0) * 1.25 + (cached / 1_000_000.0) * 0.3125 + (out / 1_000_000.0) * 10.00


def main():
    parser = argparse.ArgumentParser(description="Multi-Round Compaction Drift Experiment (Quality + Cost)")
    parser.add_argument("--dataset", default="benchmarks/datasets/longmemeval_oracle.json")
    parser.add_argument("--cli", default="agy", choices=["agy", "gemini", "claude"])
    parser.add_argument("--limit", type=int, default=18)
    parser.add_argument("--out", default="benchmarks/results/tier2_multicompact_drift.jsonl")
    args = parser.parse_args()

    data = json.loads(Path(args.dataset).read_text(encoding="utf-8"))
    cats = ("knowledge-update", "multi-session", "temporal-reasoning")
    by_cat = {c: [x for x in data if x.get("question_type") == c] for c in cats}
    sampled = []
    idx = 0
    while len(sampled) < args.limit:
        added = False
        for c in cats:
            if idx < len(by_cat[c]) and len(sampled) < args.limit:
                sampled.append(by_cat[c][idx])
                added = True
        if not added:
            break
        idx += 1

    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)

    results = []
    with tempfile.TemporaryDirectory(prefix="watcher-drift-") as tmp_dir:
        for i, item in enumerate(sampled):
            qid = item.get("question_id", f"drift-{i}")
            qtype = item.get("question_type", "unknown")
            question = item["question"]
            qdate = item.get("question_date", "")
            gold = str(item.get("answer", ""))
            sessions = item.get("haystack_sessions", [])
            dates = item.get("haystack_dates", [])

            parts = []
            for si, s in enumerate(sessions):
                d = dates[si] if si < len(dates) else f"Session {si+1}"
                parts.append(f"=== Session {si+1} ({d}) ===")
                for m in s:
                    parts.append(f"{m.get('role', 'user')}: {m.get('content', '')[:600]}")
            raw_hist = "\n".join(parts)

            c1, c1_in, c1_out = compact_prose(args.cli, raw_hist, 1, tmp_dir)
            c2, c2_in, c2_out = compact_prose(args.cli, c1 + "\n[Later turn: continued work and verified status.]", 2, tmp_dir)
            c3, c3_in, c3_out = compact_prose(args.cli, c2 + "\n[Later turn: wrapped up follow-up checks.]", 3, tmp_dir)

            r1 = run_cli_prompt(args.cli, f"Compacted Summary:\n{c1}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir)
            r3 = run_cli_prompt(args.cli, f"Compacted Summary (after 3 compactions):\n{c3}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir)

            topic_md = build_topic_md_from_sessions(sessions, dates, f"Task {qid}")
            rw = run_cli_prompt(args.cli, f"{topic_md}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir)

            arm_configs = [
                ("compaction_1x", r1, c1_in, c1_out),
                ("compaction_3x", r3, c1_in + c2_in + c3_in, c1_out + c2_out + c3_out),
                ("structured_checkpoint", rw, 0, 0),
            ]
            for arm, res, comp_in, comp_out in arm_configs:
                pred = str(res.get("answer", ""))
                correct = is_answer_correct(gold, pred)
                tot_in = res.get("input_tokens", 0) + comp_in
                tot_cached = res.get("cache_read_tokens", 0)
                tot_out = res.get("output_tokens", 0) + comp_out
                results.append({
                    "question_id": qid,
                    "question_type": qtype,
                    "arm": arm,
                    "correct": correct,
                    "gold": gold,
                    "pred": pred[:200],
                    "input_tokens": tot_in,
                    "cache_read_tokens": tot_cached,
                    "output_tokens": tot_out,
                    "est_cost_usd": round(est_cost_usd(tot_in, tot_cached, tot_out), 5),
                })

            print(
                f"[{i+1}/{len(sampled)}] {qid} ({qtype}) | "
                f"1x={results[-3]['correct']} (${results[-3]['est_cost_usd']:.4f}) | "
                f"3x={results[-2]['correct']} (${results[-2]['est_cost_usd']:.4f}) | "
                f"structured={results[-1]['correct']} (${results[-1]['est_cost_usd']:.4f})"
            )

    with open(out_path, "w", encoding="utf-8") as f:
        for r in results:
            f.write(json.dumps(r) + "\n")

    for arm in ("compaction_1x", "compaction_3x", "structured_checkpoint"):
        sub = [r for r in results if r["arm"] == arm]
        acc = sum(1 for r in sub if r["correct"]) / len(sub) * 100.0 if sub else 0.0
        tot_cost = sum(r["est_cost_usd"] for r in sub)
        tot_in = sum(r["input_tokens"] for r in sub)
        print(f"SUMMARY [{arm:21s}]: Accuracy {acc:.1f}% ({sum(1 for r in sub if r['correct'])}/{len(sub)}) | Input {tot_in} | Total Cost ${tot_cost:.4f}")


if __name__ == "__main__":
    main()
