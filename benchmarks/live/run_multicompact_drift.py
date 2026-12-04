#!/usr/bin/env python3
"""
Multi-Round Compaction Drift Test ("Telephone Game" vs. Structured Checkpointing).

Tests whether 3 sequential rounds of prose auto-compaction (simulating a 200-300 turn
session where auto-compact fires 3x) degrade accuracy compared to:
  - 1x prose compaction
  - Structured pre-compaction checkpointing (topic.md preserved without prose re-compression)
"""

import argparse
import json
import tempfile
from pathlib import Path
from typing import List, Dict, Any

from run_longmemeval import build_topic_md_from_sessions, run_cli_prompt, is_answer_correct


def compact_prose(text: str, round_idx: int, cwd: str) -> str:
    prompt = (
        f"You are performing context compaction (round {round_idx}). "
        "Compress the following session state into a concise ~120-word summary paragraph "
        "preserving key context so work can continue:\n\n" + text
    )
    res = run_cli_prompt("agy", prompt, cwd)
    return res.get("answer", "").strip()


def main():
    parser = argparse.ArgumentParser(description="Multi-Round Compaction Drift Experiment")
    parser.add_argument("--dataset", default="benchmarks/datasets/longmemeval_oracle.json")
    parser.add_argument("--limit", type=int, default=6)
    parser.add_argument("--out", default="benchmarks/results/tier2_multicompact_drift.jsonl")
    args = parser.parse_args()

    data = json.loads(Path(args.dataset).read_text(encoding="utf-8"))
    # Pick tasks with concrete numbers/dates/updates where drift is measurable
    hard = [x for x in data if x.get("question_type") in ("knowledge-update", "multi-session")][: args.limit]

    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)

    results = []
    with tempfile.TemporaryDirectory(prefix="watcher-drift-") as tmp_dir:
        for i, item in enumerate(hard):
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
                    parts.append(f"{m.get('role', 'user')}: {m.get('content', '')[:300]}")
            raw_hist = "\n".join(parts)

            # Round 1 -> Round 2 -> Round 3 sequential prose compaction
            c1 = compact_prose(raw_hist, 1, tmp_dir)
            c2 = compact_prose(c1 + "\n[Later turn: continued work and verified status.]", 2, tmp_dir)
            c3 = compact_prose(c2 + "\n[Later turn: wrapped up follow-up checks.]", 3, tmp_dir)

            # Condition 1: 1x compaction
            r1 = run_cli_prompt("agy", f"Compacted Summary:\n{c1}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir)
            # Condition 2: 3x compaction
            r3 = run_cli_prompt("agy", f"Compacted Summary (after 3 compactions):\n{c3}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir)
            # Condition 3: Structured checkpoint (topic.md never re-compressed into prose)
            topic_md = build_topic_md_from_sessions(sessions, dates, f"Task {qid}")
            rw = run_cli_prompt("agy", f"{topic_md}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir)

            for arm, res in [("compaction_1x", r1), ("compaction_3x", r3), ("structured_checkpoint", rw)]:
                pred = str(res.get("answer", ""))
                correct = is_answer_correct(gold, pred)
                results.append({
                    "question_id": qid,
                    "question_type": qtype,
                    "arm": arm,
                    "correct": correct,
                    "gold": gold,
                    "pred": pred[:200],
                    "input_tokens": res.get("input_tokens", 0),
                })

            print(
                f"[{i+1}/{len(hard)}] {qid} ({qtype}) | "
                f"1x={results[-3]['correct']} | 3x={results[-2]['correct']} | structured={results[-1]['correct']}"
            )

    with open(out_path, "w", encoding="utf-8") as f:
        for r in results:
            f.write(json.dumps(r) + "\n")

    for arm in ("compaction_1x", "compaction_3x", "structured_checkpoint"):
        sub = [r for r in results if r["arm"] == arm]
        acc = sum(1 for r in sub if r["correct"]) / len(sub) * 100.0 if sub else 0.0
        print(f"SUMMARY [{arm:21s}]: Accuracy {acc:.1f}% ({sum(1 for r in sub if r['correct'])}/{len(sub)})")


if __name__ == "__main__":
    main()
