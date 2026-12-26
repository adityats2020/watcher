# Coming Back After the Prompt Cache Expires: Resume the Session, or Start Fresh From a Note?

> **Status: work in progress (last updated 2026-12-26).** The results in §3 come from real runs, were
> independently audited, and are final for the eight cells listed (seven after an expired cache, one
> warm-cache control). Several planned tests are **not done yet**
> (§5). Until they are, treat the conclusions in §4 as provisional. Older exploratory results are kept in §7
> for transparency. They are **not** part of the claim.

## 1. The question

AI coding tools cache the conversation on the provider's side. Each call reads the cached prefix at a fraction of the normal
input price (**0.05×** for Sonnet 5.5, 0.1× for many other models), instead of paying for it again. The cache only lives for a limited time.
For Claude Code subscribers that is 1 hour for the main conversation. When you come back after the cache has
expired, `--resume` sends the **whole** conversation again and pays the cache-write price on all of it.

The alternative: while the cache is still warm, save a short structured note (decisions, files, what is done,
what is next). Then start a new session from that note.

**Question:** after the cache has expired, which costs less for the rest of the work, and does quality hold?

How often does this happen in real use? These figures are from published data only:

| Source | What it shows |
| :--- | :--- |
| GitHub Copilot production traces [1] | Cache hit rate by idle gap: ≥95% under 2 min, ~70% at 5 min, **<5% beyond 10 min** (Copilot's provider cache). Hits average ~90% within a turn but only ~52% across turns. |
| TraceLab, Claude Code + Codex [2] (43 users) | Context size per call (Claude Code): median **126K**, 90th percentile **467K**. Human wait between turns: median 1.4 min, 90th percentile 20.6 min, 99th percentile 13.9 h. 86.9% of user-started Claude turns hit the cache. |

So most returns land while the cache is still warm. The case this report studies is the minority of
returns after a long break: lunch, a meeting, the next morning. In that case the sessions are often large.

![Test parameters from published data](charts/test_parameters.png)

*Panel A: context sizes from TraceLab, with the sizes we test. Panel B: cache hit rate by idle gap (Copilot),
with our 62-minute break and the 30-minute control. Panel C: our cost model with the measured points.
Script: `benchmarks/analysis/plot_test_parameters.py`.*

## 2. How we tested

- **Benchmark:** [EvoCode-Bench](https://arxiv.org/abs/2605.24110) [3] (MIT), run unmodified with its own
  verifiers, under the Harbor harness. Each task is 5–15 rounds of new requirements on the same codebase.
  After every round, the tests check the new requirement **and the earlier ones**, so regressions show up.
- **Agent:** Claude Code 2.1.346, Sonnet 5.5, on a subscription (no API key), default settings.
- **Break:** at the first round boundary where the context reaches a threshold, the run pauses for a **real
  62 minutes** (longer than the 1-hour cache). No calls are made during the pause.
- **Three arms, same task, same break rule:**

  | Arm | After the break |
  | :--- | :--- |
  | **R**: resume | `--resume` the same session (pays the full cache re-write) |
  | **N**: note + new session | A Watcher checkpoint note written *before* the pause (cache still warm), then a new session that starts from the note |
  | **N0**: new session, no note | A new session with only the repository |

- **Cost:** every model call is priced from its own token counts (1-hour and 5-minute cache writes kept
  separate). This matches Claude Code's own `total_cost_usd` to the cent in every run. Prices are Sonnet 5.5
  list prices: input $2, output $10, cache read $0.10, cache write $2.50 (5 min) / $4.00 (1 h) per million
  tokens.
- **Audit:** `benchmarks/analysis/audit_target2.py` is written separately from the run harness and checks
  each run:
  - The break happened, with no calls inside it (except N's checkpoint, made while the cache was still warm).
  - The idle gap was at least 62 minutes.
  - R's first call after the break re-wrote at least 80% of the context, which proves the cache had expired.
    For the 30-minute control the check is reversed (`--warm`): R must *read* at least 80% from cache.
  - N and N0 continued in a new session.

  Every run reported below passes all checks.
- **Which tasks qualify:** a cell needs the context to reach the break point at a round boundary before the
  last round. If no arm gets there, the cell is reported as "did not qualify" and the threshold is not
  lowered afterwards. For the spec-driven tasks we first ran R once without a break (a "qualifier" run, same
  harness with an unreachable break point) to measure the context at each round boundary, then committed the
  break point and prediction before running R, N and N0.
- **Quality:**
  - Main measure: average case score from the official verifiers for rounds from the break onward.
  - Also reported: rounds passed (all-or-nothing) and regressions (an earlier requirement that breaks later).
- **Predictions:** `benchmarks/results/predictions_target2_cells.json`. Pass rule: measured N/R within ±0.15 of
  the prediction.
  - Committed to git before the run: d5_w1 @193K (3c9f30a), the 30-minute control (997cb1c), d10_w12
    (d1617ad), d10_w10 (936eee1).
  - Recorded in our working log before the run but first committed on 2026-12-18, so git does not prove
    their order: d12_w1 @168K and @294K.
  - Back-tests (the model was calibrated after these runs): d5_w9 @123K and d5_w1 @122K.

## 3. Results

Cost and quality from the break to the end of the task. Lower N/R means the note saved more.

| Task · context at break | Arm | Calls | Cost | N/R | Rounds passed | Case score |
| :--- | :---: | ---: | ---: | :---: | :---: | :---: |
| **d5_w9** · 123K | R | 19 | $1.010 | | 6/9 | 0.998 |
| | N | 41 | **$0.635** | **0.63** | 3/9 | 0.993 |
| | N0 | 34 | $0.516 | 0.51 | **0/9** | 0.854 |
| **d5_w1** · 122K | R | 13 | $1.288 | | 5/6 | 0.992 |
| | N | 37 | **$1.143** | **0.89** | 5/6 | 0.992 |
| | N0 | 35 | $1.076 | 0.84 | **0/6** | **0.050** |
| **d12_w1** · 168K | R | 38 | $3.232 | | 4/4 | 1.000 |
| | N | 54 | **$2.807** | **0.87** | 3/4 | 0.998 |
| **d12_w1** · 294K | R | 16 | $2.098 | | 1/1 | 1.000 |
| | N | 20 | **$0.950** | **0.45** | 1/1 | 1.000 |
| **d5_w1** · 193K | R | 6 | $1.012 | | 1/2 | 0.977 |
| | N | 24 | **$0.557** | **0.55** | 1/2 | 0.977 |
| **d10_w10** (spec-driven) · 95K | R | 10 | $0.580 | | 3/3 | 1.000 |
| | N | 17 | **$0.286** | **0.49** | 3/3 | 1.000 |
| | N0 | 19 | $0.253 | 0.44 | 3/3 | 1.000 |
| **d9_w11** · 94–97K | R | 10 | $0.629 | | 5/5 | 1.000 |
| | N | 17 | **$0.363** | **0.58** | 5/5 | 1.000 |
| | N0 | 15 | $0.312 | 0.50 | 5/5 | 1.000 |
| *Control:* **d5_w9** · 123K, **30-min** break (cache still warm) | R | 16 | **$0.497** | | 6/8 | 0.998 |
| | N | 38 | $0.554 | 1.12 | 6/8 | 0.998 |

*Machine-readable rows: `benchmarks/results/tier2_target2_claude.jsonl`, written by `audit_target2.py --json`.*

What the table shows:

- **After an expired cache, the note was cheaper than resuming in every cell.** Around 120–170K of context it
  was 11% to 37% cheaper after the break; on the spec-driven task at 95K, 51% cheaper (see below). At **294K it was 55% cheaper** ($0.95 vs $2.10), with the same quality. The model predicted
  0.454 and the run measured 0.453. In that cell the note arm reached the break at 271K, against 294K for R.
  Had R broken at 271K, its re-write would have been about $0.11 smaller, giving N/R of about 0.48. The
  checkpoint itself ($0.14, made before the pause) is included in N's cost.
- **A second task confirms the pattern.** d5_w1 with a break at 193K and only 2 rounds left: the note was
  **45% cheaper** ($0.56 vs $1.01). The prediction was committed to git before the run (0.547), and the run
  measured 0.550. Both arms broke at the same round with almost the same context (193K vs 194K). Both failed
  the same single new test case in the last round, so quality was identical.
- **Starting fresh without a note is a gamble.** N0 is cheapest on paper. In 2 of the 3 exploratory tasks where
  it ran, it failed every round after the break: in d5_w1 it broke the data-ingest code, and the case score fell
  from 0.99 to 0.05. In the third (d9_w11) it passed every round, like R and N. So the note doesn't always
  matter, but leaving it out sometimes costs the whole rest of the task.
- **With the note, quality stayed close to resume.** Case scores are within 0.01 of R in every cell. Rounds
  passed are the same or slightly lower:
  - **d5_w9 (3/9 vs 6/9):** the extra failures are one slip that lasted 5 rounds. The new session added new
    commands but did not register them in the pipeline dispatcher. The note named the right file
    (`misc.go`), but the agent edited `main.go` and did not run the pipeline check. It fixed this itself in a
    later round. It is an agent verification slip, not a test bug.
  - **d12_w1 (3/4 vs 4/4):** one failed test case (`F18-c`). Both 294K runs made **the same mistake in the
    same round, before any break**. So this is a common misreading of the spec, not something
    the note caused.
- **Spec-driven task: no-note sessions survive when the requirements live in repo files.** On d10_w10
  (requirements in spec files under `/app/docs`), all three arms passed every round after a break at
  91–95K, with case score 1.0. So N0 did **not** collapse here, as pre-registered: the note matters when
  requirements live only in the conversation, much less when they are written down in the repo. The note was
  still **51% cheaper** than resuming ($0.29 vs $0.58, checkpoint included). That beats the pre-registered
  prediction of 0.82 by more than the ±0.15 band, so it counts as a **prediction miss** (in the favourable
  direction): the new sessions here re-oriented cheaply (30K tokens written to cache vs 98K for R), where the
  model assumes a costlier re-read. R broke at 94.5K, N and N0 at 91.5K, all before round 7.
  d10_w12 and d11_w9 never reached a break point and d3_w9 was not used (Sonnet failed every round from
  round 1), so this is one spec-driven task.
- **d9_w11 (exploratory) at ~95K: 42% cheaper, same quality.** Prediction committed before the run (757d68a):
  0.81. Measured 0.58, outside the band in the note's favour, like d10_w10: the new session re-oriented cheaply
  (35K tokens written to cache vs 105K for R). N reached the break point two rounds earlier than R and N0
  (before round 11 at 94K, vs round 13 at 96–97K), so the comparison window starts at round 11 and includes R's
  last two warm rounds before its break. All three arms passed all 5 rounds with case score 1.0, so here N0 did
  not collapse either.
- **Warm-cache control: inside the cache lifetime, resetting loses.** With a 30-minute break (Claude Code's
  subscription cache lives 1 hour), R's first call after the break read 122,860 of its 122,862 context tokens
  from cache. So resuming paid no re-write, and the note + new session cost **12% more** (N/R 1.115), with
  identical quality (6/8 rounds, case 0.998 in both). The direction matches the prediction committed before
  the run (N/R > 1). The size does not: we predicted 1.41, and 1.12 is outside the ±0.15 band, so the model
  overstates what a warm reset costs. N broke two rounds earlier than R (before round 8 vs round 10, at
  121K vs 123K). The comparison window starts at round 8, so R's rounds 8–9 are ordinary warm-session work.
- **Prediction check: 5 of 8 cells inside the ±0.15 band; all 3 misses favour the note.**

  | Cell | Predicted N/R | Measured | |
  | :--- | :---: | :---: | :--- |
  | d5_w9 · 123K (back-test) | 0.68 | 0.63 | inside |
  | d5_w1 · 122K (back-test) | 0.79 | 0.89 | inside |
  | d12_w1 · 168K | 0.74 | 0.87 | inside (upper edge) |
  | d12_w1 · 294K | 0.45 | 0.45 | inside |
  | d5_w1 · 193K | 0.55 | 0.55 | inside |
  | d5_w9 · 123K, 30-min control | 1.41 | 1.12 | **outside** |
  | d10_w10 · 95K, spec-driven | 0.82 | 0.49 | **outside** |
  | d9_w11 · 94–97K | 0.81 | 0.58 | **outside** |

  The model's re-orientation cost for a new session is a single average measured on one early run. It was too
  low for d12_w1 at 168K (the new session needed 54 calls) and far too high for the warm control, the
  spec-driven task and d9_w11, where the new session found its way quickly. Both misses fall on the side that favours
  the note.

## 4. What this means so far (provisional)

- **Where the saving comes from.** The saving after a break is roughly the one-time cache re-write that
  `--resume` pays, minus what the new session spends re-orienting. Both arms pay for all the work after the
  break, so the more work there is after the break, the smaller the percentage saving.
- **When it is large.** Our cost model (`benchmarks/analysis/predict_costs.py`, within ±0.15 in 5 of 8 cells)
  predicts savings of **50% or more only when the context at the break is 250K tokens or more AND the
  work after the break is short**. That means a quick fix or question after lunch on a big session. The 294K
  and 193K cells matched it on two different tasks: 55% and 45% cheaper, with the same quality. The
  spec-driven task reached 51% at only 95K with a short follow-up (3 rounds), because its new session
  re-oriented cheaply: when the repo documents the requirements well, the saving can be large at smaller
  sizes too (one task).
- **Where it does not apply:**
  - **Interactive Claude Code, sessions of 200K or more:** Claude Code already compacts these on its own after
    about 54 minutes idle. Against that, the model predicts the note costs about 14% *more*.
  - **Codex:** its 24-hour cache means most breaks never expire.

  The large-saving case therefore applies to headless or SDK use of Claude Code, and to tools without idle
  compaction.
- **Rule of thumb:**
  - Inside a warm working burst: don't reset.
  - Coming back to a big, stale session for a short task: start fresh from a note.
  - Don't start fresh *without* a note unless the requirements are fully written down in the repo. Even
    then, the note cost little extra (N 0.49 vs N0 0.44 of resume on d10_w10) and is the safer choice.

## 5. Pending tests (disclaimers)

| Test | Why | Status |
| :--- | :--- | :--- |
| More tasks at 190K+ | Two tasks so far (d12_w1 at 294K, d5_w1 at 193K) | not started |
| Spec-driven tasks (EvoCode document-driven: d10_w12, d3_w9, d11_w9, d10_w10) × R/N/N0 | When requirements live in repo files, is a note still needed, and does N0 still collapse? | **done, but only 1 of 4 tasks usable.** d10_w10: N0 did not collapse; N/R 0.49 (pre-registered 0.82: outside the band, favourable). d10_w12 and d11_w9 **did not qualify** (context stayed below the break point). d3_w9 not used: Sonnet failed every round from round 1, so the arms can't be compared on quality |
| Other tools (agy, Codex, Gemini CLI, Copilot CLI) | The large-saving case applies mainly to tools without idle compaction | not started; model predictions only |
| 30-minute warm-cache control (~123K) | Shows the reset *loses* while the cache is warm (predicted N/R 1.41) | **done**: N/R 1.12 (direction confirmed; size outside the ±0.15 band) |
| At least 3 tasks per context size | The two 122–123K cells differ a lot (0.63 vs 0.89); one task per point is not enough | **in progress.** Qualifier runs on the 3 largest unmeasured multi-round tasks: none reaches 170K+ (only d12_w1 does), so the 170K+ points stay at 1–2 tasks on EvoCode. ~95K: d9_w11 done (0.58); d10_w4_not_1234 (pred. 0.83) and d8_w5 (pred. 0.88) pre-registered (757d68a), not run yet |
| Trimmed raw logs + exact binary | So others can re-check every number without re-running | **done**: release `bench-target2-v1` (§6). The audit gives identical output on the trimmed logs for all 8 cells |

All runs so far use one model (Sonnet 5.5) and one tool (Claude Code). Results for other tools are model
predictions only.

## 6. Reproduce

### Re-check the numbers without re-running (no model calls, no Docker)

The GitHub release [`bench-target2-v1`](https://github.com/adityats2020/watcher/releases/tag/bench-target2-v1)
holds one `.tar.gz` per run (31 runs: the 8 cells, the qualifier and did-not-qualify runs, and the
no-break pilot) plus `SHA256SUMS`, and the exact Watcher binary the runs used.

- **Trimmed logs** (`benchmarks/analysis/package_runs.py`): per round, the grader's `reward.txt` and
  `test-stdout.txt`, Claude Code's stream output (`claude-code*.txt`, with `total_cost_usd`), the break log, the
  Watcher note (`watcher-topic.md`), and the Claude Code session file. Harbor copies the whole session file into
  every round, so each round keeps only its new lines. Left out: per-round `/app` snapshots, Claude Code's own
  config and account files, and `trajectory.json` (the same calls as the session files). Before publishing,
  `package_runs.py --verify` ran the audit on the trimmed and the original logs for every cell; the output was
  identical.
- **Binary**: `watcher-linux-amd64.gz`, sha256 `ff64b6964fbd9278163b1c1a36da29f76110645dc79d11f4a34c4fcdc9167bec`
  after unzipping (`.gz` file: `f9d929234584f0bede6f1588aba2e9545ed8f0d8c5718dbd7dca83eef4450787`). It was built
  on 2026-12-12 from the working tree later committed as `d7396e1`, before the Active Sessions Hub (`5cb6507`),
  so a build at HEAD gives a different hash.

```bash
sha256sum -c SHA256SUMS
for f in *.tar.gz; do tar xzf "$f"; done
python benchmarks/analysis/audit_target2.py \
  resume_break-claude-sonnet-5-5-d10_w10_ml_a-20261225-182422 \
  newsession_note-claude-sonnet-5-5-d10_w10_ml_a-20261225-182425 \
  newsession_nonote-claude-sonnet-5-5-d10_w10_ml_a-20261225-182428   # full paths to the extracted folders
# Job names for every cell: benchmarks/results/tier2_target2_claude.jsonl (arms.*.job). Add --warm for the 30-minute control.
# On Windows, prefix the paths with \\?\ (session paths inside the runs pass the 260-character limit).
```

### Re-run

```bash
# Requires Docker, Harbor (uv tool install harbor), and a Claude subscription token (claude setup-token).
# Use the released binary (above), or build one (a different hash from the runs):
GOOS=linux GOARCH=amd64 go build -o benchmarks/live/harbor_agent/bin/watcher ./cmd/watcher

# EvoCode-Bench: clone github.com/UniPat-AI/EvoCodeBench to benchmarks/datasets/EvoCodeBench
# (we used commit f8fcfaa) and put the tasks from HF UnipatAI/EvoCodeBench (evocodebench_wotraj)
# under data/EvoCodeBench. On Windows clone with core.autocrlf=false; keep the PC awake (lid open).

# One arm of one cell (break at first round boundary with context >= BREAK_AT; real 62-minute pause)
# arms: resume_break (R), newsession_note (N), newsession_nonote (N0)
BREAK_AT=120000 bash benchmarks/live/run_evocode.sh resume_break    theme_d12_w1_automation_productivity_greenfield_implementation
BREAK_AT=120000 bash benchmarks/live/run_evocode.sh newsession_note theme_d12_w1_automation_productivity_greenfield_implementation
# 30-minute control: BREAK_SECONDS=1800. Qualifier run (no break): BREAK_AT=999999999.

# Audit and price (no model calls); jobs land in benchmarks/datasets/evocode-runs/
python benchmarks/analysis/audit_target2.py <R_job> <N_job> [<N0_job>] [--warm] --cell "<label>" --json out.jsonl
python benchmarks/analysis/evocode_summary.py <job>   # per-round context, score and cost
# Predictions and chart (no model calls)
python benchmarks/analysis/predict_target2_cells.py
python benchmarks/analysis/plot_test_parameters.py
```

A full run of one arm on d12_w1 costs about $5–6.5 at list price.

## 7. Earlier exploratory results (not part of the claim)

Before the study above, we ran smaller tests. They are kept for transparency, with their limits:

| Test | Result | Why it is not used for the claim |
| :--- | :--- | :--- |
| Dependent 3-step Go sprint (`benchmarks/live/run_go_sprint.py`) | Checkpoint + `/clear` per step: −38% cost (`agy`), −15% (`claude`), all tests pass | N=3, one small repo |
| Short one-shot Go task (`run_short_burst_go.py`) | Reset: +15% (`agy`), −4% (`claude`) | N=2 |
| SWE-bench Verified `django__django-16631`, mid-task `/clear` | +68% cost (warm cache thrown away) | One task |
| LongMemEval-S, ~120K tokens (`run_longmemeval_s.py`) | Checkpoint 77.8% vs aggressive 40K compaction 61.1% | N=18; answers graded by `agy`, not the official judge |
| Synthetic cost-vs-session-length model (`benchmarks/replay/`) | Up to −50% to −60% | Used a 0.25× cache-read ratio and a 15-minute cache lifetime, both outdated. Replaced by `predict_costs.py`. |

Published results that remain relevant:

- **Compaction loses details.** Production compaction keeps only **15.7%** of literal details (paths,
  identifiers, values) at the first compaction, and **4.9%** by the third ([Compact-Bench](https://arxiv.org/abs/2610.31710) [4]).
- **Notes vs. full context.** Structured handoff notes cut prompt tokens by 42–63% [5].

## References

1. Agentic Coding in the Wild: Characterizing GitHub Copilot at Production Scale. https://arxiv.org/abs/2608.00101 (data: Azure Public Dataset, CC-BY)
2. TraceLab: Claude Code and Codex traces. https://arxiv.org/abs/2606.30560 (Apache-2.0)
3. EvoCode-Bench. https://arxiv.org/abs/2605.24110 · https://github.com/UniPat-AI/EvoCodeBench
4. Compact-Bench. https://arxiv.org/abs/2610.31710
5. Handoff Debt (EMNLP 2026). https://arxiv.org/abs/2606.02875
6. Anthropic, prompt caching documentation (price ratios and cache lifetimes)
