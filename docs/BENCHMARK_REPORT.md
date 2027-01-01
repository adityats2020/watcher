# Coming Back After the Prompt Cache Expires: Resume the Session, or Start Fresh From a Note?

> **Status: work in progress (last updated 2026-12-31).** All results come from real runs and pass an
> independent audit. The main result (§3.1) uses a repeated design: one shared session, every arm paused at
> exactly the same point, at 6 session sizes, the note arm repeated 2–3 times and resume 1–2 times per size. The earlier single runs (§3.2) are kept with their
> known problems listed (§3.3). Planned tests that are **not done yet** are in §5. Older exploratory results
> are in §7 and are **not** part of the claim.

**In one paragraph.** When you come back to a Claude Code session after more than an hour, the prompt cache
has expired and `--resume` re-writes about the **whole conversation** into the cache once (86–101% of it in our
runs; about $0.39 per 100K tokens on Sonnet 5.5, $0.78 on Opus 5.5). Writing a short note before you leave and
starting a new session from it re-writes only the new, smaller session, and that cost **does not grow with the
old session's size**. Over coming back plus the next round of work, the note was **6–10% cheaper at 62–89K, 19%
at 160K and 36–40% from 194K to 278K**, with the same test results. So it pays off once the session is bigger
than roughly **70–100K tokens**, and more the bigger it is. One Opus 5.5 pair at 160K behaved the same at twice the
price (29% cheaper, vs 6–33% across the three Sonnet runs there), so the percentages look the same across Claude models; that
rests on one pair. Starting fresh **without** a note is risky: in 2 of 3 tasks the new session lost track of how the
project was built. These are approximate figures from one tool (Claude Code) and one benchmark.

![Back after an hour? For big sessions, start fresh from a note](charts/whole_round.png)

*Disclosure: the note arm uses Watcher, a tool we build. The technique itself (write a structured note, start
fresh) needs no tool.*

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

- **Two designs.**
  - *Single runs (§3.2, earlier):* each arm runs the whole task on its own and pauses at the first round boundary
    past a context threshold. The arms can pause at different rounds, and nothing is repeated.
  - *Repeated design (§3.1, main result):* one shared run does the work before the pause and saves the
    repository and session after every round. Each arm restores the same snapshot, so all arms pause at exactly the
    same point with the same code, then pause 62 minutes and do the next round. The note arm runs 3 times per
    size, because how quickly a new session gets its bearings varies. Resume runs once per size: its cost of
    coming back is the cache re-write, which is the same every time. The shared run has Watcher installed in
    every arm, so the arms differ only after the pause. The note arm's checkpoint is written right after the
    shared run finishes that round, while its cache is still warm.
- **Cost of coming back:** the part of the cost after the pause that the arm pays for coming back rather than
  for the work itself.
  - Resume: the first call's cache re-write, priced at write minus read ($3.90 per million tokens).
  - Note: the note arm's cost after the pause, checkpoint included, minus the resume arm's work (its cost
    after the pause minus its re-write).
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
  - Main measure: of the test cases **added after the pause**, the share that pass the first time they are
    tested. (Case ids are renumbered between rounds, so cases are matched by requirement, intent and scenario.)
  - Also reported: average case score, rounds passed (all-or-nothing, so one failed case fails the round) and
    regressions (an earlier requirement that breaks later).
- **Predictions:** `benchmarks/results/predictions_target2_cells.json`. Pass rule: measured N/R within ±0.15 of
  the prediction.
  - Committed to git before the run: d5_w1 @193K (3c9f30a), the 30-minute control (997cb1c), d10_w12
    (d1617ad), d10_w10 (936eee1).
  - Recorded in our working log before the run but first committed on 2026-12-18, so git does not prove
    their order: d12_w1 @168K and @294K.
  - Back-tests (the model was calibrated after these runs): d5_w9 @123K and d5_w1 @122K.

## 3. Results

