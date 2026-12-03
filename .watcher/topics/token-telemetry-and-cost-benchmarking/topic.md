---
id: token-telemetry-and-cost-benchmarking
title: Token Telemetry and Cost Benchmarking
status: active
created_at: 2026-12-03T03:35:35.9499547Z
updated_at: 2026-12-03T06:03:39.3528643Z
primary_agent: claude-code
---
# Token Telemetry and Cost Benchmarking

## 1. Goal & Requirements
- Expand Watcher beyond session grouping and markdown checkpointing into a **Token-Aware Context Engineering & Cost-Optimization Engine**.
- Primary focus on **Google Antigravity (`agy` CLI + Antigravity App)** with an extensible adapter layer for **Claude Code**.
- Build `internal/telemetry/` to parse exact token, cache-read, idle-gap, and compaction telemetry from local transcripts (`transcript.jsonl` and Claude JSONL).
- Build `internal/policy/` for cache-aware checkpoint/reset recommendations (`KEEP_WARM`, `CHECKPOINT_ONLY`, `CHECKPOINT_AND_RESET`) and lifecycle hooks (`pre-compact`, `session-end`, `pre-prompt`).
- Build a \$0-first established benchmark suite (`benchmarks/`) using Tier 1 deterministic replay (SWE-bench / Terminal-Bench trajectories) + Tier 2 live canary validation (LongMemEval-S + Harbor) and publish `docs/BENCHMARK_REPORT.md`.

## 2. Architectural Decisions (MADR)
### ADR-001: Cache-Aware Checkpointing Over Aggressive Periodic Clearing
- **Context**: Prompt caching provides 50%–90% discounts on cached prefix tokens. Clearing context every 10–15 turns while the cache is warm destroys the prefix cache and increases total cost.
- **Decision**: Implement `internal/policy/` to keep warm sessions alive (`KEEP_WARM`) and recommend `CHECKPOINT_AND_RESET` only at high-ROI boundaries: cold-cache TTL expiry (`idleGap > CacheTTL`), pre-auto-compact cliff (`>= 85%` of `AutoCompactCliff`), or explicit milestone/topic switches above minimum context thresholds.
- **Consequences**: Requires per-tool `ToolProfile` defaults (`agy` vs `claude-code`) and local timestamp TTL detection from transcripts.

### ADR-002: \$0-First 3-Tier Benchmarking on Established Suites
- **Context**: Running flagship models on full SWE-bench/Terminal-Bench suites costs \$20–\$50+ per run, which is unsustainable for iterative policy tuning.
- **Decision**: Use (1) Tier 1 \$0 deterministic replay over published SWE-bench/Terminal-Bench trajectories across Regime A (continuous) and Regime B (interrupted/cold-cache), (2) Tier 2 \$0/low-cost live canary validation via LongMemEval-S and Harbor (`BaseAgent` adapters) using the user's `agy` plan, and (3) Tier 3 passive `watcher stats` dogfooding telemetry.
- **Consequences**: Both quality (Pass Rate / Recall Accuracy) and cost (`Cost per Resolved Task`) are measured reproducibly.

## 3. Current State & Discoveries
- [x] Initial scoping and environment setup.
- [x] Write `docs/NATIVE_TOKEN_OPTIMIZATION.md` (`agy` CLI vs Antigravity App vs Claude Code).
- [x] Implement `internal/telemetry/` + unit tests.
- [x] Implement `internal/policy/` + unit tests.
- [x] Wire `watcher stats`, `watcher hook`, `statusline` telemetry, and `SessionRecord` metrics.
- [x] Build & run Tier 1 (`benchmarks/replay/simulate.py`) + Tier 2 (`benchmarks/live/`).
- [x] Publish `docs/BENCHMARK_REPORT.md` & update `README.md`.

## 4. Next Steps
- [x] Document native token optimization mechanics in `docs/NATIVE_TOKEN_OPTIMIZATION.md`.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-12-03 03:35 | system | Topic initialized |
| `chk-02` | 2026-12-03 03:41 | agy | Implemented internal/telemetry, internal/policy, watcher stats/hook, Tier 1  replay, Tier 2 LongMemEval/Harbor/App harnesses, and published docs/BENCHMARK_REPORT.md |
| `chk-03` | 2026-12-03 03:51 | agy | Ran Tier 1 replay over 17 real+established trajectories (170 runs), generated SVG cost charts, and verified watcher stats --all across 52 local sessions |
| `chk-04` | 2026-12-03 04:05 | agy | Completed Tier 2 LongMemEval 5-task live canary on agy: 0% quality penalty (100% semantic accuracy, 60% strict match on both), -34.9% input tokens, -20.8% output tokens |
| `chk-05` | 2026-12-03 04:10 | agy | Completed 18-task balanced LongMemEval live canary on agy across all 6 categories: identical 44.4% (8/18) strict accuracy (0% penalty) with -35.2% input tokens and -12.1% output tokens |
| `chk-06` | 2026-12-03 04:14 | agy | Completed 3-arm compaction ablation on agy: new_session 0/6, post_compaction 2/6 (corrupted 8 days -> 5 days), watcher_precompact 3/6 exact/semantic |
| `chk-07` | 2026-12-03 04:14 | agy | Added O(T^2) vs O(T) token bloat scaling benchmark (10..200 turns) and SVG chart to docs/BENCHMARK_REPORT.md |
| `chk-08` | 2026-12-03 04:25 | agy | Ran 3-task SWE-bench Verified probe on agy: observed +25.5% input overhead on short 1-issue warm bursts (no reset/TTL) and documented Docker requirement for legacy Python pins |
| `chk-09` | 2026-12-03 04:31 | agy | Added real 127-session length/cost distribution (96.8% of cost in 41+ turn sessions) and net_benefit_curve.svg showing overhead drop-off |
| `chk-10` | 2026-12-03 04:37 | agy | Added Watcher base cost column (~.0013 for 1k-token static prefix, .00 CLI) to unified distribution & savings table |
| `chk-11` | 2026-12-03 05:05 | agy | Restructured BENCHMARK_REPORT.md to JetBrains/Factory.ai standards with SWE-agent/Anthropic baselines and 2K-15K tokens/turn sensitivity sweep |
| `chk-12` | 2026-12-03 05:15 | agy | Completed Steps 3-5: added --dry-run/--uninstall to install --global, added empirical +2k/+350 re-orientation penalty to Tier 1 model, added agy-app & Team Git Hygiene to README.md |
| `chk-13` | 2026-12-03 05:45 | agy | Completed graded 3-issue Go sprint (3/3 native vs 2/3 watcher, -37.5% fresh input, -53.8% output, 3.1x faster) and added real agy-app telemetry (29 sessions, 3382 turns, .80) to BENCHMARK_REPORT.md |
| `chk-14` | 2026-12-03 06:03 | agy | Fixed Go sprint target packages (3/3 100% pass on both native & watcher, -26.2% fresh input, -49.6% cached, -32.3% output), removed personal session data, and collapsed BENCHMARK_REPORT.md to 2 standard tables |
