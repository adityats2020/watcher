#!/usr/bin/env python3
"""
LongMemEval-S (ICLR 2025, ~115K-125K tokens, 40-50 sessions/task) Benchmark Runner.

Evaluates 4 strategies across 1 compaction vs. 3 sequential compactions using real
chronological session chunks (zero synthetic filler) and identical ~800-word caps:

  1. `compaction_1x`: Single prose compaction over the full ~120K-token history -> answer.
  2. `compaction_3x`: 3 sequential prose compactions across 3 chronological ~40K-token chunks -> answer.
  3. `checkpoint_plus_compaction_3x`: Incremental structured `topic.md` across the 3 chunks
     PLUS `compaction_3x` prose summary (models users who checkpoint but never `/clear`) -> answer.
  4. `checkpoint_clear`: Incremental structured `topic.md` across the 3 chunks with `/clear`
     between chunks (answers from `topic.md` alone, zero prose compaction) -> answer.

Both `agy` (`--input-format stream-json --output-format stream-json`) and `claude` (`-p -`)
receive full 40K-125K-token prompts over stdin in 1 single turn (zero file-read tool calls).
Grading follows the official LongMemEval (ICLR 2025) category-aware binary YES/NO judge protocol.
"""

import argparse
import json
import re
import shutil
import subprocess
import tempfile
import time
from pathlib import Path
from typing import Any, Dict, List, Optional, Tuple

EXPECTED_ARMS = {
    "compaction_1x",
    "compaction_3x",
    "checkpoint_plus_compaction_3x",
    "checkpoint_clear",
}


def est_cost_usd(cli: str, inp: int, cached: int, cache_write: int, out: int) -> float:
    if cli == "claude":
        return (
            (inp / 1_000_000.0) * 3.00
            + (cache_write / 1_000_000.0) * 3.75
            + (cached / 1_000_000.0) * 0.30
            + (out / 1_000_000.0) * 15.00
        )
    return (inp / 1_000_000.0) * 1.25 + (cached / 1_000_000.0) * 0.3125 + (out / 1_000_000.0) * 10.00


def format_sessions(sessions: List[List[Dict[str, Any]]], dates: List[str], start_idx: int) -> str:
    parts: List[str] = []
    for offset, sess in enumerate(sessions):
        idx = start_idx + offset
        d = dates[idx] if idx < len(dates) else f"Session {idx + 1}"
        parts.append(f"=== Session {idx + 1} ({d}) ===")
        for m in sess:
            role = m.get("role", "user")
            content = str(m.get("content", "")).strip()
            if content:
                parts.append(f"{role}: {content}")
    return "\n".join(parts)


def split_into_chunks(sessions: List[List[Dict[str, Any]]], dates: List[str], num_chunks: int = 3) -> List[str]:
    n = len(sessions)
    if n == 0:
        return [""] * num_chunks
    chunks: List[str] = []
    for k in range(num_chunks):
        lo = (k * n) // num_chunks
        hi = ((k + 1) * n) // num_chunks
        chunks.append(format_sessions(sessions[lo:hi], dates, lo))
    return chunks


def _extract_json_result(cli: str, stdout: str) -> Dict[str, Any]:
    lines = [l.strip() for l in stdout.splitlines() if l.strip()]
    if cli == "agy":
        for line in reversed(lines):
            if not line.startswith("{"):
                continue
            try:
                obj = json.loads(line)
            except json.JSONDecodeError:
                continue
            if obj.get("event") == "result" and isinstance(obj.get("result"), dict):
                return obj["result"]
        raise RuntimeError(f"CLI 'agy' stream-json missing result event. Tail: {stdout[-300:]}")

    # claude / generic single JSON payload (tolerating leading non-JSON warning lines)
    try:
        return json.loads(stdout)
    except json.JSONDecodeError:
        for line in reversed(lines):
            if line.startswith("{"):
                try:
                    return json.loads(line)
                except json.JSONDecodeError:
                    continue
        raise RuntimeError(f"CLI '{cli}' returned invalid JSON. Tail: {stdout[-300:]}")


def _is_retryable_error(msg: str) -> bool:
    m = msg.lower()
    return any(k in m for k in ("failed to start conversation", "429", "rate limit", "overloaded", "529", "503", "temporarily unavailable"))