### 3.1 Main result: repeated design (d12_w1, Sonnet 5.5; one Opus 5.5 check)

One shared run, paused at 6 points. Each pause point gets one resume run and 2–3 note runs, all restored from
the same snapshot, so every arm starts from exactly the same state. Predictions were committed to git before
each batch (a279c63 for 160K/278K; c38aefb, amended in ca6e3dc before the re-run, for the other four).

| Context at the pause | **Note ÷ resume, whole round after the pause** (each note run) | Resume: cost of coming back (runs) | Note: cost of coming back, split (each run) | Tests after the pause (R / each N) |
| :---: | :---: | :---: | :---: | :---: |
| 61,841 tokens | **0.90** (0.89 / 0.90) | $0.21 (×2) | $0.15 (0.15 / 0.15) | 75/75 all runs |
| 89,473 tokens | **0.94** (0.93 / 0.96) | $0.35 (×2) | $0.27 (0.25 / 0.29) | 178/178 all runs |
| 160,260 tokens | **0.81** (0.67 / 0.81 / 0.94) | $0.60 (×1) | $0.36 (0.20 / 0.37 / 0.52) | 102/103 new, all runs |
| 193,565 tokens | **0.64** (0.59 / 0.69) | $0.74 (×2) | $0.30 (0.24 / 0.37) | 99/99 all runs |
| 224,215 tokens | **0.60** (0.58 / 0.62) | $0.88 (×2) | $0.11 ¹ (0.07 / 0.15) | 70/70 all runs |
| 278,041 tokens | **0.61** (0.54 / 0.59 / 0.71) | $1.10 (×1) | $0.39 (0.25 / 0.34 / 0.57) | 111/111 new, all runs |

¹ *High end of the split, and biased low.* The split counts the resume arm's spending after its re-write as work
both arms share. But each of resume's later calls reads the whole large context: at 224K its 17 calls read 4.4M
tokens ($0.44), against $0.17–0.20 for the note's smaller new session. That difference lands in the note's column,
so the note's comeback cost is biased low wherever resume makes many calls after the pause. The whole-round ratio
needs no such assumption. The 17 calls are not a fluke: two resume runs from the same snapshot made 17 calls each
($1.895 / $1.892).

![Coming back after an hour: resume vs note](charts/comeback_headline.png)

*Blue dots: resume at every session size we ran (its cost is the cache re-write, reliable in every run). Orange
dots: the note's average at each of the 6 pause points from the split (bar = range of the runs; biased low where
resume made many calls after the pause, marked * at 224K; see ¹). The chart at the top of the report shows the
whole-round costs instead, which need no split. The earlier single runs are left
out here (see §3.2–3.3). Script: `benchmarks/analysis/plot_comeback_cost.py`.*

- **Resume's cost of coming back is predictable:** in every clean run it re-wrote 86–101% of the context (the
  rest is the tool's system prompt, which stays cached), about $0.39 per 100K tokens.
- **Resume runs repeat closely:** a second resume run at 62/89/194/224K (pre-registered, c56663a) cost $0.645 vs
  $0.586, $1.445 vs $1.586, $1.223 vs $1.222 and $1.892 vs $1.895 after the pause. The resume numbers above are
  the mean of the two.
- **The note's cost of coming back does not grow with size:** split averages per size from $0.11 to $0.39, all 14
  runs between $0.07 and $0.57, overall $0.28. Runs at the same point vary by up to ±$0.18, which is why the
  earlier single runs (§3.2) jumped around.
- **Break-even is roughly 70–100K tokens.** At the split's average note cost the two lines cross near 70K, but
  that average is biased low (¹). On the whole-round ratio the note is only slightly cheaper at 62–89K
  (0.90–0.94) and clearly cheaper from 160K up (0.81, then about 0.6).
- **Quality was the same:** at every pause point, every arm passed every test of the round after the pause
  (one test failed in all arms alike at 160K).
