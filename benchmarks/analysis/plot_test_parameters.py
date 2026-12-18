"""Test parameters for the resume-after-cache-expiry benchmark (Target 2), set against published data.

Every published number below is copied from the cited paper; nothing is simulated. Our own points
come from benchmarks/results/tier2_evocode_adr016.jsonl (measured) and predict_costs.py (modeled).

  A. Context size: TraceLab (arXiv 2606.30560) Table 8, per-call prefix tokens, Claude Code and Codex.
  B. Cache survival: Copilot production study (arXiv 2608.00101) Sec. 4.3, median cache hit rate by
     idle gap; TraceLab Table 7, human wait between turns.
  C. Saving: our calibrated model (ADR-019) and measured Target 2 runs (Sonnet 5.5, 62-min break).

Usage: python benchmarks/analysis/plot_test_parameters.py [out_dir]
"""
import sys
from pathlib import Path

import matplotlib
import numpy as np

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402

BLUE, ORANGE = "#257de0", "#f47230"
TEXT, TEXT2, GRID = "#191919", "#666666", "#e6e6e6"

# A. TraceLab Table 8: per-call prefix tokens (K) at P25 / P50 / P90 / P99
PCT = [25, 50, 90, 99]
CLAUDE_CTX = [60, 126, 467, 918]
CODEX_CTX = [67, 116, 202, 231]
TEST_CTX = {"60K": 60, "125K": 125, "250K": 250}  # proposed context at the break

# B. Copilot Sec. 4.3: median cache hit rate by idle gap (minutes)
HIT_GAP = [1, 5, 10]
HIT_RATE = [95, 70, 5]  # ">=95%" under 2 min, "~70%" at 5 min, "<5%" beyond 10 min
WAIT = {"P50 1.4m": 1.4, "P90 21m": 20.6, "P99 14h": 13.9 * 60}  # TraceLab human wait
BREAKS = {"control\n30 min": 30, "test\n62 min": 62}  # Claude subscription cache lifetime is 1 h

# C. Saving of note + new session vs resume, after the cache expired
MODEL_CTX, MODEL_SAVE = [60, 90, 150, 250], [7, 16, 29, 42]  # predict_costs.py, ADR-019
MEASURED = [("d5_w9", 120, 37), ("d5_w1", 128, 11)]  # N=1 each
PLANNED = [("d12_w1", 168)]


def style(ax, title):
    ax.set_title(title, loc="left", fontsize=10.5, color=TEXT, pad=10)
    ax.grid(color=GRID, linewidth=0.8)
    ax.set_axisbelow(True)
    for s in ["top", "right"]:
        ax.spines[s].set_visible(False)
    for s in ["left", "bottom"]:
        ax.spines[s].set_color("#bbbbbb")
    ax.tick_params(colors=TEXT2, labelsize=8.5)


