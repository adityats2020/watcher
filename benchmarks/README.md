# Watcher Cost & Quality Benchmark Suite

This directory contains the reproducible **\$0-first** benchmark harness comparing:
- **Antigravity CLI (`agy`) — Native Baseline**
- **Antigravity App (`agy-app`) — Native Baseline**
- **Watcher + Antigravity (`watcher + agy`)**
- **Claude Code (`claude-code`) vs. Watcher + Claude Code** (adapter layer)

## Structure
- `replay/simulate.py`: **Tier 1 (\$0 Deterministic Replay)** across **Regime A (Continuous Sprint)** and **Regime B (Interrupted Workday / Multi-Session)** using real local `transcript.jsonl` files and/or published SWE-bench / Terminal-Bench trajectory logs.
- `live/run_longmemeval.py`: **Tier 2 Track 1 (LongMemEval-S Canary)** measuring multi-session recall accuracy & real token cost via `agy` / `gemini` CLI.
- `live/harbor_agy_agent.py`: **Tier 2 Track 2 (Harbor `BaseAgent` Adapter)** for running `AgyNativeAgent` vs. `AgyWatcherAgent` on Terminal-Bench / SWE-bench Verified in local Docker.
- `live/APP_PROTOCOL.md`: **Tier 2 Track 3** protocol for apples-to-apples **Antigravity App** comparison via `watcher stats --transcript ... --json`.
- `plot.py`: Generates PNG/SVG charts and Markdown tables from `results/*.jsonl`.
- `generate_report.py`: Compiles `results/*.jsonl` into `../docs/BENCHMARK_REPORT.md`.

## Quick Start (\$0 Tier 1 Replay)
```bash
python benchmarks/replay/simulate.py --out benchmarks/results/tier1_replay.jsonl
python benchmarks/generate_report.py
```