- **How the split works:** resume = the first call's cache re-write (above the read price); note = the note arm's
  whole cost after the pause minus the resume arm's work after its re-write (mean of the resume runs).
- **The whole-round ratio depends on how much work is left**, since both arms pay for that work. In this design
  each arm did one round after the pause. The second chart shows the general relationship.

![Saving vs work left](charts/saving_vs_work.png)

**Two problems in the second batch (62–224K), and how they were handled:**

- *The source run's cache was cold.* The second batch restored the same source run 3 days later, so each note
  run's checkpoint call had to re-write the cache, which a user saving a note before leaving would not pay. That
  one re-write (first checkpoint call, up to the pause context) is priced at the read price
  (`audit_target2.py --cold-checkpoint`; at most $0.82 per run, disclosed in each row). Raw costs are still
  checked against Claude Code's own totals. Claude Code's reported N/R ratios in the audit output include that
  re-write, so they are higher.
- *Forks share one cache.* All forks restore the same session, so they share a cache prefix on the account. In the
  first attempt the resume runs at 62K and 89K came back 61.6 minutes after a sibling note run's checkpoint had
  written the cache, found it still warm, and failed the audit's cold-cache check. They were not used. The resume
  runs were re-run with staggered breaks (90/180/270/360 minutes), each coming back more than 90 minutes after any
  other call on the shared prefix; all four passed. A break longer than an hour doesn't change resume's cost once
  the cache has expired.

**Prediction check, first batch (a279c63):**

| Prediction | Measured | |
| :--- | :--- | :--- |
| Resume re-writes 90–100% of the context | 95% at 160K, 101% at 278K | met at 160K, 1% over at 278K |
| Note's cost of coming back: mean of 3 between $0.05 and $0.30 | $0.36 and $0.39 | **missed** (about twice the level) |
| Saving on coming back ≥ 60% at ~168K, ≥ 75% at ~294K | ~40%, ~65% | **missed** |
| Note's new-test pass rate within 2 points of resume | identical | met |

**Prediction check, second batch (c38aefb; resume = mean of 2 runs, c56663a):**

| Prediction | Measured | |
| :--- | :--- | :--- |
| Resume comeback $0.21–0.24 / $0.31–0.35 / $0.68–0.76 / $0.79–0.88 at 62/89/194/224K | $0.21 / $0.35 / $0.74 / $0.88 | met at 62K, 194K, 224K; just outside at 89K (+$0.004) |
| Note's comeback (split): mean per size within $0.20–0.57 | $0.15 / $0.27 / $0.30 / $0.11 | met at 89K and 194K; **missed** at 62K and 224K (lower) |
| Resume cheaper at 62K; 89K about even (saving within ±35%); note cheaper at 194K and 224K | split: note 30% cheaper at 62K, 24% at 89K, cheaper at 194K/224K; whole round 0.90 / 0.94 / 0.64 / 0.60 | **missed** at 62K (note slightly better); met at 89K, 194K, 224K |
| Saving 25–70% at 194K, 35–75% at 224K | 59%, 87% | met at 194K; **missed** at 224K (higher; biased by the split, ¹) |
| Break-even between 80K and 120K | ~70K from the split's average; whole-round ratio near even up to 89K | **missed** on the split (lower); consistent with the whole-round ratio |
| Tests within 2 points of resume | identical | met |

The first batch's note level came from the median of earlier single runs, which turned out to be low; the second
batch's came from the first batch, which turned out to be high. With 14 runs the note's cost of coming back is best
read as "about $0.28, give or take $0.20", and the break-even as roughly 70–100K once the split's bias is allowed for.

**Tokens by type (whole round after the pause, mean per arm).** Dollars above use Anthropic's prices; these counts
let you re-price the runs for any model. The note's checkpoint re-write on the cold source cache (second batch and
Opus) is counted as a read here, as if the cache had been warm, matching the dollar figures.

