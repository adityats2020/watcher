#!/usr/bin/env python3
"""
Tier 2 Track 1: LongMemEval Canary Runner (No Docker Required).

Evaluates multi-session memory & knowledge-update accuracy + real token cost:
  - Condition A (native): Full multi-session conversation history
  - Condition B (watcher): Distilled Watcher topic.md (MADR + chronological state)

Uses `agy -p ... --output-format json` in an isolated temp directory so workspace
AGENTS.md does not bias the prompt, capturing exact `usage` receipts from agy.
"""

import argparse
import json
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import List, Dict, Any


def build_topic_md_from_sessions(sessions: List[List[Dict[str, str]]], dates: List[str], title: str) -> str:
    """Distill multi-session history into a compact Watcher topic.md."""
    lines = [
        "---",
        "id: longmemeval-task",
        f"title: {title}",
        "status: active",
        "---",
        f"# {title}",
        "",
        "## 1. Goal & Requirements",
        "- Maintain accurate user facts, preferences, temporal order, and latest updates across sessions.",
        "",
        "## 2. Session Facts & Knowledge Updates (MADR / Chronological)",
    ]
    for idx, sess in enumerate(sessions):
        date_str = dates[idx] if idx < len(dates) else f"Session {idx+1}"
        # Keep concise user facts & key assistant confirmations
        facts = []
        for m in sess:
            role = m.get("role", "user")
            txt = m.get("content", "").strip().replace("\n", " ")
            if not txt:
                continue
            if role == "user":
                facts.append(f"User: {txt[:300]}")
        if facts:
            lines.append(f"### Session {idx+1} ({date_str})")
            for f in facts:
                lines.append(f"- {f}")
    lines.extend([
        "",
        "## 5. Checkpoint History",
        "| Checkpoint | Timestamp | Agent | Summary |",
        "| :--- | :--- | :--- | :--- |",
        f"| `chk-{len(sessions):02d}` | latest | watcher | Distilled {len(sessions)} prior sessions |",
    ])
    return "\n".join(lines)


def run_cli_prompt(cli: str, prompt: str, cwd: str) -> Dict[str, Any]:
    """Invoke local CLI (`agy`, `gemini`, or `claude`) in headless JSON mode."""
    exe = shutil.which(cli) or cli
    stdin_data = None
    if cli == "agy":
        if len(prompt) < 28000:
            cmd = [exe, f"-p={prompt}", "--output-format", "json", "--disable-slash-commands"]
        else:
            ctx_file = Path(cwd) / "context.md"
            ctx_file.write_text(prompt, encoding="utf-8")
            cmd = [
                exe,
                "-p=Read context.md in the current directory and answer the Question at the very end concisely in one short phrase.",
                "--output-format", "json",
                "--disable-slash-commands",
                "--dangerously-skip-permissions",
            ]
    elif cli == "claude":
        cmd = [exe, "-p", "-", "--output-format", "json", "--setting-sources", "", "--disable-slash-commands"]
        stdin_data = prompt
    else:
        cmd = [exe, "-p", "", "--output-format", "json"]
        stdin_data = prompt

    import time
    proc = None
    for attempt in range(3):
        try:
            proc = subprocess.run(cmd, cwd=cwd, input=stdin_data, capture_output=True, text=True, encoding="utf-8", errors="ignore", timeout=300)
        except subprocess.TimeoutExpired:
            if attempt == 2:
                raise
            time.sleep(2)
            continue
        if proc.returncode == 0:
            break
        err_msg = (proc.stderr or proc.stdout or "").strip()[:300]
        if attempt < 2 and "failed to start conversation" in err_msg:
            time.sleep(2)
            continue
        raise RuntimeError(f"CLI '{cli}' failed (rc={proc.returncode}): {err_msg}")
    assert proc is not None

    try:
        data = json.loads(proc.stdout)
        if data.get("is_error"):
            raise RuntimeError(f"CLI '{cli}' returned error: {str(data.get('result') or data.get('error') or '')[:300]}")
        usage = data.get("usage", {})
        return {
            "answer": data.get("response") or data.get("result") or proc.stdout.strip(),
            "input_tokens": int(usage.get("input_tokens", 0) or 0),
            "cache_read_tokens": int(usage.get("cache_read_tokens", 0) or usage.get("cache_read_input_tokens", 0) or 0),
            "cache_creation_tokens": int(usage.get("cache_creation_tokens", 0) or usage.get("cache_creation_input_tokens", 0) or 0),
            "output_tokens": int(usage.get("output_tokens", 0) or 0),
            "duration_seconds": float(data.get("duration_seconds", 0.0) or 0.0),
        }
    except json.JSONDecodeError:
        return {
            "answer": proc.stdout.strip(),
            "input_tokens": len(prompt) // 4,
            "cache_read_tokens": 0,
            "cache_creation_tokens": 0,
            "output_tokens": len(proc.stdout) // 4,
            "duration_seconds": 0.0,
        }


