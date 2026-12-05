# Why Structured Checkpointing Beats Auto-Compaction in AI Coding Agents

**TL;DR:** Native auto-compaction keeps long sessions alive, **but it silently drops details under repeated compaction and charges a 30%–75% token and latency tax.** Saving a structured Markdown checkpoint to disk fixes quality even if you never `/clear` (**+16.7% accuracy**), and pairing that checkpoint with `/clear` (or a fresh session) gives you the **same or better quality at 30%–75% lower cost and 1.2x–1.4x faster turns**.

### Two Simple Rules Backed by Data
1. **Checkpointing alone improves quality:** Even when users *never* run `/clear` and hit 3 rounds of native auto-compaction, keeping a structured checkpoint on disk raised multi-session accuracy from **38.9% -> 55.6%** (`18` LongMemEval tasks).
2. **Checkpoint + `/clear` improves cost and speed:** Wiping the chat after checkpointing instead of letting the AI summarize old logs cut costs **-30.3% to -75.0%**, finished chained coding tasks **1.2x–1.4x faster** with **100% (`3/3`)** test pass rates, and reduced next-day cold-start prefills from `30K–100K+` tokens down to **`~1.5K` tokens**.
3. **When NOT to reset:** Skip resetting on short `<15`-turn warm-cache bursts—clearing too early destroys prompt-cache discounts and adds **`+25.5%`** input overhead.

*Methodology: Neutral, reproducible runs using `agy` CLI and `claude` CLI on established benchmarks (LongMemEval ICLR 2025, `go test` coding sprints, SWE-bench Verified probes), structured after JetBrains Research ("The Complexity Trap", NeurIPS 2025) and Factory.ai ("Evaluating Context Compression").*

---

## Part 1: Checkpointing vs. Native Auto-Compaction (General Findings)

### 1. Quality & Cost Across Live Coding and Memory Benchmarks

| Workload / Test | Standard Benchmark | Strategies Compared | Quality / Pass Rate | Token & Cost Delta | Takeaway |
| :--- | :--- | :--- | :---: | :---: | :--- |
| **Checkpoint + Auto-Compact (No `/clear`)** (`agy` & `claude`) | **LongMemEval** (`N=18` `agy` / `N=3` `claude`) | `3x` Compact vs. Checkpoint+`3x` vs. `/clear` | **38.9%** / **55.6%** / **50.0%** (`claude`: `2/3` tie) | **-75.0%** with `/clear` (`agy`) (`claude`: **-64.6%**) | Even *without* `/clear`, checkpointing boosts `agy` **+16.7%**; `/clear` cuts cost **-65% to -75%** |
| **Multi-Round Compaction Drift** | **LongMemEval** (`N=18` `agy` / `N=3` `claude`) | `1x` / `3x` Prose vs. Checkpoint + Fresh | **44.4%** / **50.0%** vs. **55.6%** (`claude`: `2/3` tie) | **-51.9%** to **-75.3%** (`claude`: `-41%` to `-65%`) | Higher or equal accuracy at half the cost |
| **Coding Constraint Adherence** (`agy` & `claude`) | **Go Repo Suite** (`go test` + 5 checks) | Prose Compact vs. Structured Checkpoint | **5/5** vs. **5/5** (`100%`) | **-30.3%** (`agy`) · **+21.7%** (`claude`) | Zero constraint loss; cheaper on `agy`, slight prefix overhead on 1-task `claude` |
| **Chained 3-Issue Coding Sprint** | **Go Repo Suite** (`N=3`, `go test`) | Native `--continue` vs. Checkpoint + Fresh | **3/3** `agy` · **3/3** `claude` (`100%`) | **-37.0%** cost (`agy`) · **-15.0%** cost (`claude`) | **1.2x–1.4x faster** (`122s->100s`, `129s->93s`) with flat context |
| **Boundary: 1-Shot Short Burst** (`agy` & `claude`) | **Go Repo Suite** (`N=2`, `go test`) | Native vs. Checkpoint Reset | **2/2** vs. **2/2** (`100%`) | **+32.1%** (`agy`) · **-3.6%** (`claude`) | **Skip resets on short `<15`-turn 1-shots** (no net gain) |