def main(out_dir):
    fig, ax = plt.subplots(1, 3, figsize=(16, 5))

    # A. context size
    a = ax[0]
    for ctx, color, name in [(CLAUDE_CTX, BLUE, "Claude Code"), (CODEX_CTX, ORANGE, "Codex")]:
        a.plot(ctx, PCT, color=color, linewidth=2, marker="o", markersize=8,
               markeredgecolor="white", markeredgewidth=2)
        a.annotate(name, (ctx[-2], PCT[-2]), xytext=(-8, 6) if name == "Codex" else (8, -14),
                   textcoords="offset points", ha="right" if name == "Codex" else "left", fontsize=8.5, color=TEXT)
    for label, x in TEST_CTX.items():
        a.axvline(x, color=TEXT2, linestyle="--", linewidth=1)
        a.annotate(f"test {label}", (x, 3), xytext=(3, 0), textcoords="offset points", fontsize=8, color=TEXT2)
    a.axvspan(200, 1000, color="#f2f2f2", zorder=0)
    a.annotate("Claude idle compaction\napplies here (>=200K)", (270, 30), fontsize=8, color=TEXT2)
    a.set(xscale="log", xlim=(40, 1000), ylim=(0, 100), xlabel="Context per call (K tokens, log)",
          ylabel="Percentile of calls")
    a.set_xticks([50, 100, 200, 500, 1000], ["50", "100", "200", "500", "1000"])
    style(a, "A. How big is the context?\nTraceLab, Claude Code and Codex users")

    # B. cache survival
    b = ax[1]
    b.plot(HIT_GAP, HIT_RATE, color=BLUE, linewidth=2, marker="o", markersize=8,
           markeredgecolor="white", markeredgewidth=2)
    for x, y in zip(HIT_GAP, HIT_RATE):
        b.annotate(f"{'≥' if y == 95 else '<' if y == 5 else '~'}{y}%", (x, y), xytext=(6, 4),
                   textcoords="offset points", fontsize=8.5, color=TEXT)
    b.annotate("Copilot median hit rate", (5, 70), xytext=(10, 14), textcoords="offset points",
               fontsize=8.5, color=TEXT)
    for label, x in WAIT.items():
        b.plot([x, x], [0, 8], color=ORANGE, linewidth=2.5, solid_capstyle="round")
        b.annotate(label, (x, 8), xytext=(0, 4), textcoords="offset points", ha="center",
                   fontsize=7.5, color=TEXT2)
    for label, x in BREAKS.items():
        b.axvline(x, color=TEXT2, linestyle="--", linewidth=1)
        left = "control" in label
        b.annotate(label, (x, 100), xytext=(-4 if left else 4, -22), textcoords="offset points",
                   ha="right" if left else "left", fontsize=8, color=TEXT2)
    b.annotate("Claude subscription\ncache: 1 h", (62, 60), xytext=(4, 0), textcoords="offset points",
               fontsize=8, color=TEXT2)
    b.annotate("orange ticks: human wait\nbetween turns (TraceLab)", (1000, 30), ha="right", fontsize=8, color=TEXT2)
    b.set(xscale="log", xlim=(0.5, 1500), ylim=(0, 105), xlabel="Idle gap (minutes, log)",
          ylabel="Prompt tokens served from cache (%)")
    b.set_xticks([1, 5, 10, 60, 600], ["1", "5", "10", "60", "600"])
    style(b, "B. How long does the cache survive?\nCopilot production traces")

    # C. saving
    c = ax[2]
    c.plot(MODEL_CTX, MODEL_SAVE, color=BLUE, linewidth=2, linestyle="--")
    c.annotate("calibrated model", (MODEL_CTX[-1], MODEL_SAVE[-1]), xytext=(-4, 8),
               textcoords="offset points", ha="right", fontsize=8.5, color=TEXT)
    for name, x, y in MEASURED:
        c.plot(x, y, "o", color=ORANGE, markersize=9, markeredgecolor="white", markeredgewidth=2)
        c.annotate(f"{name}: {y}%", (x, y), xytext=(8, -3), textcoords="offset points", fontsize=8.5, color=TEXT)
    for name, x in PLANNED:
        y = float(np.interp(x, MODEL_CTX, MODEL_SAVE))
        c.plot(x, y, "o", markerfacecolor="white", markeredgecolor=ORANGE, markeredgewidth=2, markersize=9)
        c.annotate(f"{name} (next run)", (x, y), xytext=(8, -12), textcoords="offset points", fontsize=8.5,
                   color=TEXT2)
    c.annotate("orange: measured, N=1 each\n(Sonnet 5.5, 62-min break)", (250, 2), ha="right", fontsize=8,
               color=TEXT2)
    c.set(xlim=(40, 270), ylim=(0, 50), xlabel="Context at the break (K tokens)",
          ylabel="Cost saved vs. resume (%)")
    style(c, "C. What does a note + new session save?\nOur runs vs. our model")

    fig.suptitle("Resume after a break: test parameters chosen from published data", x=0.01, ha="left",
                 fontsize=12.5, color=TEXT, fontweight="bold")
    fig.text(0.01, 0.005, "Sources: TraceLab arXiv 2606.30560 (Table 8, Table 7); Copilot arXiv 2608.00101 "
             "(Sec. 4.3); Watcher Target 2 runs (ADR-019). Published values copied, not simulated.",
             fontsize=7.5, color=TEXT2)
    fig.tight_layout(rect=(0, 0.04, 1, 0.95))
    out = Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)
    fig.savefig(out / "test_parameters.png", dpi=150)
    fig.savefig(out / "test_parameters.svg")


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else "docs/charts")