def invoke_cli(cli: str, prompt: str, timeout: int = 600) -> Dict[str, Any]:
    """Run headless `agy` (stream-json stdin) or `claude` (-p - stdin) in 1 single turn."""
    exe = shutil.which(cli) or cli
    with tempfile.TemporaryDirectory(prefix=f"lme-s-{cli}-") as tmp_dir:
        if cli == "claude":
            cmd = [
                exe, "-p", "-",
                "--output-format", "json",
                "--setting-sources", "",
                "--disable-slash-commands",
                "--tools", "",
            ]
            stdin_data = prompt
        elif cli == "agy":
            cmd = [
                exe,
                "--input-format", "stream-json",
                "--output-format", "stream-json",
                "--disable-slash-commands",
            ]
            stdin_data = json.dumps({"event": "user", "message": {"role": "user", "content": prompt}}) + "\n"
        else:
            cmd = [exe, "-p", "", "--output-format", "json"]
            stdin_data = prompt

        backoffs = (5, 15)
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
                time.sleep(backoffs[attempt])
                continue

            if proc.returncode == 0:
                break
            err_msg = (proc.stderr or proc.stdout or "").strip()[:300]
            if attempt < 2 and _is_retryable_error(err_msg):
                time.sleep(backoffs[attempt])
                continue
            raise RuntimeError(f"CLI '{cli}' failed (rc={proc.returncode}): {err_msg}")
        assert proc is not None

        data = _extract_json_result(cli, proc.stdout)
        if data.get("is_error") or data.get("status") == "ERROR":
            raise RuntimeError(f"CLI '{cli}' returned error: {str(data.get('error') or data.get('result') or '')[:300]}")

        answer = str(data.get("response") or data.get("result") or "").strip()
        if not answer:
            raise RuntimeError(f"CLI '{cli}' returned an empty response.")

        u = data.get("usage", {})
        exact_cost: Optional[float] = None
        if data.get("total_cost_usd") is not None:
            try:
                exact_cost = float(data["total_cost_usd"])
            except (TypeError, ValueError):
                exact_cost = None

        return {
            "answer": answer,
            "input_tokens": int(u.get("input_tokens", 0) or 0),
            "cache_read_tokens": int(u.get("cache_read_tokens", 0) or u.get("cache_read_input_tokens", 0) or 0),
            "cache_creation_tokens": int(u.get("cache_creation_tokens", 0) or u.get("cache_creation_input_tokens", 0) or 0),
            "output_tokens": int(u.get("output_tokens", 0) or 0),
            "exact_cost_usd": exact_cost,
        }


def zero_usage() -> Dict[str, Any]:
    return {
        "input_tokens": 0,
        "cache_read_tokens": 0,
        "cache_creation_tokens": 0,
        "output_tokens": 0,
        "exact_cost_usd": 0.0,
        "has_exact_cost": True,
    }


def add_usage(a: Dict[str, Any], b: Dict[str, Any]) -> Dict[str, Any]:
    has_exact = a.get("has_exact_cost", False) and (b.get("exact_cost_usd") is not None)
    exact_sum = (a.get("exact_cost_usd", 0.0) + float(b.get("exact_cost_usd") or 0.0)) if has_exact else 0.0
    return {
        "input_tokens": a["input_tokens"] + int(b.get("input_tokens", 0)),
        "cache_read_tokens": a["cache_read_tokens"] + int(b.get("cache_read_tokens", 0)),
        "cache_creation_tokens": a["cache_creation_tokens"] + int(b.get("cache_creation_tokens", 0)),
        "output_tokens": a["output_tokens"] + int(b.get("output_tokens", 0)),
        "exact_cost_usd": exact_sum,
        "has_exact_cost": has_exact,
    }


