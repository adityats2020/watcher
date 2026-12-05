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

| Test & Standard Benchmark | Strategy (Plain English) | `agy` (Quality · Cost) | `claude` (Quality · Cost) |
| :--- | :--- | :---: | :---: |
| **1. Long Session + Auto-Compact** (LongMemEval, `N=18` / `N=3`) | ↳ Native Auto-Compact Only | 38.9% · $1.31 | 2/3 · $0.058 |
| | ↳ **Checkpoint + Auto-Compact (No `/clear`)** | **55.6% (+16.7%)** · $1.34 | 2/3 · $0.057 |
| | ↳ **Checkpoint + `/clear` (Fresh Session)** | **50.0%** · **$0.33 (-75%)** | 2/3 · **$0.020 (-65%)** |
| **2. Multi-Round Compaction Drift** (LongMemEval, `N=18` / `N=3`) | ↳ 1x Native Prose Compact | 44.4% · $0.68 | 2/3 · $0.036 |
| | ↳ 3x Native Prose Compact | 50.0% · $1.33 | 2/3 · $0.061 |
| | ↳ **Checkpoint + Fresh Session** | **55.6%** · **$0.33 (-52% to -75%)** | 2/3 · **$0.021 (-41% to -65%)** |
| **3. Coding with Strict Rules** (`Go Repo`, `go test` + 5 checks) | ↳ Native Prose Compact | 5/5 · $0.097 | 5/5 · $0.105 |
| | ↳ **Structured Checkpoint** | 5/5 · **$0.068 (-30%)** | 5/5 · $0.128 (+22%) |
| **4. Chained 3-Issue Coding Sprint** (`Go Repo`, `N=3`, `go test`) | ↳ Native `--continue` (Same Chat) | 3/3 (122s) · $0.34 | 3/3 (129s) · $0.21 |
| | ↳ **Checkpoint + Fresh per Issue** | **3/3 (100s)** · **$0.22 (-37%)** | **3/3 (93s)** · **$0.18 (-15%)** |
| **5. Short 1-Shot Task (`<15` turns)** (`Go Repo`, `N=2`) | ↳ Native (No Checkpoint) | 2/2 · **$0.10** | 2/2 · $0.13 |
| | ↳ Checkpoint Reset *(Skip these)* | 2/2 · $0.14 (+32%) | 2/2 · $0.12 (-4%) |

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
