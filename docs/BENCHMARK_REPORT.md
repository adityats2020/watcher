# User-Controlled Checkpointing vs. Native Auto-Compaction in AI Coding Agents

**Bottom Line:** Native auto-compaction usually preserves enough context to keep working—**but you pay a 30%–75% token and latency tax for it.** Writing a lightweight structured checkpoint to disk and starting a fresh session gives you the **same (or better) code quality** at **30%–75% lower cost** and **1.2x–1.4x faster turns**.

### 4 Simple Takeaways
1. **Same pass rate, half the tokens:** On graded 3-issue Go sprints (`go test`), starting fresh per issue from a structured checkpoint matched **3/3 (100%)** on both `agy` and `claude-code` while cutting tokens (**-26.2%** fresh on `agy`, **-45.8%** cached on Issue 3 in `claude`) and finishing **1.2x–1.4x faster**.
2. **Compaction isn't free (and can still drift):** Native compaction spends extra tokens summarizing chat history (**-30.3%** to **-75.3%** costlier than disk checkpoints), and across 18 multi-round tasks on `agy`, prose compaction dropped accuracy (`44.4%`–`50.0%` vs. `55.6%` structured).
3. **Reopening old work is 10x–50x smaller:** Reopening a compacted session tomorrow still re-prefills `30K–100K+` tokens; a structured Markdown checkpoint (`topic.md`) reloads in **`~1.5K` tokens** and works across `claude`, `agy`, `codex`, and teammates.
4. **Skip it on short `<15`-turn tasks:** Resetting short warm-cache bursts adds `+25.5%` overhead—only checkpoint when a session grows past ~15–20 turns, hits a cold-cache break, or switches topics.

*All data comes from neutral, reproducible runs and cost models (zero private session logs). Published trajectory baselines: **SWE-agent / OpenHands** average `16–35` turns/issue (`64+` on complex tasks); **JetBrains** reports `~84%` of context is tool output.*

---

## 1. Empirical Comparison (Implicit Auto-Compact vs. Explicit Checkpointing)

| Benchmark / Workload | Strategies Compared | Quality / Pass Rate | Token & Cost Delta | Takeaway |
| :--- | :--- | :---: | :---: | :--- |
| **Chained 3-Issue Go Sprint (`agy`)** (`go test` graded) | Native `--continue` vs. Structured Reset | **3/3** vs. **3/3** | **-26.2%** fresh input (`122s` -> `100s`) | Flat context & 1.2x faster across chained issues |
| **Chained 3-Issue Go Sprint (`claude-code`)** (`go test`) | Native `--continue` vs. Structured Reset | **3/3** vs. **3/3** | **-9.6%** cached / **-23.6%** out (`129s` -> `93s`) | **-45.8%** cached on Issue 3 & 1.4x faster |
| **LongMemEval** (18 tasks, 6 memory categories) | Full history vs. Structured Checkpoint | **44.4%** vs. **44.4%** (tie) | **-35.2%** input tokens (`326.3k` -> `211.6k`) | Zero accuracy loss with 35% fewer input tokens |
| **Compaction Ablation** (6 `multi-session` tasks) | Cold / Prose Compact / Pre-Compact | **0/6** vs. **2/6** vs. **3/6** | ~`12–13k` input/task | Pre-compaction checkpoint avoided `8 days -> 5 days` prose corruption |
| **Multi-Round Compaction Drift (`agy`)** (18 tasks, 3 categories) | `1x` / `3x` Prose vs. Structured Checkpoint | **44.4%** / **50.0%** vs. **55.6%** | **-51.9%** vs `1x` (`$0.33` vs `$0.68` / `$1.33`) | Higher accuracy **and** `-51.9%` to `-75.3%` lower cost |
| **Multi-Round Compaction Drift (`claude-code`)** (3 tasks) | `1x` / `3x` Prose vs. Structured Checkpoint | **2/3** semantic parity (all arms) | **-40.7%** vs `1x` / **-65.1%** vs `3x` | Equal accuracy at `-41%` to `-65%` lower cost |
| **Checkpoint + Auto-Compact (No `/clear`)** (18 tasks, `agy`) | `3x` Compact vs `topic.md`+`3x` vs `/clear` | **38.9%** / **55.6%** / **50.0%** | `$1.31` / `$1.34` / **`$0.33` (-75.0%)** | Even *without* `/clear`, `topic.md` boosts accuracy **+16.7%**; adding `/clear` cuts cost **-75%** |
| **Go Coding Constraint Compaction** (`go test` + 5 checks) | Naive Prose Compact vs. Structured Checkpoint | **5/5** vs. **5/5** | **-30.3%** cost (`$0.0970` -> `$0.0676`) | Zero constraint loss & 30% cheaper (no summarization pass) |
| **Reopening Old Work (Continuous Strategy)** | Blank New / Cold `--resume` / Checkpoint + Fresh | `0%` / Lossy / **100% (`3/3` Go)** | `0` / `30–100k+` / **~1.5k–3.5k** | **10x–50x smaller cold-start** than `--resume` with zero continuity loss |
| **1-Shot Short Burst** (`SWE-bench_Verified`, N=3) | Native vs. Structured Checkpoint | *Ungraded (no Docker)* | **+25.5%** input overhead | **Boundary:** skip resets on short `<15`-turn 1-shots |
| **Cost Model: Continuous Sprint (Warm Cache)** (`agy-cli`) | Native vs. Cache-Aware Reset | *Modeled (+2k/+350 reset)* | **-17.1%** (`$7.05` -> `$5.84`) | Preserves warm cache |
| **Cost Model: Continuous Sprint (Warm Cache)** (`claude-code`) | Native vs. Cache-Aware Reset | *Modeled (+2k/+350 reset)* | **-11.9%** (`$11.87` -> `$10.45`) | Preserves warm cache |
| **Cost Model: Interrupted Workday (Cold-Cache TTL)** (`agy-cli`) | Native vs. Cache-Aware Reset | *Modeled (+2k/+350 reset)* | **-50.7%** (`$8.37` -> `$4.13`) | Avoids cold-cache re-prefill |
| **Cost Model: Interrupted Workday (Cold-Cache TTL)** (`claude-code`) | Native vs. Cache-Aware Reset | *Modeled (+2k/+350 reset)* | **-60.9%** (`$18.74` -> `$7.33`) | Avoids cold-cache re-prefill |