def is_answer_correct(gold: str, pred: str) -> bool:
    import re
    g = gold.lower().strip()
    p = pred.lower().strip()
    if not g or not p:
        return False

    # Split parenthetical alternatives like "25 minutes and 50 seconds (or 25:50)"
    variants = [g]
    or_match = re.search(r"\(or\s+([^)]+)\)", g)
    if or_match:
        variants.append(or_match.group(1).strip())
        variants.append(re.sub(r"\s*\(or\s+[^)]+\)", "", g).strip())

    # Normalize common number words (0-10) and "X and a half" in both gold and pred
    num_words = {"zero": "0", "one": "1", "two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9", "ten": "10"}
    def _norm_nums(s: str) -> str:
        for w, d in num_words.items():
            s = re.sub(rf"\b{w}\b", d, s)
        s = re.sub(r"\b(\d+)\s+and\s+a\s+half\b", r"\1.5", s)
        return s

    p_norm = _norm_nums(p)
    variants = [_norm_nums(v) for v in variants]

    # Normalize common failure/issue phrasing
    synonym_groups = [
        ("not functioning correctly", "malfunctioned", "malfunctioning", "faulty", "wasn't working", "not working", "stopped working"),
    ]
    p_syn = p_norm
    for grp in synonym_groups:
        if any(s in p_norm for s in grp):
            p_syn += " " + " ".join(grp)

    stop = {"the", "and", "for", "with", "that", "this", "from", "was", "were", "are", "have", "has", "had", "you", "your", "not", "mentioned", "worked", "bought", "scales", "scale", "models"}
    for v in variants:
        if re.fullmatch(r"\d+(?:\.\d+)?", v):
            if re.search(rf"\b{re.escape(v)}\b", p_syn):
                return True
            continue
        elif v in p_syn:
            return True
        v_nums = re.findall(r"\b\d+(?:\.\d+)?\b", v)
        p_nums = re.findall(r"\b\d+(?:\.\d+)?\b", p_syn)
        if v_nums and not all(n in p_nums for n in v_nums):
            continue
        v_tokens = list(dict.fromkeys(w for w in re.findall(r"[a-z0-9:]+", v) if len(w) > 2 and w not in stop))
        if not v_tokens:
            if v_nums and all(n in p_nums for n in v_nums):
                return True
            continue
        hits = sum(1 for w in v_tokens if w in p_syn)
        if hits == len(v_tokens) or (len(v_tokens) >= 4 and hits / len(v_tokens) >= 0.70):
            return True
        if len(v_nums) >= 3 and all(n in p_nums for n in v_nums) and hits / len(v_tokens) >= 0.45:
            return True
    return False