def compact_prose(cli: str, text: str, round_idx: int) -> Tuple[str, Dict[str, Any]]:
    if round_idx == 1:
        instruction = (
            "You are performing context compaction (round 1). "
            "Summarize the following conversation history into a clear ~800 words max prose summary. "
            "Preserve important user facts, dates, counts, preferences, names, and any updates that supersede earlier information:\n\n"
        )
    else:
        instruction = (
            f"You are performing context compaction (round {round_idx}). "
            "Merge the Prior Summary with the New Sessions below into an updated ~800 words max prose summary, "
            "preserving earlier user facts, dates, counts, preferences, and names unless superseded by newer sessions:\n\n"
        )
    res = invoke_cli(cli, instruction + text)
    return res["answer"], res


def update_checkpoint(cli: str, prev_topic_md: str, new_chunk: str, qid: str, chunk_idx: int) -> Tuple[str, Dict[str, Any]]:
    prev_block = f"Existing `topic.md` checkpoint:\n{prev_topic_md}\n\n" if prev_topic_md else ""
    prompt = (
        f"You are updating a structured Markdown checkpoint (`topic.md` for Task {qid}, checkpoint {chunk_idx}, ~800 words max). "
        "Merge any new user facts, preferences, counts, timelines, and updates from the new sessions below into the structured sections. "
        "Explicitly mark superseded values when the user updates earlier facts.\n\n"
        "Use these exact sections:\n"
        "## 1. User Profile & Entities\n"
        "## 2. Decisions, Preferences & Latest Updates (with dates; note superseded values)\n"
        "## 3. Chronological Events, Counts & Specifics\n\n"
        + prev_block
        + f"New sessions (Chunk {chunk_idx}):\n{new_chunk}"
    )
    res = invoke_cli(cli, prompt)
    return res["answer"], res


def answer_question(cli: str, context_label: str, context_text: str, qdate: str, question: str) -> Dict[str, Any]:
    prompt = (
        f"{context_label}:\n{context_text}\n\n"
        f"Current Date: {qdate}\n"
        f"Question: {question}\n"
        "Answer concisely and completely (include all requested items, numbers, or dates):"
    )
    return invoke_cli(cli, prompt, timeout=180)


def judge_answer(judge_cli: str, qtype: str, question: str, gold: str, pred: str) -> Tuple[bool, str]:
    """Official LongMemEval (ICLR 2025) category-aware binary YES/NO evaluation prompt."""
    extra_clause = ""
    if qtype == "temporal-reasoning":
        extra_clause = " Do not penalize off-by-one errors for the number of days."
    elif qtype == "knowledge-update":
        extra_clause = (
            " If the response contains some previous information along with an updated answer, "
            "the response should be considered as correct as long as the updated answer is the required answer."
        )

    prompt = (
        "I will give you a question, a correct answer, and a response from a model. "
        "Please answer yes if the response contains the correct answer. Otherwise, answer no. "
        "If the response is equivalent to the correct answer or contains all the intermediate steps "
        "to get the correct answer, you should also answer yes. If the response only contains a subset "
        f"of the information required by the answer, answer no.{extra_clause}\n\n"
        f"Question: {question}\n"
        f"Correct Answer: {gold}\n"
        f"Model Response: {pred}\n\n"
        "Answer ONLY 'yes' or 'no':"
    )
    res = invoke_cli(judge_cli, prompt, timeout=120)
    raw = res["answer"].strip()
    tokens = re.findall(r"\b(yes|no)\b", raw.lower())
    if not tokens:
        raise RuntimeError(f"Ambiguous judge output: {raw[:100]!r}")
    return tokens[0] == "yes", raw[:60]


def sample_balanced(data: List[Dict[str, Any]], limit: int) -> List[Dict[str, Any]]:
    cats = ("knowledge-update", "multi-session", "temporal-reasoning")
    by_cat = {c: [x for x in data if x.get("question_type") == c] for c in cats}
    sampled: List[Dict[str, Any]] = []
    idx = 0
    while len(sampled) < limit:
        added = False
        for c in cats:
            if idx < len(by_cat[c]) and len(sampled) < limit:
                sampled.append(by_cat[c][idx])
                added = True
        if not added:
            break
        idx += 1
    return sampled


def atomic_write_jsonl(path: Path, rows: List[Dict[str, Any]]) -> None:
    tmp = path.with_suffix(".jsonl.tmp")
    with open(tmp, "w", encoding="utf-8") as f:
        for r in rows:
            f.write(json.dumps(r) + "\n")
    tmp.replace(path)


