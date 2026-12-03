#!/usr/bin/env python3
"""
Token Bloat Scaling Curve ($0 Simulation + Real Local Transcript Anchors).

Demonstrates why cumulative session cost grows quadratically O(T^2) as context
bloats over 10..200 turns, and how Watcher's milestone/cliff resets flatten
cumulative spend to linear O(T) growth.

Outputs:
  - benchmarks/results/tier1_bloat_scaling.jsonl
  - docs/charts/token_bloat_scaling.svg
"""

import json
from pathlib import Path

from simulate import MODELS, simulate_trajectory


def make_synthetic_horizon(n_turns: int, delta: int = 4000, out: int = 500):
    return {
        "id": f"horizon-{n_turns}t",
        "source": "bloat-scaling-curve",
        "horizon": "long",
        "turns": [{"delta_tokens": 14000 if i == 0 else delta, "output_tokens": out} for i in range(n_turns)],
    }


def render_scaling_svg(points: list, out_path: Path):
    width, height = 700, 340
    pad_l, pad_r, pad_t, pad_b = 70, 30, 50, 55
    plot_w = width - pad_l - pad_r
    plot_h = height - pad_t - pad_b

    max_turns = max(p["turns"] for p in points)
    max_cost = max(p["native_cold"] for p in points) or 1.0

    def x_px(t):
        return pad_l + (t / max_turns) * plot_w

    def y_px(c):
        return pad_t + plot_h - (c / max_cost) * plot_h

    lines = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}">',
        '<rect width="100%" height="100%" fill="#0f172a" rx="8"/>',
        '<text x="24" y="30" fill="#f8fafc" font-family="Segoe UI, Arial, sans-serif" font-size="16" font-weight="bold">Cumulative Cost vs. Session Length (O(T^2) Bloat vs. Watcher O(T) Reset)</text>',
        f'<line x1="{pad_l}" y1="{pad_t}" x2="{pad_l}" y2="{pad_t+plot_h}" stroke="#334155" stroke-width="1"/>',
        f'<line x1="{pad_l}" y1="{pad_t+plot_h}" x2="{pad_l+plot_w}" y2="{pad_t+plot_h}" stroke="#334155" stroke-width="1"/>',
    ]

    for p in points:
        x = x_px(p["turns"])
        lines.append(f'<text x="{x:.1f}" y="{pad_t+plot_h+20}" fill="#94a3b8" font-family="Consolas, monospace" font-size="11" text-anchor="middle">{p["turns"]}t</text>')

    for frac in (0.25, 0.5, 0.75, 1.0):
        val = max_cost * frac
        y = y_px(val)
        lines.append(f'<line x1="{pad_l}" y1="{y:.1f}" x2="{pad_l+plot_w}" y2="{y:.1f}" stroke="#1e293b" stroke-dasharray="4 4"/>')
        lines.append(f'<text x="{pad_l-8}" y="{y+4:.1f}" fill="#94a3b8" font-family="Consolas, monospace" font-size="11" text-anchor="end">${val:.2f}</text>')

    series = [
        ("native_cold", "Native Cold-Cache Bloat (O(T^2))", "#ef4444"),
        ("native_warm", "Native Warm + Auto-Compact", "#38bdf8"),
        ("watcher", "Watcher + agy (O(T) Reset)", "#10b981"),
    ]
    for key, label, color in series:
        pts_str = " ".join(f"{x_px(p['turns']):.1f},{y_px(p[key]):.1f}" for p in points)
        lines.append(f'<polyline fill="none" stroke="{color}" stroke-width="3" points="{pts_str}"/>')
        for p in points:
            lines.append(f'<circle cx="{x_px(p["turns"]):.1f}" cy="{y_px(p[key]):.1f}" r="4" fill="{color}"/>')

    # Legend
    lx = pad_l + 15
    for idx, (_, label, color) in enumerate(series):
        ly = pad_t + 14 + idx * 18
        lines.append(f'<rect x="{lx}" y="{ly-9}" width="12" height="12" fill="{color}" rx="2"/>')
        lines.append(f'<text x="{lx+18}" y="{ly+1}" fill="#e2e8f0" font-family="Segoe UI, Arial, sans-serif" font-size="12">{label}</text>')

    lines.append("</svg>")
    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_text("\n".join(lines), encoding="utf-8")


def main():
    root = Path(__file__).resolve().parent.parent.parent
    horizons = [10, 20, 40, 80, 120, 200]
    model = MODELS["agy-cli"]

    rows = []
    for n in horizons:
        traj = make_synthetic_horizon(n)
        warm = simulate_trajectory(traj, model, use_watcher=False, regime="A")
        cold = simulate_trajectory(traj, model, use_watcher=False, regime="B")
        wat = simulate_trajectory(traj, model, use_watcher=True, regime="B")
        rows.append({
            "turns": n,
            "native_warm": round(warm["cost_usd"], 4),
            "native_cold": round(cold["cost_usd"], 4),
            "watcher": round(wat["cost_usd"], 4),
            "savings_vs_cold_pct": round(((cold["cost_usd"] - wat["cost_usd"]) / cold["cost_usd"]) * 100.0, 1),
        })

    out_jsonl = root / "benchmarks" / "results" / "tier1_bloat_scaling.jsonl"
    out_jsonl.parent.mkdir(parents=True, exist_ok=True)
    with open(out_jsonl, "w", encoding="utf-8") as f:
        for r in rows:
            f.write(json.dumps(r) + "\n")

    svg_path = root / "docs" / "charts" / "token_bloat_scaling.svg"
    render_scaling_svg(rows, svg_path)
    print(f"Generated {out_jsonl} and {svg_path}")
    for r in rows:
        print(f"  {r['turns']:3d} turns | warm=${r['native_warm']:.4f} | cold=${r['native_cold']:.4f} | watcher=${r['watcher']:.4f} ({r['savings_vs_cold_pct']:+.1f}% vs cold)")

    # Tokens-per-turn sensitivity sweep across a standard 25-turn SWE-agent issue & 50-turn workday
    sens_rows = []
    for turns in (25, 50):
        for delta in (2000, 4000, 10000, 15000):
            traj = make_synthetic_horizon(turns, delta=delta, out=550)
            warm = simulate_trajectory(traj, model, use_watcher=False, regime="A")
            cold = simulate_trajectory(traj, model, use_watcher=False, regime="B")
            wat_b = simulate_trajectory(traj, model, use_watcher=True, regime="B")
            sens_rows.append({
                "turns": turns,
                "tokens_per_turn": delta,
                "native_warm": round(warm["cost_usd"], 4),
                "native_cold": round(cold["cost_usd"], 4),
                "watcher": round(wat_b["cost_usd"], 4),
                "savings_vs_cold_pct": round(((cold["cost_usd"] - wat_b["cost_usd"]) / cold["cost_usd"]) * 100.0, 1),
            })
    sens_jsonl = root / "benchmarks" / "results" / "tier1_tok_per_turn.jsonl"
    with open(sens_jsonl, "w", encoding="utf-8") as f:
        for r in sens_rows:
            f.write(json.dumps(r) + "\n")
    print(f"Generated {sens_jsonl}")


if __name__ == "__main__":
    main()
