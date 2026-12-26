"""What coming back after an expired cache costs: resume vs note + new session.

Splits each arm's cost after the break (from its own break round) into
  work            = what the rest of the task costs anyway
  cost of coming back:
    R (resume)    = the cache re-write of the first call after the break, priced as write minus read
                    (write $4.00 - read $0.10 per MTok, Sonnet 5.5, 1-hour cache)
    N (note)      = N's cost after the break (checkpoint included) minus R's work
so  R after break = work + R comeback,  N after break = work + N comeback.

Writes benchmarks/results/comeback_cost.json, docs/charts/comeback_cost.{png,svg} and saving_vs_work.{png,svg}.
The split assumes R and N do the same work after the break; cells where the arms broke at different rounds
(or very different contexts) are flagged and drawn hollow.

  python benchmarks/analysis/plot_comeback_cost.py [--runs DIR]   # needs the run logs (release bench-target2-v1)
  python benchmarks/analysis/plot_comeback_cost.py --from-json     # re-plot from the saved JSON only
"""
import argparse
import json
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
RESULTS = ROOT / "benchmarks" / "results"
CHARTS = ROOT / "docs" / "charts"
sys.path.insert(0, str(HERE))
from audit_target2 import PRICES, load  # noqa: E402

WRITE_MINUS_READ = (4.00 - 0.10) / 1e6

# palette: dataviz reference slots 1-2 (validated), text and grid inks
BLUE, ORANGE = "#257de0", "#f47230"
TEXT, TEXT2, GRID = "#191919", "#666666", "#e6e6e6"


def split(cell: dict, runs: Path) -> dict:
    p = PRICES["sonnet"]
    R = load(str(runs / cell["arms"]["R"]["job"]), p)
    N = load(str(runs / cell["arms"]["N"]["job"]), p)
    kR, kN = R["brk"]["round"], N["brk"]["round"]
    r_post = sorted((c for c in R["calls"].values() if c["round"] >= kR), key=lambda c: c["t"])
    n_post = [c for c in N["calls"].values() if c["round"] >= kN]
    rewrite = r_post[0]["usage"].get("cache_creation_input_tokens", 0)
    r_cost = sum(c["cost"] for c in r_post)
    r_back = rewrite * WRITE_MINUS_READ
    work = r_cost - r_back
    n_cost = sum(c["cost"] for c in n_post)
    return {
        "cell": cell["cell"],
        "ctx_R": R["brk"]["context"], "ctx_N": N["brk"]["context"],
        "break_round_R": kR, "break_round_N": kN,
        "comparable": kR == kN and abs(R["brk"]["context"] - N["brk"]["context"]) < 15000,
        "R_after_break": round(r_cost, 4), "N_after_break": round(n_cost, 4),
        "work": round(work, 4), "R_comeback": round(r_back, 4), "N_comeback": round(n_cost - work, 4),
        "R_rewrite_tokens": rewrite,
    }


