"""Summarize EvoCode-Bench pilot runs (benchmarks/live/run_evocode.sh) per arm.

    python benchmarks/analysis/evocode_summary.py [job_dir ...]   # default: every job in benchmarks/datasets/evocode-runs

Per round: verifier reward (official), test cases passed (CASE_SUMMARY, when the verifier prints it),
compactions and clears so far, and whether the grader hit a leftover-process port conflict.
Per run: official score (mean round reward), case score, tokens, list-price cost and agent wall time.

Tokens come from the Claude Code session files (every model call, de-duplicated by message id, across all
sessions of the run, so the arm-3 "checkpoint" call and fresh sessions are included). Compaction summarizer
calls are not written to the session files; their cost is not included (same for every arm).
Cost uses list prices per MTok for the model in the job name (Haiku 5.5 prices were checked against
Claude Code's own costUSD for the same calls; Sonnet 5.5: $2 in / $10 out, cache read $0.10, write $2.50 / $4 - which reproduces Claude Code's costUSD).
The headline cost is Claude Code's own: each `claude -p` result reports the session's cumulative
total_cost_usd, so the run's cost is the last result of each session, summed over sessions. That figure
includes compaction summarizer calls; the session-file figure (cost_session_calls_usd) does not.
"""

from __future__ import annotations

import json
import re
import sys
from datetime import datetime
from pathlib import Path

RUNS = Path(__file__).resolve().parents[1] / "datasets" / "evocode-runs"
PRICES = {  # $/MTok
    "opus": {"input": 4.0, "output": 20.0, "cache_read": 0.20, "cache_5m": 5.0, "cache_1h": 8.0},
    "haiku": {"input": 0.10, "output": 0.50, "cache_read": 0.01, "cache_5m": 0.125, "cache_1h": 0.20},
    "sonnet": {"input": 2.0, "output": 10.0, "cache_read": 0.10, "cache_5m": 2.50, "cache_1h": 4.0},
}


def prices_for(job_name: str) -> dict:
    for family, p in PRICES.items():
        if family in job_name:
            return p
    raise ValueError(f"no price table for job {job_name}")


def round_key(p: Path) -> int:
    m = re.search(r"(\d+)$", p.name)
    return int(m.group(1)) if m else 0


def session_calls(trial: Path) -> dict[str, dict]:
    """Every assistant model call across all session files of the trial, keyed by message id."""
    calls: dict[str, dict] = {}
    for f in trial.glob("steps/*/agent/sessions/projects/*/*.jsonl"):
        for line in f.read_text(encoding="utf-8", errors="replace").splitlines():
            try:
                d = json.loads(line)
            except json.JSONDecodeError:
                continue
            msg = d.get("message")
            if isinstance(msg, dict) and isinstance(msg.get("usage"), dict) and msg.get("id"):
                calls[msg["id"]] = msg["usage"]
    return calls


def cost(usage: dict, PRICE: dict) -> float:
    cc = usage.get("cache_creation") or {}
    w1h = int(cc.get("ephemeral_1h_input_tokens") or 0)
    w5m = int(cc.get("ephemeral_5m_input_tokens") or 0)
    total_write = int(usage.get("cache_creation_input_tokens") or 0)
    if w1h + w5m == 0:
        w5m = total_write
    return (
        int(usage.get("input_tokens") or 0) * PRICE["input"]
        + int(usage.get("output_tokens") or 0) * PRICE["output"]
        + int(usage.get("cache_read_input_tokens") or 0) * PRICE["cache_read"]
        + w5m * PRICE["cache_5m"]
        + w1h * PRICE["cache_1h"]
    ) / 1e6


def reported_cost(trial: Path) -> tuple[float, dict]:
    """Claude Code's own cost and token totals: the last (cumulative) result of each session, summed."""
    last: dict[str, dict] = {}
    # claude-code-checkpoint.txt (clear arm) holds the checkpoint call that the step's fresh run overwrote.
    # claude-code-compact.txt (early_compact arm) holds the /compact call, kept the same way.
    files = sorted(trial.glob("steps/*/agent/claude-code*.txt"), key=lambda p: (round_key(p.parent.parent), p.name == "claude-code.txt"))
    for f in files:
        for line in f.read_text(encoding="utf-8", errors="replace").splitlines():
            try:
                d = json.loads(line)
            except json.JSONDecodeError:
                continue
            if isinstance(d, dict) and d.get("type") == "result" and d.get("session_id"):
                last[d["session_id"]] = d
    tok: dict[str, int] = {}
    for d in last.values():
        for mu in (d.get("modelUsage") or {}).values():
            for k in ("inputTokens", "outputTokens", "cacheReadInputTokens", "cacheCreationInputTokens"):
                tok[k] = tok.get(k, 0) + int(mu.get(k) or 0)
    return sum(float(d.get("total_cost_usd") or 0) for d in last.values()), tok