| Pause point | Resume: cache writes | Resume: cache reads | Resume: output | Note: cache writes | Note: cache reads | Note: output |
| :---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 62K | 79K | 0.72M | 22.8K | 51K | 0.88M | 26.1K |
| 89K | 161K | 2.34M | 63.8K | 122K | 1.87M | 75.6K |
| 160K | 180K | 2.39M | 24.4K | 91K | 2.32M | 37.4K |
| 194K | 212K | 1.83M | 19.3K | 82K | 1.67M | 28.9K |
| 224K | 269K | 4.32M | 38.6K | 106K | 2.74M | 43.3K |
| 278K | 308K | 3.74M | 24.3K | 109K | 3.47M | 35.0K |
| 160K, Opus 5.5 | 186K | 3.51M | 25.0K | 100K | 1.83M | 37.2K |

The pattern is the same at every size: resume writes about the whole context back into the cache, the note writes a
new session of 50–120K tokens. The note spends a little more on output (it re-reads files and writes its checkpoint)
and, at large sizes, less on reads (its context is smaller). Uncached input is negligible in every run.

**Opus 5.5 check (one pair at 160K, pre-registered 4cc539a).** Resume and note restored from the same snapshot
of the Sonnet run, with Opus 5.5 doing all the work after the pause. Priced at Opus rates (2× Sonnet on every
token type); as in the second batch, the note's checkpoint re-write is priced at the read price, because the
restored session was never in Opus's cache.

| | Prediction | Measured |
| :--- | :--- | :--- |
| Resume: cost of coming back | $1.13–1.25 | **$1.22** (re-wrote 155,855 of 160,260 tokens) |
| Note: cost of coming back (split) | $0.14–1.14 (2× the Sonnet range) | **$0.44** (≈ $0.22 at Sonnet prices; Sonnet at 160K: $0.20–0.52) |
| Note ÷ resume, whole round after the pause | 0.67–0.94 (Sonnet at 160K) | **0.71** ($1.91 vs $2.69) |
| Tests after the pause | within 2 points | identical: both arms failed the same one test as every Sonnet run at 160K |

All four met. On this one pair, Opus behaves like Sonnet at twice the price: the percentages carry over. The
Sonnet session's earlier calls are priced at Sonnet rates in the audit (each call is priced by the model that made
it), which is how Claude Code's own reported total matches to the cent.

### 3.2 Earlier single runs (one run per arm)

Cost and quality from the break to the end of the task. Lower N/R means the note saved more. These are single
runs with the problems listed in §3.3; read them as rough.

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
  it ran, it failed every round after the break. Both times the new session lost track of how the project is
  built: it compiled its changes to a scratch file (`go build -o /tmp/eq .`) and never rebuilt the program the
  tests run, so the tests kept running the old one (d5_w1: case score from 0.99 to 0.05; same pattern in d5_w9).
  The note arm kept building the right target. In the third task (d9_w11) N0 passed every round. So the note
  doesn't always matter, but leaving it out can cost the whole rest of the task.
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
  spec-driven task and d9_w11, where the new session found its way quickly. Of these predictions, only four were
  committed to git before the run (§2), and one of those four was inside the band. The repeated design (§3.1)
  shows why: a single run of the note arm can land anywhere in a ±$0.18 range.

### 3.3 Known problems with the single runs

Found by an independent review of the runs (four separate reviewers; all numbers re-computed from the logs):

- **The arms did not always pause at the same point.** d5_w9: R paused before round 9, N and N0 before round 7.
  d5_w1 @122K: N paused at 136K. d12_w1 @168K: N at 180K vs R at 168K. Comparisons start at the earliest pause,
  and depending on where the window starts, N/R moves by up to ±0.4 in the worst cell (d5_w1 @122K: 0.76–1.42).
  The repeated design fixes this.
- **The note arm had Watcher installed from round 1** (its rule adds about 2,000 characters to the system
  prompt), while R and N0 ran plain Claude Code. So the arms already differed before the pause. Fixed in the
  repeated design.
