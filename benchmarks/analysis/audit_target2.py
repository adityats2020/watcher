"""Independent audit of the Target 2 runs (resume vs. new session + note after an expired cache).

Re-derives every number from the raw run folders, without evocode_summary.py:
  - cost of every model call, priced from its own token counts (session files, de-duplicated by
    message id), checked against Claude Code's own total_cost_usd
  - the break: real wall-clock gap, no model calls inside it, and that the cache really expired
    (R: first call after the break re-writes most of the context; N/N0: it runs in a new session)
  - per arm, from the earliest break round of the compared arms to the end: cost, cache writes,
    rounds passed (official reward) and case score (verifier CASE_SUMMARY)

Usage:
  python benchmarks/analysis/audit_target2.py <R_job> <N_job> [<N0_job>] [--prices sonnet]
Job = a folder in benchmarks/datasets/evocode-runs (name or path).
"""
from __future__ import annotations

import argparse
import json
import re
from datetime import datetime
from pathlib import Path

RUNS = Path(__file__).resolve().parents[1] / "datasets" / "evocode-runs"
PRICES = {  # $/MTok, Anthropic list prices (edit to re-price)
    "sonnet": {"in": 2.0, "out": 10.0, "read": 0.10, "w5m": 2.50, "w1h": 4.0},
    "opus": {"in": 4.0, "out": 20.0, "read": 0.20, "w5m": 5.0, "w1h": 8.0},
}


def rnum(p: Path) -> int:
    return int(re.search(r"(\d+)$", p.name).group(1))


def ts(s: str) -> float:
    return datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()


def price(u: dict, p: dict) -> float:
    cc = u.get("cache_creation") or {}
    w1h = cc.get("ephemeral_1h_input_tokens", 0)
    w5m = cc.get("ephemeral_5m_input_tokens", 0)
    rest = u.get("cache_creation_input_tokens", 0) - w1h - w5m  # unlabelled writes: price as 1h
    return (u.get("input_tokens", 0) * p["in"] + u.get("output_tokens", 0) * p["out"]
            + u.get("cache_read_input_tokens", 0) * p["read"] + w5m * p["w5m"] + (w1h + rest) * p["w1h"]) / 1e6


def load(job: str, p: dict) -> dict:
    root = Path(job) if Path(job).is_dir() else RUNS / job
    trial = next(root.glob("theme*"))
    steps = sorted(trial.glob("steps/round-*"), key=rnum)
    calls: dict[str, dict] = {}
    reported: dict[str, float] = {}      # session -> cumulative cost at the last result seen
    round_reported: dict[int, float] = {}
    rounds: dict[int, dict] = {}
    brk = None
    restore_time = None
    for st in steps:
        r = rnum(st)
        for f in st.glob("agent/sessions/projects/*/*.jsonl"):
            for line in f.read_text(encoding="utf-8", errors="replace").splitlines():
                try:
                    d = json.loads(line)
                except json.JSONDecodeError:
                    continue
                m = d.get("message")
                if d.get("type") != "assistant" or not isinstance(m, dict) or not m.get("usage"):
                    continue
                if m["id"] not in calls:  # first round whose snapshot holds the call = round it was made in
                    # price each call by the model that made it (a fork can resume a Sonnet session on Opus)
                    mp = next((PRICES[k] for k in PRICES if k in str(m.get("model", ""))), p)
                    calls[m["id"]] = {"round": r, "t": ts(d["timestamp"]), "session": d.get("sessionId"),
                                      "usage": m["usage"], "cost": price(m["usage"], mp), "model": m.get("model")}
        before = sum(reported.values())
        for cc in st.glob("agent/claude-code*.txt"):  # claude-code-checkpoint.txt holds N's checkpoint call
            for line in cc.read_text(encoding="utf-8", errors="replace").splitlines():
                if '"type":"result"' not in line:
                    continue
                try:
                    d = json.loads(line)
                except json.JSONDecodeError:
                    continue
                if "total_cost_usd" in d:
                    reported[d.get("session_id")] = max(reported.get(d.get("session_id"), 0), d["total_cost_usd"])
        round_reported[r] = sum(reported.values()) - before
        rw = st / "verifier" / "reward.txt"
        out = st / "verifier" / "test-stdout.txt"
        m = re.search(r"CASE_SUMMARY total_cases=(\d+) success_count=(\d+)", out.read_text(errors="replace")) \
            if out.exists() else None
        fk = st / "agent" / "fork.txt"  # fork mode: rounds the agent skipped (no model call) are not graded work
        skipped = fk.exists() and f"round={r} skipped" in fk.read_text()
        rounds[r] = {"reward": None if skipped else (float(rw.read_text().strip()) if rw.exists() else None),
                     "cases": None if skipped else ((int(m.group(2)), int(m.group(1))) if m else None)}
        rt = st / "agent" / "restore.txt"
        if rt.exists() and restore_time is None:  # fork mode: session files copied in from the shared source run
            restore_time = int(dict(x.split("=", 1) for x in rt.read_text().split() if "=" in x)["restore_time"])
        bt = st / "agent" / "break.txt"
        if brk is None and bt.exists():
            kv = dict(x.split("=", 1) for x in bt.read_text().split())
            brk = {"round": r, "start": int(kv["break_start"]), "end": int(kv.get("break_end", 0)) or None,
                   "context": int(kv["context_tokens"]), "seconds": int(kv["break_seconds"])}
    if restore_time is not None:
        # A restored session that this fork never continued (N0) has no cost line here: its calls belong to the
        # source run, so drop them. Restored sessions the fork resumed (R, N's checkpoint) report a cumulative
        # total_cost_usd that includes the source calls, so those stay and the cross-check still holds.
        restored = {k: c for k, c in calls.items() if c["t"] < restore_time and c["session"] not in reported}
        calls = {k: c for k, c in calls.items() if k not in restored}
    else:
        restored = {}
    return {"name": root.name, "restore_time": restore_time, "calls": calls, "restored": restored, "reported": reported, "round_reported": round_reported,
            "rounds": rounds, "brk": brk}