def compactions_through(trial: Path, step: Path) -> int:
    """Compaction boundaries in the session file(s) as they stood at the end of this step."""
    ids = set()
    for f in step.glob("agent/sessions/projects/*/*.jsonl"):
        for line in f.read_text(encoding="utf-8", errors="replace").splitlines():
            if '"compact_boundary"' in line:
                try:
                    ids.add(json.loads(line).get("uuid"))
                except json.JSONDecodeError:
                    pass
    return len(ids)


CHECKPOINT_MESSAGE = "checkpoint (I'm about to /clear)"  # watcher_agent.WatcherClearClaudeCode


def clears_through(step: Path) -> int:
    """Clears done by the end of this step: user turns carrying the arm-3 checkpoint message in the session files."""
    n = 0
    for f in step.glob("agent/sessions/projects/*/*.jsonl"):
        for line in f.read_text(encoding="utf-8", errors="replace").splitlines():
            if CHECKPOINT_MESSAGE not in line:
                continue
            try:
                d = json.loads(line)
            except json.JSONDecodeError:
                continue
            if d.get("type") == "user" and (d.get("message") or {}).get("content") == CHECKPOINT_MESSAGE:
                n += 1
    return n


def policy_log(step: Path) -> tuple[int | None, dict]:
    """(context tokens at this round's start, decisions so far) from the arm's watcher-clear.txt
    (written by the clear, early_compact and clear_nonote arms; the file accumulates across rounds)."""
    f = step / "agent" / "watcher-clear.txt"
    if not f.exists():
        f = step / "agent" / "session-resume.txt"
    if not f.exists():
        return None, {}
    ctx, decisions = None, {}
    for line in f.read_text(encoding="utf-8", errors="replace").splitlines():
        m = re.search(r"context_tokens=(\d+)", line)
        if m:
            ctx = int(m.group(1))
        d = re.search(r"decision=(\w+)", line)
        if d:
            decisions[d.group(1)] = decisions.get(d.group(1), 0) + 1
    return ctx, decisions