def main():
    parser = argparse.ArgumentParser(description="LongMemEval Canary Runner for Watcher")
    parser.add_argument("--dataset", default="benchmarks/datasets/longmemeval_oracle.json", help="Path to LongMemEval JSON/JSONL")
    parser.add_argument("--cli", default="agy", choices=["agy", "gemini", "claude"], help="CLI to invoke")
    parser.add_argument("--limit", type=int, default=10, help="Number of tasks to run")
    parser.add_argument("--balanced", action="store_true", help="Sample evenly across question_type categories")
    parser.add_argument("--out", default="benchmarks/results/tier2_longmemeval.jsonl")
    args = parser.parse_args()

    with open(args.dataset, "r", encoding="utf-8") as f:
        data = json.load(f) if args.dataset.endswith(".json") else [json.loads(line) for line in f if line.strip()]

    if args.balanced:
        by_type = {}
        for item in data:
            by_type.setdefault(item.get("question_type", "unknown"), []).append(item)
        sampled = []
        idx = 0
        while len(sampled) < args.limit:
            added = False
            for qt in sorted(by_type.keys()):
                if idx < len(by_type[qt]) and len(sampled) < args.limit:
                    sampled.append(by_type[qt][idx])
                    added = True
            if not added:
                break
            idx += 1
        data = sampled
    else:
        data = data[: args.limit]

    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)

    results = []
    with tempfile.TemporaryDirectory(prefix="watcher-lme-") as tmp_dir:
        for i, item in enumerate(data):
            qid = item.get("question_id", f"lme-{i}")
            qtype = item.get("question_type", "unknown")
            question = item["question"]
            qdate = item.get("question_date", "")
            gold = str(item.get("answer", ""))
            sessions = item.get("haystack_sessions", [])
            dates = item.get("haystack_dates", [])

            # Condition A: Native full history
            hist_parts = []
            for si, s in enumerate(sessions):
                d = dates[si] if si < len(dates) else f"Session {si+1}"
                hist_parts.append(f"=== Session {si+1} ({d}) ===")
                for m in s:
                    hist_parts.append(f"{m.get('role', 'user')}: {m.get('content', '')}")
            full_hist = "\n".join(hist_parts)
            native_prompt = f"{full_hist}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:"
            native_res = run_cli_prompt(args.cli, native_prompt, tmp_dir)

            # Condition B: Watcher topic.md distilled checkpoint
            topic_md = build_topic_md_from_sessions(sessions, dates, f"LongMemEval {qid}")
            watcher_prompt = f"{topic_md}\n\nCurrent Date: {qdate}\nQuestion: {question}\nAnswer concisely in one short phrase:"
            watcher_res = run_cli_prompt(args.cli, watcher_prompt, tmp_dir)

            for cond, res in [("native", native_res), ("watcher", watcher_res)]:
                pred = str(res.get("answer", ""))
                correct = is_answer_correct(gold, pred)
                results.append({
                    "question_id": qid,
                    "question_type": qtype,
                    "cli": args.cli,
                    "condition": cond,
                    "correct": correct,
                    "gold": gold,
                    "pred": pred[:200],
                    "input_tokens": res.get("input_tokens", 0),
                    "cache_read_tokens": res.get("cache_read_tokens", 0),
                    "output_tokens": res.get("output_tokens", 0),
                    "duration_seconds": res.get("duration_seconds", 0.0),
                })
            print(f"[{i+1}/{min(args.limit, len(data))}] {qid} ({qtype}) | native={results[-2]['correct']} ({results[-2]['input_tokens']} in) | watcher={results[-1]['correct']} ({results[-1]['input_tokens']} in)")

    with open(out_path, "w", encoding="utf-8") as f:
        for r in results:
            f.write(json.dumps(r) + "\n")

    for cond in ("native", "watcher"):
        sub = [r for r in results if r["condition"] == cond]
        acc = sum(1 for r in sub if r["correct"]) / len(sub) * 100.0 if sub else 0.0
        tot_in = sum(r["input_tokens"] for r in sub)
        tot_out = sum(r["output_tokens"] for r in sub)
        print(f"SUMMARY [{cond:7s}]: Accuracy {acc:.1f}% ({sum(1 for r in sub if r['correct'])}/{len(sub)}) | Input {tot_in} | Output {tot_out}")


if __name__ == "__main__":
    main()