def main():
    parser = argparse.ArgumentParser(description="LongMemEval-S (~120K tokens) 4-Arm Compaction vs. Checkpoint Runner")
    parser.add_argument("--dataset", default="benchmarks/datasets/longmemeval_s_cleaned.json")
    parser.add_argument("--cli", default="agy", choices=["agy", "claude"])
    parser.add_argument("--judge-cli", default="agy", choices=["agy", "claude"], help="CLI used for official LongMemEval YES/NO grading")
    parser.add_argument("--limit", type=int, default=9)
    parser.add_argument("--head-to-head", action="store_true", help="Run only Aggressive 40K Auto-Compact (compaction_3x) vs. Watcher 40K Checkpoint + /clear (checkpoint_clear)")
    parser.add_argument("--out", default="benchmarks/results/tier2_longmemeval_s.jsonl")
    args = parser.parse_args()

    req_arms = {"compaction_3x", "checkpoint_clear"} if args.head_to_head else EXPECTED_ARMS

    data = json.loads(Path(args.dataset).read_text(encoding="utf-8"))
    sampled = sample_balanced(data, args.limit)

    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)

    other_rows: List[Dict[str, Any]] = []
    results: List[Dict[str, Any]] = []
    done_qids = set()
    if out_path.exists():
        existing = [json.loads(l) for l in out_path.read_text(encoding="utf-8").splitlines() if l.strip()]
        by_qid: Dict[str, List[Dict[str, Any]]] = {}
        for r in existing:
            if r.get("cli") == args.cli:
                by_qid.setdefault(r["question_id"], []).append(r)
            else:
                other_rows.append(r)
        for qid_k, grp in by_qid.items():
            arm_set = {r.get("arm") for r in grp}
            valid = (
                req_arms.issubset(arm_set)
                and all(
                    "cache_creation_tokens" in r
                    and bool(str(r.get("pred", "")).strip())
                    and (
                        r.get("input_tokens", 0) > 0
                        or r.get("cache_read_tokens", 0) > 0
                        or r.get("cache_creation_tokens", 0) > 0
                    )
                    for r in grp if r.get("arm") in req_arms
                )
            )
            if valid:
                results.extend(grp)
                done_qids.add(qid_k)
        if done_qids:
            print(f"Resuming {out_path} ({args.cli}): {len(done_qids)} tasks already completed.", flush=True)

    for i, item in enumerate(sampled):
        qid = item.get("question_id", f"lmes-{i}")
        if qid in done_qids:
            continue
        qtype = item.get("question_type", "unknown")
        question = item["question"]
        qdate = item.get("question_date", "")
        gold = str(item.get("answer", ""))
        sessions = item.get("haystack_sessions", [])
        dates = item.get("haystack_dates", [])

        chunks = split_into_chunks(sessions, dates, num_chunks=3)
        full_hist = "\n\n".join(chunks)
        raw_chars = len(full_hist)

        # 2. 3x sequential prose compaction across 3 real chronological ~40K chunks
        s1, u_s1 = compact_prose(args.cli, chunks[0], round_idx=1)
        s2, u_s2 = compact_prose(args.cli, f"Prior Summary:\n{s1}\n\nNew Sessions:\n{chunks[1]}", round_idx=2)
        s3, u_s3 = compact_prose(args.cli, f"Prior Summary:\n{s2}\n\nNew Sessions:\n{chunks[2]}", round_idx=3)
        comp3_u = add_usage(add_usage(add_usage(zero_usage(), u_s1), u_s2), u_s3)
        ans_3x = answer_question(args.cli, "Compacted Session Summary (after 3 compactions)", s3, qdate, question)
        tot_3x = add_usage(comp3_u, ans_3x)

        # 3 & 4. Incremental structured topic.md checkpoint across the same 3 real chronological ~40K chunks
        t1, u_t1 = update_checkpoint(args.cli, "", chunks[0], qid, chunk_idx=1)
        t2, u_t2 = update_checkpoint(args.cli, t1, chunks[1], qid, chunk_idx=2)
        t3, u_t3 = update_checkpoint(args.cli, t2, chunks[2], qid, chunk_idx=3)
        chk_u = add_usage(add_usage(add_usage(zero_usage(), u_t1), u_t2), u_t3)

        # Arm 4: Checkpoint + /clear (clean reset per chunk)
        ans_wcr = answer_question(args.cli, "Active Structured Checkpoint (topic.md)", t3, qdate, question)
        tot_wcr = add_usage(chk_u, ans_wcr)

        arm_rows = [
            ("compaction_3x", ans_3x["answer"], tot_3x, len(s3.split())),
            ("checkpoint_clear", ans_wcr["answer"], tot_wcr, len(t3.split())),
        ]
        if not args.head_to_head:
            s_1x, u_1x = compact_prose(args.cli, full_hist, round_idx=1)
            ans_1x = answer_question(args.cli, "Compacted Session Summary (1x)", s_1x, qdate, question)
            tot_1x = add_usage(add_usage(zero_usage(), u_1x), ans_1x)
            wpc_ctx = f"=== topic.md ===\n{t3}\n\n=== Compacted Summary ===\n{s3}"
            ans_wpc = answer_question(args.cli, "Active Structured Checkpoint (topic.md) + Compacted Summary (3x)", wpc_ctx, qdate, question)
            tot_wpc = add_usage(add_usage(comp3_u, chk_u), ans_wpc)
            arm_rows.insert(0, ("compaction_1x", ans_1x["answer"], tot_1x, len(s_1x.split())))
            arm_rows.insert(2, ("checkpoint_plus_compaction_3x", ans_wpc["answer"], tot_wpc, len(wpc_ctx.split())))
        summary_flags = []
        for arm_name, pred, usage, ctx_words in arm_rows:
            correct, judge_raw = judge_answer(args.judge_cli, qtype, question, gold, pred)
            cost = (
                usage["exact_cost_usd"]
                if usage.get("has_exact_cost") and usage.get("exact_cost_usd", 0.0) > 0
                else est_cost_usd(
                    args.cli,
                    usage["input_tokens"],
                    usage["cache_read_tokens"],
                    usage["cache_creation_tokens"],
                    usage["output_tokens"],
                )
            )
            results.append({
                "cli": args.cli,
                "judge_cli": args.judge_cli,
                "dataset": "longmemeval_s_cleaned",
                "question_id": qid,
                "question_type": qtype,
                "num_sessions": len(sessions),
                "raw_est_tokens": raw_chars // 4,
                "context_words": ctx_words,
                "arm": arm_name,
                "correct": correct,
                "judge_raw": judge_raw,
                "gold": gold,
                "pred": pred[:2000],
                "input_tokens": usage["input_tokens"],
                "cache_read_tokens": usage["cache_read_tokens"],
                "cache_creation_tokens": usage["cache_creation_tokens"],
                "output_tokens": usage["output_tokens"],
                "est_cost_usd": round(cost, 5),
            })
            summary_flags.append(f"{arm_name}={correct}({ctx_words}w)")

        print(f"[{i + 1}/{len(sampled)}] {qid} ({qtype}, ~{raw_chars // 4} tok) | " + " | ".join(summary_flags), flush=True)
        atomic_write_jsonl(out_path, other_rows + results)

    print(f"\n=== LongMemEval-S Summary ({args.cli}) ===", flush=True)
    for arm_name in ("compaction_1x", "compaction_3x", "checkpoint_plus_compaction_3x", "checkpoint_clear"):
        sub = [r for r in results if r["arm"] == arm_name]
        if not sub:
            continue
        acc = sum(1 for r in sub if r["correct"]) / len(sub) * 100.0
        tot_cost = sum(r["est_cost_usd"] for r in sub)
        tot_prompt = sum(r["input_tokens"] + r["cache_read_tokens"] + r["cache_creation_tokens"] for r in sub)
        avg_w = sum(r.get("context_words", 0) for r in sub) / len(sub)
        print(f"  {arm_name:30s}: {acc:5.1f}% ({sum(1 for r in sub if r['correct'])}/{len(sub)}) | PromptTok={tot_prompt} | AvgCtx={avg_w:.0f}w | Cost=${tot_cost:.4f}", flush=True)


if __name__ == "__main__":
    main()