def context_at_end(step: Path) -> tuple[int, int]:
    """(context at the end of this round, peak context in this round's calls) from the newest session file
    in the step: prompt tokens of main-thread calls (input + cache read + cache write)."""
    files = sorted(step.glob("agent/sessions/projects/*/*.jsonl"), key=lambda f: f.stat().st_mtime)
    if not files:
        return 0, 0
    sizes = []
    for line in files[-1].read_text(encoding="utf-8", errors="replace").splitlines():
        try:
            d = json.loads(line)
        except json.JSONDecodeError:
            continue
        msg = d.get("message")
        if d.get("type") == "assistant" and not d.get("isSidechain") and isinstance(msg, dict) and isinstance(msg.get("usage"), dict):
            u = msg["usage"]
            sizes.append(sum(int(u.get(k) or 0) for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")))
    return (sizes[-1], max(sizes)) if sizes else (0, 0)


def post_break(trial: Path, PRICE: dict) -> dict | None:
    """Target 2: cost and tokens of every model call made from the break start on (break.txt, written by the
    *AfterBreak / NewSession* agents), the arm-N checkpoint call included. None when the run had no break."""
    marks = sorted(trial.glob("steps/*/agent/break.txt"), key=lambda p: round_key(p.parent.parent))
    if not marks:
        return None
    text = marks[-1].read_text(encoding="utf-8", errors="replace")
    m = re.search(r"break_start=(\d+) context_tokens=(\d+)", text)
    if not m:
        return None
    start, ctx = int(m.group(1)), int(m.group(2))
    end = re.search(r"break_end=(\d+)", text)
    step = next((p.parent.parent.name for p in marks if "break_start" in p.read_text(encoding="utf-8", errors="replace")), None)
    calls: dict[str, dict] = {}
    for f in trial.glob("steps/*/agent/sessions/projects/*/*.jsonl"):
        for line in f.read_text(encoding="utf-8", errors="replace").splitlines():
            try:
                d = json.loads(line)
            except json.JSONDecodeError:
                continue
            msg, ts = d.get("message"), d.get("timestamp")
            if not (isinstance(msg, dict) and isinstance(msg.get("usage"), dict) and msg.get("id") and ts):
                continue
            if datetime.fromisoformat(ts.replace("Z", "+00:00")).timestamp() >= start:
                calls[msg["id"]] = msg["usage"]
    tok = {k: sum(int(u.get(k) or 0) for u in calls.values())
           for k in ("input_tokens", "output_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")}
    # No break_end = the wait never finished (e.g. the PC slept and Harbor's deadline killed the step, 2026-12-13):
    # the break round's instruction was never sent and new-session arms never started their new session.
    return {"break_round": step, "context_at_break": ctx, "break_s": (int(end.group(1)) - start) if end else None,
            "valid": bool(end),
            "calls": len(calls), "tokens": tok, "cost_usd": sum(cost(u, PRICE) for u in calls.values())}


def summarize(job: Path) -> dict | None:
    trials = [p for p in job.iterdir() if p.is_dir() and (p / "steps").is_dir()]
    if not trials:
        return None
    trial = trials[0]
    steps = sorted((trial / "steps").iterdir(), key=round_key)
    rounds = []
    for s in steps:
        stdout = s / "verifier" / "test-stdout.txt"
        text = stdout.read_text(encoding="utf-8", errors="replace") if stdout.exists() else ""
        reward_f = s / "verifier" / "reward.txt"
        reward = float(reward_f.read_text().strip()) if reward_f.exists() else None
        m = re.search(r"total_cases=(\d+)\s+success_count=(\d+)", text)
        clears = clears_through(s)
        ctx_start, decisions = policy_log(s)
        ctx_end, ctx_peak = context_at_end(s)
        rounds.append({
            "round": s.name,
            "reward": reward,
            "cases": (int(m.group(2)), int(m.group(1))) if m else None,
            "compactions_so_far": compactions_through(trial, s),
            "clears_so_far": clears,
            "port_conflict": "address already in use" in text,
            # Sessions that exist by the end of this round; more than one in a continuous arm without a
            # clear means the session was not carried over (an invalid round for that arm).
            "sessions_so_far": len(list(s.glob("agent/sessions/projects/*/*.jsonl"))),
            "topic_note": (s / "agent" / "watcher-topic.md").exists(),
            "context_at_start": ctx_start,
            "context_at_end": ctx_end,
            "context_peak": ctx_peak,
            "decisions_so_far": decisions,
        })
    calls = session_calls(trial)
    tok = {k: sum(int(u.get(k) or 0) for u in calls.values())
           for k in ("input_tokens", "output_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")}
    reported = reported_cost(trial)
    result = json.loads((trial / "result.json").read_text(encoding="utf-8")) if (trial / "result.json").exists() else {}
    started, finished = result.get("started_at"), result.get("finished_at")
    wall = None
    if started and finished:
        wall = (datetime.fromisoformat(finished.replace("Z", "+00:00")) - datetime.fromisoformat(started.replace("Z", "+00:00"))).total_seconds()
    pb = post_break(trial, prices_for(job.name))
    if pb:  # scores of the rounds from the break on (the Target 2 quality guard)
        after = [r for r in rounds if round_key(Path(r["round"])) >= round_key(Path(pb["break_round"]))]
        pb["score"] = sum(r["reward"] or 0.0 for r in after) / len(after) if after else None
        pb["case_score"] = (sum((r["cases"][0] / r["cases"][1]) if r["cases"] and r["cases"][1] else 0.0 for r in after) / len(after)) if after else None
    rewards = [r["reward"] or 0.0 for r in rounds]
    case_ratios = [(r["cases"][0] / r["cases"][1]) if r["cases"] and r["cases"][1] else 0.0 for r in rounds]
    return {
        "job": job.name,
        "arm": job.name.split("-")[0],
        "rounds": rounds,
        "score": sum(rewards) / len(rewards) if rewards else 0.0,
        "case_score": sum(case_ratios) / len(case_ratios) if case_ratios else 0.0,
        "model_calls": len(calls),
        "tokens": tok,
        "cost_usd": reported[0],
        "tokens_reported": reported[1],
        "cost_session_calls_usd": sum(cost(u, prices_for(job.name)) for u in calls.values()),
        "wall_s": wall,
        "post_break": pb,
    }


def main() -> None:
    jobs = [Path(a) for a in sys.argv[1:]] or sorted(p for p in RUNS.iterdir() if p.is_dir() and not p.name.startswith("oracle"))
    for job in jobs:
        s = summarize(job)
        if not s:
            continue
        print(f"\n== {s['job']}  (arm: {s['arm']})")
        print(f"   score {s['score']:.3f} | case score {s['case_score']:.3f} | calls {s['model_calls']} | "
              f"cost ${s['cost_usd']:.4f} (session-file calls ${s['cost_session_calls_usd']:.4f}) | wall {s['wall_s'] or 0:.0f}s | tokens {s['tokens']}")
        for r in s["rounds"]:
            cases = f"{r['cases'][0]}/{r['cases'][1]}" if r["cases"] else "-"
            flags = " PORT-CONFLICT" if r["port_conflict"] else ""
            print(f"   {r['round']:>9}: reward {r['reward']}  cases {cases:>7}  compactions {r['compactions_so_far']}  "
                  f"clears {r['clears_so_far']}  sessions {r['sessions_so_far']}  ctx end/peak {r['context_at_end']//1000}K/{r['context_peak']//1000}K  "
                  f"policy {r['decisions_so_far'] or '-'}{flags}")
        if s["post_break"]:
            pb = s["post_break"]
            if not pb["valid"]:
                print("   INVALID: the break never completed (no break_end); this run is not a Target 2 result")
            print(f"   post-break (from {pb['break_round']}, ctx {pb['context_at_break']//1000}K, break {pb['break_s']}s): "
                  f"{pb['calls']} calls score {pb['score']} case {pb['case_score']} ${pb['cost_usd']:.4f} tokens {pb['tokens']}")
        print(json.dumps({k: v for k, v in s.items() if k != "rounds"}))


if __name__ == "__main__":
    main()