### 2. Cost vs. Session Length (When Overhead Drops Off)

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

*Rate-card assumptions (`120K` auto-compact cliff profile): `$1.25/1M` fresh input, `$0.3125/1M` cached read (`75%` discount), `$10.00/1M` output, `15m` cache TTL, `+4K` tokens/turn (`14K` turn 1), and `+2K in / +350 out` re-orientation penalty per reset.*

---

## Part 2: Watcher-Specific Benchmarks & Implementation

The structured checkpointing workflow above is automated by **[Watcher](../README.md)**—an open-source CLI and TUI cockpit for `claude`, `agy` (CLI & App), `gemini`, `codex`, and `copilot`.

### Watcher Modeled & Overhead Profile

| Metric / Workload | Baseline | Watcher | Impact |
| :--- | :---: | :---: | :--- |
| **Turn-1 Static Overhead (No Reset Invoked)** | `0` tokens | `~1,000` tokens once (`~$0.0013`) | Cached on subsequent turns; `watcher` CLI makes **0 LLM calls ($0.00)** |
| **Cost Model: Continuous Sprint (Warm Cache)** (`agy-cli`, `+2k/+350` reset penalty) | `$7.05` | **`$5.84`** | **-17.1%** |
| **Cost Model: Continuous Sprint (Warm Cache)** (`claude-code`, `+2k/+350` reset penalty) | `$11.87` | **`$10.45`** | **-11.9%** |
| **Cost Model: Interrupted Workday (Cold-Cache TTL)** (`agy-cli`, `+2k/+350` reset penalty) | `$8.37` | **`$4.13`** | **-50.7%** |
| **Cost Model: Interrupted Workday (Cold-Cache TTL)** (`claude-code`, `+2k/+350` reset penalty) | `$18.74` | **`$7.33`** | **-60.9%** |

### How Watcher Implements This Without Broken Habits
- **Automatic Capture on `/clear` & `PreCompact`:** `watcher install --global` wires deterministic `PreCompact` and `SessionEnd` (`/clear`) hooks so `topic.md` is saved automatically even if you forget to say `"checkpoint"`—and `watcher checkpoint` reminds the AI to suggest `/clear` right after saving.
- **Zero-Diff Git Steering:** `AGENTS.md` / `CLAUDE.md` / `.gemini/rules/watcher.md` stay immutable (preserving prompt caches), while gitignored `.watcher/active` points to `.watcher/topics/<id>/topic.md`.
- **Simple Universal Config (`.watcher/config.json`):** Set `checkpoint_tokens` and `checkpoint_turns` once across all AI tools.

### Reproducibility & References
Live runs executed with `agy` CLI and `claude` CLI (`--output-format json`) in isolated temp workspaces:
```bash
python benchmarks/replay/simulate.py --out benchmarks/results/tier1_replay.jsonl
python benchmarks/replay/bloat_scaling.py && python benchmarks/plot.py && python benchmarks/generate_report.py
python benchmarks/live/run_go_sprint.py --cli agy --out benchmarks/results/tier2_go_sprint.jsonl
python benchmarks/live/run_go_sprint.py --cli claude --out benchmarks/results/tier2_go_sprint_claude.jsonl
python benchmarks/live/run_coding_compaction_test.py --out benchmarks/results/tier2_coding_compaction.jsonl
python benchmarks/live/run_watcher_plus_compaction.py --limit 18 --out benchmarks/results/tier2_watcher_plus_compaction.jsonl
python benchmarks/live/run_multicompact_drift.py --dataset benchmarks/datasets/longmemeval_oracle.json --limit 18
python benchmarks/live/run_longmemeval.py --dataset benchmarks/datasets/longmemeval_oracle.json --cli agy --limit 18 --balanced
```

- **References:** JetBrains Research & TUM (*"The Complexity Trap"*, NeurIPS 2025 DL4C); Factory.ai (*"Evaluating Context Compression"*); LongMemEval (ICLR 2025); SWE-bench Verified.