def checkpoint_calls(run: dict, arm: str) -> list[dict]:
    """N's checkpoint: calls in the old session right after the break is logged (before the wait)."""
    b, calls = run["brk"], sorted(run["calls"].values(), key=lambda c: c["t"])
    if arm != "N" or not b or not b["end"]:
        return []
    old = {c["session"] for c in calls if c["t"] <= b["start"]} | {c["session"] for c in run.get("restored", {}).values()}
    if run.get("restore_time"):  # fork mode: the restored source session counts as the old session
        old |= {c["session"] for c in calls if c["t"] < run["restore_time"]}
    return [c for c in calls if b["start"] < c["t"] < b["end"] and c["session"] in old and c["t"] - b["start"] < 300]


def reprice_cold_checkpoint(run: dict, p: dict) -> float:
    """Fork mode with a cold source cache: N's checkpoint call re-writes the restored context, which a user
    checkpointing before leaving would have read from a warm cache. Re-price those writes (up to the break
    context, first checkpoint call only) at the read price. Returns the amount removed (US$). Disclosed."""
    ck = checkpoint_calls(run, "N")
    if not ck:
        return 0.0
    c = ck[0]
    w = min(c["usage"].get("cache_creation_input_tokens", 0), run["brk"]["context"])
    cut = w * (p["w1h"] - p["read"]) / 1e6
    c["cost_raw"] = c["cost"]
    c["cost"] -= cut
    c["repriced_tokens"] = w
    return cut


def check_break(run: dict, arm: str, warm: bool = False) -> list[str]:
    b, calls = run["brk"], sorted(run["calls"].values(), key=lambda c: c["t"])
    if not b or not b["end"]:
        return ["FAIL no completed break (break_end missing)"]
    out = []
    inside = [c for c in calls if b["start"] < c["t"] < b["end"]]
    # N writes its checkpoint right after the break is logged, in the old session, while the cache is warm.
    ckpt = checkpoint_calls(run, arm)
    if ckpt:
        reads = min(c["usage"].get("cache_read_input_tokens", 0) for c in ckpt)
        out.append(f"INFO checkpoint: {len(ckpt)} calls, ${sum(c['cost'] for c in ckpt):.4f}, "
                   f"old session, min cache read {reads:,}"
                   + (f"; cold source cache: {ckpt[0]['repriced_tokens']:,} writes re-priced at the read price "
                      f"(-${ckpt[0]['cost_raw'] - ckpt[0]['cost']:.4f})" if "cost_raw" in ckpt[0] else ""))
    inside = [c for c in inside if c not in ckpt]
    out.append(("PASS" if not inside else "FAIL") + f" no other model calls during the break ({len(inside)} found)")
    # restored source calls (fork mode, sessions this fork never continued) still mark when work last happened
    pre = sorted([c for c in calls if c["t"] <= b["start"]] + list(run.get("restored", {}).values()),
                 key=lambda c: c["t"]) + ckpt
    post = [c for c in calls if c["t"] >= b["end"]]
    gap = (post[0]["t"] - pre[-1]["t"]) / 60
    out.append(("PASS" if gap * 60 >= b["seconds"] else "FAIL") + f" idle gap {gap:.1f} min (break set to {b['seconds'] / 60:.0f} min)")
    first = post[0]
    u = first["usage"]
    if arm == "R":
        same = first["session"] == pre[-1]["session"]
        w = u.get("cache_creation_input_tokens", 0)
        out.append(("PASS" if same else "FAIL") + " R resumes the same session after the break")
        rd = u.get("cache_read_input_tokens", 0)
        if warm:  # control: break shorter than the cache TTL, so R should read the context from cache
            out.append(("PASS" if rd >= 0.8 * b["context"] else "FAIL")
                       + f" cache warm: first call reads {rd:,} of {b['context']:,} context tokens "
                       f"(writes {w:,})")
        else:
            out.append(("PASS" if w >= 0.8 * b["context"] else "FAIL")
                       + f" cache expired: first call re-writes {w:,} of {b['context']:,} context tokens "
                       f"(read {rd:,})")
    else:
        seen = {c["session"] for c in pre}
        out.append(("PASS" if first["session"] not in seen else "FAIL") + f" {arm} continues in a new session")
    return out


