"""Pre-registered predictions for the next Target 2 cells (resume vs. note + new session after a break).

Uses the calibrated model in predict_costs.py unchanged (ADR-019). Inputs per cell come from the
already-run resume (R) arm of the same task: context at the break, model calls left, output and
context growth per call (measured with audit_target2.py's loader). Written BEFORE the runs.

  python benchmarks/analysis/predict_target2_cells.py [--json benchmarks/results/predictions_target2_cells.json]
"""
import argparse
import json
from datetime import date

from predict_costs import BASE, SUMMARY, call_cost, resume_after_break

MODEL, WINDOW = "sonnet-5.5", 400_000
IDLE_MIN = 200_000  # Claude idle compaction default threshold (CLAUDE_CODE_IDLE_COMPACT_MIN_TOKENS)
TOL = 0.15  # pass band on the N/R cost ratio, as in ADR-019

# Measured from the R arms (rounds from the break to the end).
BACKTEST = [  # model vs. already-audited results
    {"cell": "d5_w9 @123K, 62 min", "ctx": 123_332, "calls": 15, "growth": 581, "out": 1103, "measured_N_R": 0.628},
    {"cell": "d5_w1 @122K, 62 min", "ctx": 121_644, "calls": 13, "growth": 4291, "out": 2334, "measured_N_R": 0.888},
]
CELLS = [
    {"cell": "d12_w1 @168K, 62 min (BREAK_AT 120000)", "ctx": 168_237, "calls": 38, "growth": 1411, "out": 2710},
    {"cell": "d12_w1 @~274K, 62 min (BREAK_AT 250000)", "ctx": 274_107, "calls": 15, "growth": 1440, "out": 2026,
     "caveat": "Headless runs have no Claude idle compaction; an interactive Claude session >=200K would compact "
               "at ~54 min idle, so R overstates real Claude resume cost here. Holds as-is for agy/Codex/Gemini."},
    # Declared 2026-12-20 before the run: second task, large context, short follow-up (2 rounds, ~5 calls).
    # Inputs from the d5_w1 R run (rounds 12-13 after a boundary at ~184K); same caveat as above.
    {"cell": "d5_w1 @~184K, 62 min (BREAK_AT 180000)", "ctx": 184_000, "calls": 5, "growth": 4291, "out": 2334,
     "caveat": "Model was optimistic on d5_w1 at 122K (predicted 0.792, measured 0.888)."},
]


def warm_resume(ctx, calls, growth, out):
    """Break shorter than the 1h cache: R's first call reads the context instead of re-writing it."""
    r = resume_after_break(MODEL, ctx, calls, growth, out, WINDOW)
    rewrite = call_cost(MODEL, 0, ctx, 0)
    return {"N_over_R_warm": r["new_session"] / (r["resume"] - rewrite)}


def idle_compacted(ctx, calls, growth, out):
    """R after Claude idle compaction (~54 min, cache still warm): summary written, then the session
    continues from BASE + SUMMARY. Lower bound for R: no re-orientation calls assumed."""
    r = resume_after_break(MODEL, ctx, calls, growth, out, WINDOW)
    small = resume_after_break(MODEL, BASE + SUMMARY, calls, growth, out, WINDOW)["resume"]
    compact = call_cost(MODEL, ctx, 0, SUMMARY)
    return {"N_over_R_idle_compacted": r["new_session"] / (small + compact)}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--json", default="benchmarks/results/predictions_target2_cells.json")
    a = ap.parse_args()
    res = {"written": str(date.today()), "model": MODEL, "tolerance": TOL, "backtest": [], "cells": []}

    print("Backtest (model vs. audited runs):")
    for c in BACKTEST:
        p = resume_after_break(MODEL, c["ctx"], c["calls"], c["growth"], c["out"], WINDOW)
        row = {**c, "predicted_N_R": round(p["N_over_R"], 3), "predicted_N0_R": round(p["N0_over_R"], 3)}
        row["within_tol"] = abs(row["predicted_N_R"] - c["measured_N_R"]) <= TOL
        res["backtest"].append(row)
        print(f"  {c['cell']}: predicted N/R {row['predicted_N_R']}, measured {c['measured_N_R']}, "
              f"{'within' if row['within_tol'] else 'OUTSIDE'} ±{TOL}")

    print("\nPredictions (pass: measured N/R within ±0.15 of predicted):")
    for c in CELLS:
        p = resume_after_break(MODEL, c["ctx"], c["calls"], c["growth"], c["out"], WINDOW)
        row = {**c, "predicted_R_usd": round(p["resume"], 3), "predicted_N_usd": round(p["new_session"], 3),
               "predicted_N_R": round(p["N_over_R"], 3), "predicted_N0_R": round(p["N0_over_R"], 3),
               "N_over_R_idle_compacted": round(idle_compacted(c["ctx"], c["calls"], c["growth"], c["out"])
                                                ["N_over_R_idle_compacted"], 3) if c["ctx"] >= IDLE_MIN else None}
        res["cells"].append(row)
        print(f"  {c['cell']}: R ${row['predicted_R_usd']}, N ${row['predicted_N_usd']}, N/R {row['predicted_N_R']}, "
              f"N0/R {row['predicted_N0_R']}; vs. Claude idle compaction N/R "
              f"{row['N_over_R_idle_compacted'] or 'n/a (<200K)'}")

    c = BACKTEST[0]
    ctrl = {"cell": "d5_w9 @123K, 30 min break (cache still warm: control)",
            **{k: round(v, 3) for k, v in warm_resume(c["ctx"], c["calls"], c["growth"], c["out"]).items()},
            "expectation": "N/R > 1: resetting while the cache is warm costs more than resuming."}
    res["cells"].append(ctrl)
    print(f"  {ctrl['cell']}: N/R {ctrl['N_over_R_warm']} (expect > 1)")

    curve = []
    for ctx in (60_000, 90_000, 125_000):
        p = resume_after_break(MODEL, ctx, 15, 2000, 2000, WINDOW)
        curve.append({"ctx": ctx, "predicted_N_R": round(p["N_over_R"], 3)})
    res["cells"].append({
        "cell": "spec-driven tasks (EvoCode document-driven: d10_w12, d3_w9, d11_w9, d10_w10), 62 min",
        "cost_curve_generic_15_calls": curve,
        "quality_hypothesis": "Requirements live in repo spec files, so N0 (no note) should NOT collapse: "
                              "N0 rounds passed after the break >= R minus 1, unlike 0/9 and 0/6 on the exploratory "
                              "tasks. If N0 still collapses, the note matters for spec-driven coding too.",
        "quality_guard_N": "N rounds passed after the break >= R minus 1, and case score >= R minus 0.01.",
    })
    print("  spec-driven: N/R by context at break (generic shape):", curve)
    with open(a.json, "w") as f:
        json.dump(res, f, indent=1)
    print(f"\nWritten to {a.json}")


if __name__ == "__main__":
    main()