def plot(rows: list[dict]):
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt

    plt.rcParams.update({"font.size": 10, "axes.edgecolor": TEXT2, "axes.labelcolor": TEXT,
                         "xtick.color": TEXT2, "ytick.color": TEXT2, "font.family": "DejaVu Sans"})
    fig, ax = plt.subplots(figsize=(7.2, 4.4), dpi=160)
    ax.grid(axis="y", color=GRID, linewidth=0.8)
    ax.set_axisbelow(True)
    for s in ("top", "right"):
        ax.spines[s].set_visible(False)

    xs = [r["ctx_R"] / 1000 for r in rows]
    xmax = max(xs) * 1.08
    ax.plot([0, xmax], [0, xmax * 1000 * WRITE_MINUS_READ], color=BLUE, linewidth=2, zorder=2)
    for r in rows:
        x = r["ctx_R"] / 1000
        hollow = not r["comparable"]
        ax.scatter([x], [r["R_comeback"]], s=46, zorder=3, color="white" if hollow else BLUE,
                   edgecolor=BLUE, linewidth=1.8)
        ax.scatter([x], [r["N_comeback"]], s=46, zorder=3, color="white" if hollow else ORANGE,
                   edgecolor=ORANGE, linewidth=1.8)
    nb = sorted(r["N_comeback"] for r in rows)
    med = nb[len(nb) // 2]
    ax.axhline(med, color=ORANGE, linewidth=2, linestyle=(0, (4, 3)), zorder=1)

    ytop = max(r["R_comeback"] for r in rows) * 1.25
    ax.text(xmax * 0.03, ytop * 0.93, "Resume: re-writes the whole cache,\n~$0.39 per 100K tokens of context",
            color=TEXT, ha="left", va="top", fontsize=9)
    ax.text(xmax * 0.03, med + 0.025, f"Note + new session: about flat (median ${med:.2f})", color=TEXT,
            ha="left", va="bottom", fontsize=9)
    be = med / WRITE_MINUS_READ / 1000
    ax.text(xmax * 0.03, ytop * 0.80, f"(the lines cross at ~{be:.0f}K: below that, the note doesn't pay)",
            color=TEXT2, ha="left", va="top", fontsize=8)
    ax.set_xlim(0, xmax)
    ax.set_ylim(0, ytop)
    ax.set_xlabel("Context size when you come back (thousand tokens)")
    ax.set_ylabel("Cost of coming back (US$)")
    ax.yaxis.set_major_formatter(matplotlib.ticker.FuncFormatter(lambda v, _: f"${v:.2f}"))
    fig.suptitle("Coming back after the cache expired: what it costs", x=0.02, ha="left", fontsize=12,
                 color=TEXT, fontweight="bold")
    ax.set_title("Claude Code + Sonnet 5.5, EvoCode-Bench, real 62-min break. Each point is one run;\n"
                 "hollow = the two arms paused at different points, so that pair is approximate.",
                 loc="left", fontsize=8, color=TEXT2)
    fig.tight_layout()
    CHARTS.mkdir(parents=True, exist_ok=True)
    for ext in ("png", "svg"):
        fig.savefig(CHARTS / f"comeback_cost.{ext}", facecolor="white")
    print(f"wrote {CHARTS / 'comeback_cost.png'} (+ .svg)")
    plot_saving(rows, med)


def plot_saving(rows: list[dict], n_back: float):
    """Saving vs work left after the break: curves from the two measured costs of coming back, points = runs."""
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt

    ramp = {100: "#6aabf1", 200: "#257de0", 300: "#1757ac"}  # blue ramp steps 300/450/600 (ordinal)
    fig, ax = plt.subplots(figsize=(7.2, 4.4), dpi=160)
    ax.grid(axis="y", color=GRID, linewidth=0.8)
    ax.set_axisbelow(True)
    for sp in ("top", "right"):
        ax.spines[sp].set_visible(False)
    xs = [i / 100 for i in range(0, 301)]
    for k, col in ramp.items():
        rb = k * 1000 * WRITE_MINUS_READ
        ys = [max(0.0, (rb - n_back) / (w + rb)) * 100 for w in xs]
        ax.plot(xs, ys, color=col, linewidth=2, zorder=2)
        ax.text(3.02, ys[-1], f"{k}K", color=TEXT, va="center", fontsize=9)
    for r in rows:
        y = (1 - r["N_after_break"] / r["R_after_break"]) * 100
        hollow = not r["comparable"]
        ax.scatter([r["work"]], [y], s=40, zorder=3, color="white" if hollow else TEXT, edgecolor=TEXT, linewidth=1.5)
        ax.annotate(f"{r['ctx_R'] // 1000}K", (r["work"], y), xytext=(6, 4), textcoords="offset points",
                    fontsize=8, color=TEXT2)
    ax.set_xlim(0, 3.25)
    ax.set_ylim(0, 100)
    ax.set_xlabel("Work left after the break (US$ it costs either way)")
    ax.set_ylabel("Saving vs resume (% of cost after the break)")
    ax.yaxis.set_major_formatter(matplotlib.ticker.FuncFormatter(lambda v, _: f"{v:.0f}%"))
    ax.xaxis.set_major_formatter(matplotlib.ticker.FuncFormatter(lambda v, _: f"${v:.1f}"))
    fig.suptitle("How much the note saves depends on size and on what's left to do", x=0.02, ha="left",
                 fontsize=12, color=TEXT, fontweight="bold")
    ax.set_title(f"Lines: context size at the break, from the measured costs of coming back (resume \\$0.39/100K, "
                 f"note \\${n_back:.2f}).\nDots: measured runs (hollow = arms paused at different points). "
                 "Inside the 1-hour cache lifetime, don't reset.", loc="left", fontsize=8, color=TEXT2)
    fig.tight_layout()
    for ext in ("png", "svg"):
        fig.savefig(CHARTS / f"saving_vs_work.{ext}", facecolor="white")
    print(f"wrote {CHARTS / 'saving_vs_work.png'} (+ .svg)")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--runs", default=str(ROOT / "benchmarks" / "datasets" / "evocode-runs"))
    ap.add_argument("--from-json", action="store_true")
    a = ap.parse_args()
    out = RESULTS / "comeback_cost.json"
    if a.from_json:
        rows = json.loads(out.read_text(encoding="utf-8"))["cells"]
    else:
        cells = [json.loads(ln) for ln in (RESULTS / "tier2_target2_claude.jsonl").read_text(encoding="utf-8").splitlines()
                 if ln.strip()]
        rows = [split(c, Path(a.runs)) for c in cells if not c.get("warm_control")]
        out.write_text(json.dumps({"method": __doc__.split("\n\n")[1], "cells": rows}, indent=1) + "\n",
                       encoding="utf-8", newline="\n")
        for r in rows:
            print(f"{r['cell']:18} ctx {r['ctx_R'] // 1000}K  R back ${r['R_comeback']:.3f}  N back ${r['N_comeback']:.3f}"
                  f"  work ${r['work']:.3f}  {'ok' if r['comparable'] else 'NOT comparable'}")
    plot(rows)


if __name__ == "__main__":
    main()