def window(run: dict, k: int) -> dict:
    cs = [c for c in run["calls"].values() if c["round"] >= k]
    rs = {r: v for r, v in run["rounds"].items() if r >= k and v["reward"] is not None}
    cases = [v["cases"] for v in rs.values() if v["cases"]]
    return {
        "calls": len(cs),
        "cost": sum(c["cost"] for c in cs),
        "cost_reported": sum(v for r, v in run["round_reported"].items() if r >= k),
        "writes": sum(c["usage"].get("cache_creation_input_tokens", 0) for c in cs),
        "passed": f"{sum(v['reward'] == 1.0 for v in rs.values())}/{len(rs)}",
        "case_score": sum(s / t for s, t in cases) / len(cases) if cases else None,
    }


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("jobs", nargs="+")
    ap.add_argument("--prices", default="sonnet", choices=PRICES)
    ap.add_argument("--cell", help="label for --json, e.g. d12_w1@168K")
    ap.add_argument("--warm", action="store_true",
                    help="warm-cache control (break shorter than the cache TTL): R must read, not re-write, its context")
    ap.add_argument("--json", help="append one JSON line with the per-arm window results to this file")
    ap.add_argument("--cold-checkpoint", action="store_true",
                    help="fork mode with a cold source cache: re-price N's checkpoint re-write at the read price")
    a = ap.parse_args()
    arms = ["R", "N", "N0"][: len(a.jobs)]
    runs = {arm: load(j, PRICES[a.prices]) for arm, j in zip(arms, a.jobs)}
    cut = reprice_cold_checkpoint(runs["N"], PRICES[a.prices]) if a.cold_checkpoint and "N" in runs else 0.0
    ok = True
    for arm, run in runs.items():
        total = sum(c.get("cost_raw", c["cost"]) for c in run["calls"].values())
        rep = sum(run["reported"].values())
        print(f"\n[{arm}] {run['name']}")
        lines = [("PASS" if abs(total - rep) <= 0.01 * rep else "FAIL")
                 + f" priced from tokens ${total:.4f} vs Claude Code's total_cost_usd ${rep:.4f}"]
        b = run["brk"]
        if b:
            lines.append(f"INFO break before round {b['round']} at {b['context']:,} context tokens")
        lines += check_break(run, arm, a.warm)
        for line in lines:
            ok &= not line.startswith("FAIL")
            print("  " + line)
    k = min(r["brk"]["round"] for r in runs.values() if r["brk"])
    rows = {arm: window(run, k) for arm, run in runs.items()}
    print(f"\nFrom round {k} (earliest break) to the end:")
    print(f"  {'arm':4} {'calls':>5} {'cost':>8} {'reported':>9} {'writes':>8} {'passed':>7} {'case':>6}")
    for arm, w in rows.items():
        cs = f"{w['case_score']:.4f}" if w["case_score"] is not None else "-"
        print(f"  {arm:4} {w['calls']:>5} ${w['cost']:>7.3f} ${w['cost_reported']:>8.3f} {w['writes'] / 1e3:>7.0f}K "
              f"{w['passed']:>7} {cs:>6}")
    for arm in arms[1:]:
        print(f"  {arm}/R cost ratio: {rows[arm]['cost'] / rows['R']['cost']:.3f} "
              f"(Claude-reported: {rows[arm]['cost_reported'] / rows['R']['cost_reported']:.3f})")
    print("\nALL CHECKS PASS" if ok else "\nSOME CHECKS FAILED")
    if a.json:
        rec = {"cell": a.cell, "prices": a.prices, "warm_control": a.warm, "checks_pass": ok, "from_round": k,
               **({"cold_checkpoint_repriced_usd": round(cut, 4)} if a.cold_checkpoint else {}),
               "arms": {arm: {"job": runs[arm]["name"],
                              "break_context": runs[arm]["brk"]["context"] if runs[arm]["brk"] else None,
                              **{key: (round(v, 4) if isinstance(v, float) else v) for key, v in rows[arm].items()}}
                        for arm in arms},
               "ratio_to_R": {arm: round(rows[arm]["cost"] / rows["R"]["cost"], 4) for arm in arms[1:]}}
        with open(a.json, "a", encoding="utf-8") as f:
            f.write(json.dumps(rec) + "\n")


if __name__ == "__main__":
    main()
