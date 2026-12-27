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
        "repeated": "fork@" in cell["cell"],  # fork design: shared run, identical break point, N repeated x3
    }


def fork_groups(rows):
    """Fork-design rows grouped by break context: one R, several N repeats."""
    g = {}
    for r in rows:
        if r.get("repeated"):
            g.setdefault(r["ctx_R"], []).append(r)
    return [{"ctx": k, "R": v[0]["R_comeback"], "N": [x["N_comeback"] for x in v],
             "R_after": v[0]["R_after_break"], "N_after": [x["N_after_break"] for x in v], "work": v[0]["work"]}
            for k, v in sorted(g.items())]


def note_level(rows):
    groups = fork_groups(rows)
    vals = [n for g in groups for n in g["N"]] or sorted(r["N_comeback"] for r in rows)
    return sum(vals) / len(vals), min(vals), max(vals)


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
    for r in rows:  # earlier single runs: small, light
        if r.get("repeated"):
            continue
        x = r["ctx_R"] / 1000
        hollow = not r["comparable"]
        for y, c in ((r["R_comeback"], BLUE), (r["N_comeback"], ORANGE)):
            ax.scatter([x], [y], s=22, zorder=3, color="white" if hollow else c, edgecolor=c, linewidth=1.2, alpha=0.55)
    for g in fork_groups(rows):  # repeated design: big points, N mean with min-max bar
        x = g["ctx"] / 1000
        m = sum(g["N"]) / len(g["N"])
        ax.scatter([x], [g["R"]], s=70, zorder=4, color=BLUE, edgecolor="white", linewidth=2)
        ax.errorbar([x], [m], yerr=[[m - min(g["N"])], [max(g["N"]) - m]], fmt="none", ecolor=ORANGE,
                    elinewidth=2, capsize=5, zorder=3)
        ax.scatter([x], [m], s=70, zorder=4, color=ORANGE, edgecolor="white", linewidth=2)
        ax.annotate(f"saves {(g['R'] - m) / g['R'] * 100:.0f}%", (x, (g["R"] + m) / 2), xytext=(8, 0),
                    textcoords="offset points", fontsize=8, color=TEXT2, va="center")
    med, lo, hi = note_level(rows)
    ax.axhline(med, color=ORANGE, linewidth=2, linestyle=(0, (4, 3)), zorder=1)

    ytop = max(r["R_comeback"] for r in rows) * 1.25
    ax.text(xmax * 0.03, ytop * 0.93, "Resume: re-writes the whole cache,\n~$0.39 per 100K tokens of context",
            color=TEXT, ha="left", va="top", fontsize=9)
    ax.text(xmax * 0.03, med + 0.025, f"Note + new session: about flat (~\\${med:.2f}; runs \\${lo:.2f}-{hi:.2f})", color=TEXT,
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
    ax.set_title("Claude Code + Sonnet 5.5, EvoCode-Bench, real 62-min break. Big points: one shared run, both arms paused\n"
                 "at the same point, note repeated 3x (bar = range). Small: earlier single runs (hollow = approximate).",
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
        if r.get("repeated"):
            continue
        y = (1 - r["N_after_break"] / r["R_after_break"]) * 100
        hollow = not r["comparable"]
        ax.scatter([r["work"]], [y], s=24, zorder=3, color="white" if hollow else TEXT, edgecolor=TEXT, linewidth=1.2,
                   alpha=0.55)
        ax.annotate(f"{r['ctx_R'] // 1000}K", (r["work"], y), xytext=(6, 4), textcoords="offset points",
                    fontsize=7, color=TEXT2)
    for g in fork_groups(rows):
        ys = [(1 - n / g["R_after"]) * 100 for n in g["N_after"]]
        m = sum(ys) / len(ys)
        ax.errorbar([g["work"]], [m], yerr=[[m - min(ys)], [max(ys) - m]], fmt="none", ecolor=TEXT, elinewidth=1.6,
                    capsize=4, zorder=3)
        ax.scatter([g["work"]], [m], s=60, zorder=4, color=TEXT, edgecolor="white", linewidth=1.5)
        ax.annotate(f"{g['ctx'] // 1000}K (x3)", (g["work"], m), xytext=(7, 4), textcoords="offset points",
                    fontsize=8, color=TEXT)
    ax.set_xlim(0, 3.25)
    ax.set_ylim(0, 100)
    ax.set_xlabel("Work left after the break (US$ it costs either way)")
    ax.set_ylabel("Saving vs resume (% of cost after the break)")
    ax.yaxis.set_major_formatter(matplotlib.ticker.FuncFormatter(lambda v, _: f"{v:.0f}%"))
    ax.xaxis.set_major_formatter(matplotlib.ticker.FuncFormatter(lambda v, _: f"${v:.1f}"))
    fig.suptitle("How much the note saves depends on size and on what's left to do", x=0.02, ha="left",
                 fontsize=12, color=TEXT, fontweight="bold")
    ax.set_title(f"Lines: context size at the break, from the measured costs of coming back (resume \\$0.39/100K, "
                 f"note \\${n_back:.2f}).\nBig dots: repeated runs (bar = range of 3); small: single runs. "
                 "Inside the 1-hour cache lifetime, don't reset.", loc="left", fontsize=8, color=TEXT2)
    fig.tight_layout()
    for ext in ("png", "svg"):
        fig.savefig(CHARTS / f"saving_vs_work.{ext}", facecolor="white")
    print(f"wrote {CHARTS / 'saving_vs_work.png'} (+ .svg)")


def plot_simple(rows: list[dict]):
    """The headline in one picture: two sizes, two bars each, numbers on the bars."""
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt

    groups = fork_groups(rows)
    if not groups:
        return
    fig, ax = plt.subplots(figsize=(7.2, 4.4), dpi=160)
    ax.grid(axis="y", color=GRID, linewidth=0.8)
    ax.set_axisbelow(True)
    for sp in ("top", "right", "left"):
        ax.spines[sp].set_visible(False)
    w = 0.36
    for i, g in enumerate(groups):
        m = sum(g["N"]) / len(g["N"])
        ax.bar(i - w / 2 - 0.01, g["R"], w, color=BLUE, label="Resume the old session" if i == 0 else None)
        ax.bar(i + w / 2 + 0.01, m, w, color=ORANGE, label="Note, then a new session" if i == 0 else None)
        ax.text(i - w / 2 - 0.01, g["R"] + 0.02, f"\\${g['R']:.2f}", ha="center", va="bottom", fontsize=11,
                color=TEXT, fontweight="bold")
        ax.text(i + w / 2 + 0.01, m + 0.02, f"\\${m:.2f}", ha="center", va="bottom", fontsize=11, color=TEXT,
                fontweight="bold")
        ax.text(i + w / 2 + 0.01, m / 2, f"3 runs:\n\\${min(g['N']):.2f}-{max(g['N']):.2f}", ha="center",
                va="center", fontsize=8, color="white")
        ax.text(i, max(g["R"], m) + 0.13, f"{(g['R'] - m) / g['R'] * 100:.0f}% less with the note", ha="center",
                fontsize=10, color=TEXT)
    ax.set_xticks(range(len(groups)))
    ax.set_xticklabels([f"Session of {g['ctx'] // 1000}K tokens" for g in groups], fontsize=10, color=TEXT)
    ax.tick_params(axis="x", length=0)
    ax.set_ylim(0, max(g["R"] for g in groups) * 1.3)
    ax.yaxis.set_major_formatter(matplotlib.ticker.FuncFormatter(lambda v, _: f"${v:.2f}"))
    ax.set_ylabel("Cost to pick up where you left off")
    ax.legend(loc="upper left", frameon=False, fontsize=9)
    fig.suptitle("Coming back to a coding session after an hour", x=0.02, ha="left", fontsize=12, color=TEXT,
                 fontweight="bold")
    ax.set_title("Claude Code + Sonnet 5.5. Same session, same stopping point; the work itself (same for both) is "
                 "left out.\nBoth passed the same tests afterwards.", loc="left", fontsize=8, color=TEXT2)
    fig.tight_layout()
    for ext in ("png", "svg"):
        fig.savefig(CHARTS / f"comeback_simple.{ext}", facecolor="white")
    print(f"wrote {CHARTS / 'comeback_simple.png'} (+ .svg)")


def plot_headline(rows: list[dict]):
    """Headline plot: cost of coming back vs session size, every run as a dot, no error bars."""
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt

    fig, ax = plt.subplots(figsize=(7.6, 4.8), dpi=160)
    ax.grid(color=GRID, linewidth=0.8)
    ax.set_axisbelow(True)
    for sp in ("top", "right"):
        ax.spines[sp].set_visible(False)
    xmax = 320
    med, lo, hi = note_level(rows)
    be = med / WRITE_MINUS_READ / 1000
    xs = [0, xmax]
    # saving region between the two lines, right of the crossing
    ax.fill_between([be, xmax], [med, med], [be * 1000 * WRITE_MINUS_READ, xmax * 1000 * WRITE_MINUS_READ],
                    color=ORANGE, alpha=0.10, linewidth=0, zorder=1)
    ax.plot(xs, [x * 1000 * WRITE_MINUS_READ for x in xs], color=BLUE, linewidth=2.2, zorder=2)
    ax.plot(xs, [med, med], color=ORANGE, linewidth=2.2, linestyle=(0, (5, 3)), zorder=2)
    # one dot per run; resume once per distinct pause point
    seen = set()
    for r in rows:
        x = r["ctx_R"] / 1000
        if r["ctx_R"] not in seen:
            seen.add(r["ctx_R"])
            ax.scatter([x], [r["R_comeback"]], s=42, color=BLUE, edgecolor="white", linewidth=1.5, zorder=4)
        if r.get("repeated"):
            ax.scatter([x], [r["N_comeback"]], s=48, color=ORANGE, edgecolor="white", linewidth=1.5, zorder=4)
        else:
            ax.scatter([x], [r["N_comeback"]], s=38, color="white", edgecolor=ORANGE, linewidth=1.6, zorder=4)
    from matplotlib.lines import Line2D
    ax.legend(handles=[
        Line2D([], [], marker="o", ls="", color=BLUE, markeredgecolor="white", markersize=7, label="Resume, measured"),
        Line2D([], [], marker="o", ls="", color=ORANGE, markeredgecolor="white", markersize=7,
               label="Note, repeated runs (same stopping point as resume)"),
        Line2D([], [], marker="o", ls="", color="white", markeredgecolor=ORANGE, markeredgewidth=1.6, markersize=6,
               label="Note, earlier single runs (less reliable)")],
        loc="upper left", bbox_to_anchor=(0.0, 0.86), frameon=False, fontsize=8)
    ax.axvline(be, color=TEXT2, linewidth=1, linestyle=":", zorder=1)
    ax.text(be - 3, 1.36, f"break-even ~{be:.0f}K tokens", fontsize=8.5, color=TEXT2, va="top", ha="right")
    ax.text(300, 300 * 1000 * WRITE_MINUS_READ + 0.06, "Resume", color=BLUE, fontsize=11, fontweight="bold",
            ha="right")
    ax.text(318, med + 0.05, "Note + new session", color=ORANGE, fontsize=11, fontweight="bold", ha="right")
    ax.text(250, 0.62, "money saved\nby the note", color=TEXT2, fontsize=9, ha="center", va="center")
    ax.set_xlim(0, xmax)
    ax.set_ylim(0, 1.4)
    ax.set_xlabel("Session size when you come back (thousand tokens)")
    ax.set_ylabel("Cost to pick up where you left off")
    ax.yaxis.set_major_formatter(matplotlib.ticker.FuncFormatter(lambda v, _: f"${v:.2f}"))
    fig.suptitle("Coming back to a coding session after an hour: resume vs note", x=0.02, ha="left", fontsize=12,
                 color=TEXT, fontweight="bold")
    n = len(rows)
    ax.set_title("Claude Code + Sonnet 5.5, real 62-minute break. Each dot is one run. Lines: resume = cache price x session "
                 "size;\nnote = average of the 6 repeated runs "
                 f"(\\${med:.2f}). The coding work after you return costs the same either way and is left out.",
                 loc="left", fontsize=7.5, color=TEXT2)
    fig.tight_layout()
    for ext in ("png", "svg"):
        fig.savefig(CHARTS / f"comeback_headline.{ext}", facecolor="white")
    print(f"wrote {CHARTS / 'comeback_headline.png'} (+ .svg)")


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
    plot_simple(rows)
    plot_headline(rows)


if __name__ == "__main__":
    main()
