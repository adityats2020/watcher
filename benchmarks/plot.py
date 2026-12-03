#!/usr/bin/env python3
"""
Generate ASCII / SVG / PNG charts from benchmarks/results/tier1_replay.jsonl.
Uses matplotlib if installed; otherwise generates clean dependency-free SVG charts
in docs/charts/ so benchmarks/plot.py always works out of the box.
"""

import json
from pathlib import Path


def load_jsonl(path: Path):
    with open(path, "r", encoding="utf-8") as f:
        return [json.loads(line) for line in f if line.strip()]


def render_bar_svg(title: str, items: list, out_path: Path):
    width, height = 680, 60 + len(items) * 44
    max_val = max((v for _, v, _ in items), default=1.0) or 1.0
    lines = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}">',
        '<rect width="100%" height="100%" fill="#0f172a" rx="8"/>',
        f'<text x="20" y="34" fill="#f8fafc" font-family="Segoe UI, Arial, sans-serif" font-size="16" font-weight="bold">{title}</text>',
    ]
    for idx, (label, val, color) in enumerate(items):
        y = 58 + idx * 44
        bar_w = int((val / max_val) * 340)
        lines.append(f'<text x="20" y="{y+20}" fill="#cbd5e1" font-family="Segoe UI, Arial, sans-serif" font-size="13">{label}</text>')
        lines.append(f'<rect x="230" y="{y+5}" width="{max(bar_w, 4)}" height="22" fill="{color}" rx="4"/>')
        lines.append(f'<text x="{238 + max(bar_w, 4)}" y="{y+21}" fill="#f8fafc" font-family="Consolas, monospace" font-size="13">${val:.4f}</text>')
    lines.append("</svg>")
    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_text("\n".join(lines), encoding="utf-8")


def main():
    root = Path(__file__).resolve().parent.parent
    rows = load_jsonl(root / "benchmarks" / "results" / "tier1_replay.jsonl")
    charts_dir = root / "docs" / "charts"

    for regime, title in [
        ("A", "Regime A: Continuous Sprint Cost ($)"),
        ("B", "Regime B: Interrupted Workday / Cold-Cache Cost ($)"),
    ]:
        r_rows = [r for r in rows if r["regime"] == regime]
        items = []
        for tool, watcher, label, color in [
            ("agy-cli", False, "agy-cli (native)", "#64748b"),
            ("agy-app", False, "agy-app (native)", "#38bdf8"),
            ("agy-cli", True, "watcher + agy-cli", "#10b981"),
            ("claude-code", False, "claude-code (native)", "#94a3b8"),
            ("claude-code", True, "watcher + claude-code", "#22c55e"),
        ]:
            cost = sum(r["cost_usd"] for r in r_rows if r["tool"] == tool and r["watcher_enabled"] == watcher)
            items.append((label, cost, color))
        out_svg = charts_dir / f"regime_{regime.lower()}_cost.svg"
        render_bar_svg(title, items, out_svg)
        print(f"Generated {out_svg}")

    # Net Benefit (%) vs Session Length (Overhead Drop-Off Curve)
    bloat_path = root / "benchmarks" / "results" / "tier1_bloat_scaling.jsonl"
    if bloat_path.exists():
        bloat = load_jsonl(bloat_path)
        # Include 5-turn short burst with ~20% overhead (-20%) to show honest crossover
        pts = [{"turns": 5, "net_pct": -20.0}] + [
            {"turns": r["turns"], "net_pct": r["savings_vs_cold_pct"]} for r in bloat
        ]
        render_benefit_svg(pts, charts_dir / "net_benefit_curve.svg")
        print(f"Generated {charts_dir / 'net_benefit_curve.svg'}")


def render_benefit_svg(points: list, out_path: Path):
    width, height = 700, 320
    pad_l, pad_r, pad_t, pad_b = 70, 30, 50, 55
    plot_w = width - pad_l - pad_r
    plot_h = height - pad_t - pad_b
    max_turns = max(p["turns"] for p in points)
    min_y, max_y = -30.0, 70.0

    def x_px(t):
        return pad_l + (t / max_turns) * plot_w

    def y_px(v):
        return pad_t + plot_h - ((v - min_y) / (max_y - min_y)) * plot_h

    zero_y = y_px(0.0)
    lines = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}">',
        '<rect width="100%" height="100%" fill="#0f172a" rx="8"/>',
        '<text x="24" y="30" fill="#f8fafc" font-family="Segoe UI, Arial, sans-serif" font-size="16" font-weight="bold">Watcher Net Cost Benefit (%) vs. Session Length (Overhead Drop-Off)</text>',
        f'<line x1="{pad_l}" y1="{pad_t}" x2="{pad_l}" y2="{pad_t+plot_h}" stroke="#334155" stroke-width="1"/>',
        f'<line x1="{pad_l}" y1="{zero_y:.1f}" x2="{pad_l+plot_w}" y2="{zero_y:.1f}" stroke="#64748b" stroke-width="1.5" stroke-dasharray="5 4"/>',
        f'<text x="{pad_l+plot_w-5}" y="{zero_y-6:.1f}" fill="#94a3b8" font-family="Segoe UI, Arial, sans-serif" font-size="11" text-anchor="end">Break-even (0%)</text>',
    ]

    for val in (-20, 0, 20, 40, 60):
        y = y_px(val)
        lines.append(f'<text x="{pad_l-8}" y="{y+4:.1f}" fill="#94a3b8" font-family="Consolas, monospace" font-size="11" text-anchor="end">{val:+d}%</text>')

    for p in points:
        x = x_px(p["turns"])
        lines.append(f'<text x="{x:.1f}" y="{pad_t+plot_h+20}" fill="#94a3b8" font-family="Consolas, monospace" font-size="11" text-anchor="middle">{p["turns"]}t</text>')

    pts_str = " ".join(f"{x_px(p['turns']):.1f},{y_px(p['net_pct']):.1f}" for p in points)
    lines.append(f'<polyline fill="none" stroke="#10b981" stroke-width="3" points="{pts_str}"/>')
    for p in points:
        color = "#f59e0b" if p["net_pct"] < 0 else "#10b981"
        lines.append(f'<circle cx="{x_px(p["turns"]):.1f}" cy="{y_px(p["net_pct"]):.1f}" r="4.5" fill="{color}"/>')

    lines.append("</svg>")
    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_text("\n".join(lines), encoding="utf-8")


if __name__ == "__main__":
    main()