- **d10_w10 (the spec-driven task): our harness deleted the task's own `AGENTS.md` in the note arm** when it
  cleaned up Watcher's setup files. It is the only task that ships one. Fixed (the harness now keeps files the task
  already had); that cell has not been re-run.
- **Single runs are noisy.** About 5% of rounds before the pause disagree between arms that did identical work,
  and costs before the pause differ by −13% to +12%.
- **The main quality measure changed** from rounds passed to case score after the d5_w9 result. §3.1 uses a
  third, finer measure (new cases passed the first time) that we fixed before the repeated runs.

## 4. What this means so far (provisional)

- **The simple rule.** After more than an hour away from a session bigger than ~100K tokens, don't `--resume`.
  Have the agent write a short note before you leave (decisions, files, what is done, what is next), then start a
  new session from it. In our runs the note arm cost about 0.8× resume at 160K and about 0.6× at 194–278K over the
  work that followed, with the same test results. Below ~100K the difference is small (0.90–0.94 at 62–89K).
- **Why.** Resume pays to rebuild the whole conversation, which grows with its size (about $0.39 per 100K tokens
  on Sonnet 5.5), and every later call keeps reading that large context. A new session from a note pays an amount
  that doesn't grow with size to get its bearings, then works in a smaller context.
- **Don't start fresh without a note** unless the requirements are fully written down in the repo. In 2 of 3
  exploratory tasks, the new session lost track of how the project was built.
- **Inside the cache lifetime (under an hour), don't reset:** resume is cheaper (warm control: the note arm cost
  12% more).
- **Where it does not apply:**
  - **Interactive Claude Code, sessions of 200K or more:** Claude Code already compacts these on its own after
    about 54 minutes idle, which removes most of the saving.
  - **Tools with a longer cache**, such as Codex (24 hours): most breaks never expire it.
- **How precise this is.** The resume figure is a price times a token count and holds to within a few percent. The
  note figure is a mean of 6 runs on one task, with single runs from $0.20 to $0.57. Treat the savings as
  approximate.
- **Other models.** Opus 5.5's prices are exactly 2× Sonnet 5.5's, including cache reads and writes, so if Opus
  behaves the same, both costs double and the percentages stay the same. One Opus pair at 160K (§3.1) fits that:
  note ÷ resume 0.71 over the round, vs 0.67–0.94 on Sonnet, with the same test results. One pair only.

## 5. Pending tests (disclaimers)

| Test | Why | Status |
| :--- | :--- | :--- |
| Repeated design (shared run, same pause point, note ×2–3) | Single runs paused at different points and were too noisy | **done** for d12_w1 at 6 sizes, 62K–278K (§3.1) |
| Opus 5.5 | Does a stronger model get its bearings at a similar cost? | **done, one pair**: resume ×1 and note ×1 at 160K from the same shared run (§3.1); consistent with Sonnet. More pairs would be needed to measure Opus's own run-to-run spread |
| More tasks at 190K+ | Two tasks so far (d12_w1 at 294K, d5_w1 at 193K) | not started (on EvoCode, only d12_w1 reaches 170K+) |
| Spec-driven tasks (EvoCode document-driven: d10_w12, d3_w9, d11_w9, d10_w10) × R/N/N0 | When requirements live in repo files, is a note still needed, and does N0 still collapse? | **done, but only 1 of 4 tasks usable.** d10_w10: N0 did not collapse; N/R 0.49 (pre-registered 0.82: outside the band, favourable). d10_w12 and d11_w9 **did not qualify** (context stayed below the break point). d3_w9 not used: Sonnet failed every round from round 1, so the arms can't be compared on quality |
| Other tools (agy, Codex, Gemini CLI, Copilot CLI) | The large-saving case applies mainly to tools without idle compaction | not started; model predictions only |
| 30-minute warm-cache control (~123K) | Shows the reset *loses* while the cache is warm (predicted N/R 1.41) | **done**: N/R 1.12 (direction confirmed; size outside the ±0.15 band) |
| At least 3 tasks per context size | The two 122–123K cells differ a lot (0.63 vs 0.89); one task per point is not enough | **partly replaced** by the repeated design (§3.1), which measures the noise directly. Earlier status: Qualifier runs on the 3 largest unmeasured multi-round tasks: none reaches 170K+ (only d12_w1 does), so the 170K+ points stay at 1–2 tasks on EvoCode. ~95K: d9_w11 done (0.58); d10_w4_not_1234 (pred. 0.83) and d8_w5 (pred. 0.88) pre-registered (757d68a), not run yet |
| Trimmed raw logs + exact binary | So others can re-check every number without re-running | **prepared, upload pending**: release `v0.2.0` (§6), 58 runs. The audit gives identical output on the trimmed logs for every cell, single-run and repeated design |

