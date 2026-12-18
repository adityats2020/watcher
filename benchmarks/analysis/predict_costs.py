"""ADR-016 Step 0: predicted cost of context policies, written before any live run.

Inputs
- Session shapes: published SWE-chat summary (benchmarks/results/swechat_distribution.json),
  never local transcripts. For each percentile we take calls per session, calls per prompt
  (request boundaries) and total input tokens; the average context per call gives the growth
  per call: avg = base + growth * calls / 2  (no compaction inside the shape).
- Prices: platform.claude.com/docs/en/about-claude/pricing (fetched 2026-12-12).
  Haiku 5.5 prices every token of a request at 5x once its prompt is over 100K tokens.
- Claude Code 2.1.346 defaults (measured 2026-12-12 with `/context` and one print-mode call):
  400K auto-compact window for Haiku 5.5 and Sonnet 5.5, 33K buffer -> compacts at ~367K;
  print mode writes the 1-hour cache (2x input price).

Assumptions (sensitivity printed): output tokens per call, compaction summary size, the
checkpoint note and the files a fresh session re-reads. These are guesses until the pilot
measures them.

Usage: python benchmarks/analysis/predict_costs.py [--json OUT]
"""
from __future__ import annotations

import argparse
import json
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]

# $/MTok: input, cache write 1h, cache read, output
PRICES = {
    "sonnet-5.5": [(None, (2.00, 4.00, 0.10, 10.00))],
    "opus-5.5": [(None, (4.00, 8.00, 0.20, 20.00))],
    "haiku-5.5": [(100_000, (0.10, 0.20, 0.01, 0.50)), (None, (0.50, 1.00, 0.05, 2.50))],
}
MODELS = ("sonnet-5.5", "opus-5.5")  # user 2026-12-12: "haiku is not important. we can just do sonnet"

BASE = 20_000          # system prompt + tools at session start (measured: ~20K in /context)
BUFFER = 33_000        # Claude Code autocompact buffer (measured)
SUMMARY = 9_000        # compaction summary size (EvoCode pilot: compressed to ~9K)
NOTE = 4_000           # Watcher checkpoint note (ConPact B notes: ~4-7K chars ~ 1-2K tokens; generous)
REREAD = 10_000        # files a fresh session re-reads to get going (assumption)
CHECKPOINT_OUT = 3_000 # output tokens to write topic.md (assumption)
# Measured in the d5_w9 Sonnet pilot (ADR-018): the cleared session made 17 more calls than the
# continuous one (58 vs 41) for +5.9K output: re-orientation calls (re-reading files, re-running tests).
REORIENT_CALLS = 17
REORIENT_OUT = 350


def rate(model: str, prompt_tokens: int) -> tuple[float, float, float, float]:
    for limit, r in PRICES[model]:
        if limit is None or prompt_tokens <= limit:
            return r
    raise ValueError(model)


@dataclass
class Shape:
    name: str
    calls: int
    calls_per_prompt: float
    growth: float  # new context tokens per call
    out: int       # output tokens per call


def call_cost(model: str, cached: int, new: int, out: int) -> float:
    """One call: `cached` tokens read from cache, `new` tokens written to the 1h cache, `out` output."""
    i, w, r, o = rate(model, cached + new)
    return (cached * r + new * w + out * o) / 1e6


def simulate(model: str, s: Shape, window: int, policy: str, clear_at: int = 0) -> dict:
    """policy: continuous | checkpoint_clear | early_compact | clear_no_note"""
    threshold = window - BUFFER
    ctx, cost, resets = BASE, 0.0, 0
    cost += call_cost(model, 0, BASE, 0)  # first cache write of the prefix
    boundary = max(1, round(s.calls_per_prompt))
    prev_out = 0  # the previous call's output enters the prompt and is written to the 1h cache
    pending_reorient = 0
    for k in range(1, s.calls + 1):
        g = int(s.growth)
        while pending_reorient:  # extra calls a new session spends finding its way back
            pending_reorient -= 1
            gr = REREAD // REORIENT_CALLS
            cost += call_cost(model, ctx, gr + prev_out, REORIENT_OUT)
            ctx += gr + REORIENT_OUT
            prev_out = REORIENT_OUT
        cost += call_cost(model, ctx, g + prev_out, s.out)
        ctx += g + s.out
        prev_out = s.out
        at_boundary = k % boundary == 0 and k < s.calls
        if policy != "continuous" and at_boundary and ctx >= clear_at:
            resets += 1
            if policy == "early_compact":  # same session: no re-orientation calls (not measured)
                cost += call_cost(model, ctx, prev_out, SUMMARY)
                ctx = BASE + SUMMARY
            else:
                if policy == "checkpoint_clear":
                    cost += call_cost(model, ctx, prev_out, CHECKPOINT_OUT)
                ctx = BASE + (0 if policy == "clear_no_note" else NOTE)
                pending_reorient = REORIENT_CALLS  # REREAD tokens arrive over these calls
            cost += call_cost(model, 0, ctx, 0)
            prev_out = 0
        if ctx >= threshold:  # native auto-compaction (all policies)
            resets += 1
            cost += call_cost(model, ctx, prev_out, SUMMARY)
            ctx = BASE + SUMMARY
            cost += call_cost(model, 0, ctx, 0)
            prev_out = 0
    return {"cost": cost, "resets": resets}


