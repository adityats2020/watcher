#!/usr/bin/env python3
"""
18-Task Test: Native Compaction Alone vs. Watcher Checkpoint + Compaction (No /clear) vs. Watcher + /clear.

Answers: If a user never runs `/clear` and hits 3 rounds of native compaction, does having
`watcher checkpoint` (topic.md on disk) rescue accuracy—and what is the cost vs. `/clear`?
"""

import argparse
import json
import tempfile
from pathlib import Path

from run_longmemeval import run_cli_prompt, is_answer_correct
from run_multicompact_drift import compact_prose, checkpoint_topic_md, est_cost_usd


def main():
    parser = argparse.ArgumentParser(description="18-Task Watcher + Compaction vs Compaction Alone")
    parser.add_argument("--dataset", default="benchmarks/datasets/longmemeval_oracle.json")
    parser.add_argument("--cli", default="agy", choices=["agy", "claude"])
    parser.add_argument("--limit", type=int, default=18)
    parser.add_argument("--out", default="benchmarks/results/tier2_watcher_plus_compaction.jsonl")
    parser.add_argument("--drift-out", default="", help="Optional path to also write 1x vs 3x vs structured_checkpoint results from the same compaction pass")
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
    drift_path = Path(args.drift_out) if args.drift_out else None
    if drift_path:
        drift_path.parent.mkdir(parents=True, exist_ok=True)

    results = []
    drift_results = []
    done_qids = set()
    if out_path.exists():
        existing = [json.loads(l) for l in out_path.read_text(encoding="utf-8").splitlines() if l.strip()]
        by_qid = {}
        for r in existing:
            if r.get("cli", args.cli) == args.cli:
                by_qid.setdefault(r["question_id"], []).append(r)
        for qid_k, grp in by_qid.items():
            if len(grp) == 3 and all("cache_creation_tokens" in r and (r.get("input_tokens", 0) > 0 or r.get("cache_read_tokens", 0) > 0 or r.get("output_tokens", 0) > 0) for r in grp):
                results.extend(grp)
                done_qids.add(qid_k)
        if done_qids:
            print(f"Resuming {out_path}: {len(done_qids)} tasks already completed.", flush=True)
            if drift_path and drift_path.exists():
                d_existing = [json.loads(l) for l in drift_path.read_text(encoding="utf-8").splitlines() if l.strip()]
                drift_results.extend([r for r in d_existing if r.get("question_id") in done_qids])

    with tempfile.TemporaryDirectory(prefix="watcher-wpc-") as tmp_dir:
        for i, item in enumerate(sampled):
            qid = item.get("question_id", f"wpc-{i}")
            if qid in done_qids:
                continue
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

            c1, c1_in, c1_cr, c1_cw, c1_out = compact_prose(args.cli, raw_hist, 1, tmp_dir)
            c2, c2_in, c2_cr, c2_cw, c2_out = compact_prose(args.cli, c1 + "\n[Later turn: continued work and verified status.]", 2, tmp_dir)
            c3, c3_in, c3_cr, c3_cw, c3_out = compact_prose(args.cli, c2 + "\n[Later turn: wrapped up follow-up checks.]", 3, tmp_dir)
            comp_in = c1_in + c2_in + c3_in
            comp_cr = c1_cr + c2_cr + c3_cr
            comp_cw = c1_cw + c2_cw + c3_cw
            comp_out = c1_out + c2_out + c3_out

            topic_md, w_in, w_cr, w_cw, w_out = checkpoint_topic_md(args.cli, raw_hist, qid, tmp_dir)

            # Arm 1: Native 3x prose compaction alone (no topic.md)
            r_c3 = run_cli_prompt(args.cli, f"Compacted Summary (after 3 compactions):\n{c3}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir)
            # Arm 2: Watcher checkpoint + 3x prose compaction (user never ran /clear)
            r_wpc = run_cli_prompt(args.cli, f"Active Watcher Checkpoint (topic.md):\n{topic_md}\n\nCompacted Session Summary (after 3 compactions):\n{c3}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir)
            # Arm 3: Watcher checkpoint + /clear (clean reset, no compaction)
            r_wcr = run_cli_prompt(args.cli, f"{topic_md}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir)
            # Optional Arm 0 (for --drift-out): Native 1x prose compaction
            r_c1 = run_cli_prompt(args.cli, f"Compacted Summary:\n{c1}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:", tmp_dir) if drift_path else None

            configs = [
                ("compaction_3x", r_c3, comp_in, comp_cr, comp_cw, comp_out),
                ("watcher_plus_compaction_3x", r_wpc, comp_in + w_in, comp_cr + w_cr, comp_cw + w_cw, comp_out + w_out),
                ("watcher_clean_reset", r_wcr, w_in, w_cr, w_cw, w_out),
            ]
            for arm, res, cin, ccr, ccw, cout in configs:
                pred = str(res.get("answer", ""))
                correct = is_answer_correct(gold, pred)
                tot_in = res.get("input_tokens", 0) + cin
                tot_cached = res.get("cache_read_tokens", 0) + ccr
                tot_cw = res.get("cache_creation_tokens", 0) + ccw
                tot_out = res.get("output_tokens", 0) + cout
                results.append({
                    "cli": args.cli,
                    "question_id": qid,
                    "question_type": qtype,
                    "arm": arm,
                    "correct": correct,
                    "gold": gold,
                    "pred": pred[:200],
                    "input_tokens": tot_in,
                    "cache_read_tokens": tot_cached,
                    "cache_creation_tokens": tot_cw,
                    "output_tokens": tot_out,
                    "est_cost_usd": round(est_cost_usd(args.cli, tot_in, tot_cached, tot_cw, tot_out), 5),
                })

            print(
                f"[{i+1}/{len(sampled)}] {qid} ({qtype}) | "
                f"c3={results[-3]['correct']} | w+c3={results[-2]['correct']} | w+clear={results[-1]['correct']}",
                flush=True,
            )
            with open(out_path, "w", encoding="utf-8") as f:
                for r in results:
                    f.write(json.dumps(r) + "\n")

            if drift_path and r_c1 is not None:
                c1_pred = str(r_c1.get("answer", ""))
                c1_in_tot = r_c1.get("input_tokens", 0) + c1_in
                c1_cr_tot = r_c1.get("cache_read_tokens", 0) + c1_cr
                c1_cw_tot = r_c1.get("cache_creation_tokens", 0) + c1_cw
                c1_out_tot = r_c1.get("output_tokens", 0) + c1_out
                drift_results.append({
                    "cli": args.cli, "question_id": qid, "question_type": qtype, "arm": "compaction_1x",
                    "correct": is_answer_correct(gold, c1_pred), "gold": gold, "pred": c1_pred[:200],
                    "input_tokens": c1_in_tot, "cache_read_tokens": c1_cr_tot, "cache_creation_tokens": c1_cw_tot,
                    "output_tokens": c1_out_tot,
                    "est_cost_usd": round(est_cost_usd(args.cli, c1_in_tot, c1_cr_tot, c1_cw_tot, c1_out_tot), 5),
                })
                drift_results.append({**results[-3]})  # compaction_3x
                drift_results.append({**results[-1], "arm": "structured_checkpoint"})
                with open(drift_path, "w", encoding="utf-8") as df:
                    for dr in drift_results:
                        df.write(json.dumps(dr) + "\n")

    for arm in ("compaction_3x", "watcher_plus_compaction_3x", "watcher_clean_reset"):
        sub = [r for r in results if r["arm"] == arm]
        acc = sum(1 for r in sub if r["correct"]) / len(sub) * 100.0 if sub else 0.0
        tot_cost = sum(r["est_cost_usd"] for r in sub)
        tot_in = sum(r["input_tokens"] for r in sub)
        print(f"SUMMARY [{arm:26s}]: Accuracy {acc:.1f}% ({sum(1 for r in sub if r['correct'])}/{len(sub)}) | Input {tot_in} | Total Cost ${tot_cost:.4f}", flush=True)


if __name__ == "__main__":
    main()