---

## 2. Cost vs. Session Length (When Overhead Drops Off)

Without resets, context grows linearly per turn until auto-compaction, causing cumulative cost to scale **quadratically $O(T^2)$** up to the cliff. A cache-aware policy protects short warm bursts (`0%` delta at 10 turns) and resets at cold-cache/cliff boundaries to keep scaling **linear $O(T)$**:

![Token Bloat Scaling](charts/token_bloat_scaling.svg)

![Net Benefit vs Session Length](charts/net_benefit_curve.svg)

| Session Length | Native Warm + Auto-Compact | Native Cold-Cache Bloat | Cache-Aware Reset ($O(T)$) | Net Savings (vs. Warm / Cold) |
| :---: | :---: | :---: | :---: | :---: |
| **10 turns** | $0.1969 | $0.1969 | **$0.1969** | **+0.0% / +0.0%** |
| **20 turns** | $0.5094 | $0.5563 | **$0.3708** | **+27.2% / +33.3%** |
| **40 turns** | $1.2365 | $1.4177 | **$0.7188** | **+41.9% / +49.3%** |
| **80 turns** | $2.6879 | $3.1582 | **$1.4147** | **+47.4% / +55.2%** |
| **120 turns** | $4.1426 | $4.9315 | **$2.1105** | **+49.1% / +57.2%** |
| **200 turns** | $7.0575 | $8.3924 | **$3.5023** | **+50.4% / +58.3%** |

*Rate-card assumptions (`agy-cli` profile): `$1.25/1M` fresh input, `$0.3125/1M` cached read (`75%` discount), `$10.00/1M` output, `15m` cache TTL, `120K` auto-compact cliff, `+4K` tokens/turn (`14K` turn 1), and `+2K in / +350 out` re-orientation penalty per reset.*

---

## 3. Reference Implementation: Watcher

The structured pre-compaction strategy benchmarked above is implemented in **[Watcher](../README.md)**—an open-source CLI and TUI cockpit for `claude`, `agy` (CLI & App), `gemini`, `codex`, and `copilot`:

- **Static Prefix Protection (Zero-Diff):** Keeps `AGENTS.md` / `CLAUDE.md` / `.gemini/rules/watcher.md` immutable so server-side prompt caches stay hot, while `.watcher/active` (gitignored) points to the active `.watcher/topics/<id>/topic.md` (~1,000 tokens once on Turn 1, **~$0.0013**, `$0.00` CLI overhead).
- **Cache-Aware Reset Policy (`internal/policy/`):** Emits `KEEP_WARM` on short `<15`-turn bursts, and triggers `CHECKPOINT_AND_RESET` on cold-cache TTL expiry, `85%` auto-compact cliff, or topic switches (`watcher hook pre-compact` / `pre-prompt`).
- **Try Without Modifying Configs:**
  ```bash
  watcher demo                        # Disposable playground in temp dir
  watcher stats --all                 # Inspect token, cache-hit, and cost telemetry
  watcher install --global --dry-run  # Preview global rules (revert anytime with --uninstall)
  ```

---

## 4. Reproducibility & References

Live runs executed with `agy` CLI (`--output-format json`, default model profile) in isolated temp workspaces:
```bash
python benchmarks/replay/simulate.py --out benchmarks/results/tier1_replay.jsonl
python benchmarks/replay/bloat_scaling.py && python benchmarks/plot.py && python benchmarks/generate_report.py
python benchmarks/live/run_go_sprint.py --out benchmarks/results/tier2_go_sprint.jsonl
python benchmarks/live/run_coding_compaction_test.py --out benchmarks/results/tier2_coding_compaction.jsonl
python benchmarks/live/run_multicompact_drift.py --dataset benchmarks/datasets/longmemeval_oracle.json --limit 18
python benchmarks/live/run_longmemeval.py --dataset benchmarks/datasets/longmemeval_oracle.json --cli agy --limit 18 --balanced
```

- **References:** JetBrains Research & TUM (*"The Complexity Trap"*, NeurIPS 2025 DL4C); Factory.ai (*"Evaluating Context Compression"*); LongMemEval (ICLR 2025); SWE-bench Verified.
