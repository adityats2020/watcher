# Benchmarks

The published study is [`docs/BENCHMARK_REPORT.md`](../docs/BENCHMARK_REPORT.md): after the prompt cache
expires, is it cheaper to `--resume` a long session or to start a new one from a checkpoint note, and does
quality hold? It runs [EvoCode-Bench](https://arxiv.org/abs/2605.24110) unmodified under Harbor, on a Claude
subscription (no API key).

## Files used by the report

| File | What it does |
| :--- | :--- |
| `live/run_evocode.sh` | Runs one arm of one EvoCode task. Arms `resume_break` (R), `newsession_note` (N), `newsession_nonote` (N0); `BREAK_AT` and `BREAK_SECONDS` set the break. |
| `live/harbor_agent/watcher_agent.py` | Harbor agent classes for every arm: stock Claude Code plus the break logic and, for N, Watcher. |
| `live/harbor_agent/bin/watcher` | Linux Watcher binary used inside the containers (gitignored; build with `GOOS=linux GOARCH=amd64 go build -o benchmarks/live/harbor_agent/bin/watcher ./cmd/watcher`). The runs used sha256 `ff64b696…`; that exact binary is in the GitHub release `v0.2.0`. |
| `live/keep_awake.ps1` | Stops Windows from idle-sleeping during the real 62-minute break. It cannot stop a lid close. |
| `analysis/audit_target2.py` | Independent audit: prices every call from its tokens, checks the break, the cache expiry (or `--warm`) and the new sessions, and writes the result rows. |
| `analysis/package_runs.py` | Builds the trimmed run-log archives for the release and checks (`--verify`) that the audit gives the same output on them. |
| `analysis/evocode_summary.py` | Per-round score, case score, context size and cost of one job. |
| `analysis/predict_costs.py` | Cost model (Sonnet 5.5 prices, cache rules). |
| `analysis/predict_target2_cells.py` | Per-cell predictions and back-tests. |
| `analysis/plot_test_parameters.py` | The test-parameter chart in the report (`docs/charts/test_parameters.*`). |
| `analysis/swechat_distribution.py` | Session-shape percentiles from the public SWE-chat dataset; input to `predict_costs.py`. |
| `results/tier2_target2_claude.jsonl` | Audited result rows, one per cell. |
| `results/predictions_target2_cells.json` | Predictions, pass rules and outcomes (which ones were committed before their run: report §2). |
| `results/swechat_distribution.json` | Output of `swechat_distribution.py`. |

Datasets and run outputs live under `benchmarks/datasets/` (gitignored). Trimmed run logs and the binary are in the
GitHub release `v0.2.0` (`watcher-v0.2.0-benchmark-data.zip`). The report's §6 has the commands.

## Exploratory files (not part of the claim)

Earlier tests, kept for transparency and listed with their limits in the report's §7: `live/run_go_sprint.py`,
`live/run_short_burst_go.py`, `live/run_longmemeval_s.py`, `live/run_compact_bench.py`, `live/run_conpact.py`,
`live/run_swebench_long.py`, `live/run_target2_agy.py`, `replay/`, and the matching `results/tier1_*` and
`results/tier2_*` files. `generate_report.py` builds `docs/BENCHMARK_REPORT_legacy.md` from them and never
touches the hand-written report.