def resume_after_break(model: str, ctx: int, rest_calls: int, growth: int, out: int, window: int) -> dict:
    """Target 2: break longer than the 1h cache, then the same remaining work.
    R  = --resume: the whole context is written to the cache again on the first call.
    N  = "checkpoint" before the break (cache warm) + new session with the note, plus re-orientation calls.
    N0 = new session with nothing carried over, plus re-orientation calls."""
    threshold = window - BUFFER

    def run(start_ctx: int, extra: float, reorient: bool) -> float:
        c, cost = start_ctx, extra + call_cost(model, 0, start_ctx, 0)
        prev = 0
        calls = ([(REREAD // REORIENT_CALLS, REORIENT_OUT)] * REORIENT_CALLS if reorient else []) + [(growth, out)] * rest_calls
        for g, o in calls:
            cost += call_cost(model, c, g + prev, o)
            c += g + o
            prev = o
            if c >= threshold:
                cost += call_cost(model, c, prev, SUMMARY) + call_cost(model, 0, BASE + SUMMARY, 0)
                c, prev = BASE + SUMMARY, 0
        return cost

    resume = run(ctx, 0.0, False)
    checkpoint = call_cost(model, ctx, 0, CHECKPOINT_OUT)  # written while the cache is warm
    new = run(BASE + NOTE, checkpoint, True)
    new0 = run(BASE, 0.0, True)
    return {"resume": resume, "new_session": new, "new_no_note": new0,
            "saving_pct": 100 * (1 - new / resume), "N_over_R": new / resume, "N0_over_R": new0 / resume}


def shapes(out: int) -> list[Shape]:
    d = json.loads((ROOT / "benchmarks/results/swechat_distribution.json").read_text())["all"]
    res = []
    for view in ("by_session", "by_cost"):
        for p in ("p50", "p75", "p90"):
            calls = int(d[view]["api_call_count"][p])
            avg = d[view]["total_input"][p] / calls
            growth = max(200.0, 2 * (avg - BASE) / calls - out)
            res.append(Shape(f"{view}.{p}", calls, d[view]["calls_per_prompt"][p], growth, out))
    return res


def calibrate() -> list[dict]:
    """Replay the measured d5_w9 Sonnet pilot (tier2_evocode_adr016.jsonl): A $1.832 (41 calls,
    context 20K -> ~145K), B $1.907 (58 calls, one clear at ~95K). 15 rounds; output 88K / 41 calls."""
    out = 2150
    s = Shape("d5_w9", 41, 41 / 15, (145_000 - BASE) / 41 - out, out)
    a = simulate("sonnet-5.5", s, 400_000, "continuous")["cost"]
    b = simulate("sonnet-5.5", s, 400_000, "checkpoint_clear", clear_at=95_000)
    return [{"arm": "A", "model": round(a, 3), "measured": 1.832},
            {"arm": "B", "model": round(b["cost"], 3), "measured": 1.907, "clears": b["resets"]},
            {"arm": "B/A", "model": round(b["cost"] / a, 3), "measured": 1.041}]


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--json", default=str(ROOT / "benchmarks/results/predictions_adr016.json"))
    ap.add_argument("--out-per-call", type=int, default=2150, help="measured in the d5_w9 pilot (was 1000)")
    a = ap.parse_args()
    cal = calibrate()
    print("Calibration (d5_w9 Sonnet pilot replay):")
    for r in cal:
        print("  ", r)
    print()
    out_rows = []
    for out in (a.out_per_call,):
        for s in shapes(out):
            for model in MODELS:
                for window, label in ((400_000, "default 400K"), (200_000, "200K")):
                    base = simulate(model, s, window, "continuous")
                    row = {"shape": s.name, "calls": s.calls, "calls_per_prompt": round(s.calls_per_prompt, 1),
                           "growth": round(s.growth), "model": model, "window": label,
                           "A_continuous": round(base["cost"], 3), "A_resets": base["resets"]}
                    for pol, key in (("checkpoint_clear", "B"), ("early_compact", "C"), ("clear_no_note", "D")):
                        best = None
                        for x in (60_000, 90_000, 150_000):
                            r = simulate(model, s, window, pol, clear_at=x)
                            if best is None or r["cost"] < best[1]["cost"]:
                                best = (x, r)
                        row[f"{key}_cost"] = round(best[1]["cost"], 3)
                        row[f"{key}_vs_A_pct"] = round(100 * (best[1]["cost"] / base["cost"] - 1), 1)
                        row[f"{key}_clear_at"] = best[0]
                    out_rows.append(row)
    resume_rows = []
    for model in MODELS:
        for ctx in (60_000, 90_000, 150_000, 250_000):
            r = resume_after_break(model, ctx, rest_calls=40, growth=2000, out=a.out_per_call, window=400_000)
            resume_rows.append({"model": model, "ctx_at_break": ctx, **{k: round(v, 4) for k, v in r.items()}})
    # Opus inference: same prices x2, so a ratio moves only if the token trace differs.
    # Sensitivity of B/A to the trace shape (output per call, context growth per call).
    sens = []
    base_shape = next(x for x in shapes(a.out_per_call) if x.name == "by_cost.p50")
    for out in (500, 1000, 2150, 3000):
        for gm in (0.5, 1.0, 2.0):
            for cm in (0.5, 1.0, 2.0):
                sh = Shape("sens", int(base_shape.calls * cm), base_shape.calls_per_prompt, base_shape.growth * gm, out)
                ra = simulate("sonnet-5.5", sh, 400_000, "continuous")["cost"]
                rb = simulate("sonnet-5.5", sh, 400_000, "checkpoint_clear", clear_at=90_000)["cost"]
                sens.append({"out_per_call": out, "growth_x": gm, "calls_x": cm, "B_over_A": round(rb / ra, 3)})
    Path(a.json).write_text(json.dumps({"targets_1_3": out_rows, "target_2": resume_rows, "opus_sensitivity_B_over_A": sens,
                                        "assumptions": {"BASE": BASE, "BUFFER": BUFFER, "SUMMARY": SUMMARY,
                                                        "NOTE": NOTE, "REREAD": REREAD,
                                                        "CHECKPOINT_OUT": CHECKPOINT_OUT,
                                                        "output_per_call": a.out_per_call, "REORIENT_CALLS": REORIENT_CALLS,
                                                        "REORIENT_OUT": REORIENT_OUT}, "calibration": cal}, indent=1))
    print(f"{'shape':16} {'calls':>5} {'c/p':>5} {'grow':>5} {'model':10} {'window':12} "
          f"{'A $':>8} {'B vs A':>7} {'C vs A':>7} {'D vs A':>7} B_at")
    for r in out_rows:
        print(f"{r['shape']:16} {r['calls']:5} {r['calls_per_prompt']:5} {r['growth']:5} {r['model']:10} "
              f"{r['window']:12} {r['A_continuous']:8.3f} {r['B_vs_A_pct']:6.1f}% {r['C_vs_A_pct']:6.1f}% "
              f"{r['D_vs_A_pct']:6.1f}% {r['B_clear_at']//1000}K")
    print("\nB/A sensitivity (Sonnet prices; identical for Opus prices), cost-weighted median shape, clear at 90K")
    for r in sens:
        print(f"  out {r['out_per_call']:5}  growth x{r['growth_x']}  calls x{r['calls_x']}  B/A {r['B_over_A']}")
    print("\nTarget 2: break > 1h, then 40 more calls (+2K context, out-per-call output each)")
    for r in resume_rows:
        print(f"  {r['model']:10} ctx {r['ctx_at_break']//1000:4}K  resume ${r['resume']:.4f}  "
              f"new session ${r['new_session']:.4f}  saving {r['saving_pct']:.0f}%")


if __name__ == "__main__":
    main()