All runs so far use one tool (Claude Code): Sonnet 5.5 throughout, plus one Opus 5.5 pair. Results for other tools are model
predictions only.

## 6. Reproduce

### Re-check the numbers without re-running (no model calls, no Docker)

The GitHub release [`v0.2.0`](https://github.com/adityats2020/watcher/releases/tag/v0.2.0)
holds the benchmark data as one file, `watcher-v0.2.0-benchmark-data.zip`, with one `.tar.gz` per run in `runs/` (58 runs: the single-run cells, the qualifier and did-not-qualify runs, the
no-break pilot, and the repeated design: the shared source run, every resume and note fork, and the two
first-attempt resume runs that failed the cold-cache check) plus `SHA256SUMS`, and the exact Watcher binary the
runs used (`watcher-linux-amd64.gz`).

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

# Repeated design (§3.1): one shared run, then arms restored from its snapshot after round k-1
SOURCE_STOP_AFTER=6 bash benchmarks/live/run_evocode.sh fork_source theme_d12_w1_automation_productivity_greenfield_implementation
# as soon as the shared run finishes round k-1 (k=4 and k=7 in §3.1), per arm (fork_R once, fork_N three times, fork_N0 optional):
RESTORE_FROM=<source_job>/<trial>/steps/round-$((k-1))/agent BREAK_ROUND=$k SOURCE_STOP_AFTER=$k \
  bash benchmarks/live/run_evocode.sh fork_N theme_d12_w1_automation_productivity_greenfield_implementation
# later restores (cold source cache, second batch): note runs first, spaced 60 s (SETUP_MULT=6 avoids setup
# timeouts); after every note run has checkpointed, one resume run per size with staggered breaks so no resume
# comes back while a sibling has the shared cache warm, e.g. for k=2,3,5,6:
BREAK_SECONDS=5400 TIMEOUT_MULT=6 SETUP_MULT=6 RESTORE_FROM=<...round-1/agent> BREAK_ROUND=2 SOURCE_STOP_AFTER=2 \
  bash benchmarks/live/run_evocode.sh fork_R theme_d12_w1_automation_productivity_greenfield_implementation
# ... BREAK_SECONDS=10800 (k=3), 16200 (k=5), 21600 (k=6); audit those with --cold-checkpoint

# Audit and price (no model calls); jobs land in benchmarks/datasets/evocode-runs/
python benchmarks/analysis/audit_target2.py <R_job> <N_job> [<N0_job>] [--warm] [--cold-checkpoint] --cell "<label>" --json out.jsonl
python benchmarks/analysis/evocode_summary.py <job>   # per-round context, score and cost
# Predictions and chart (no model calls)
python benchmarks/analysis/predict_target2_cells.py
python benchmarks/analysis/plot_test_parameters.py
python benchmarks/analysis/plot_comeback_cost.py     # cost-of-coming-back split + both §3.1 charts (--from-json: no runs needed)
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
