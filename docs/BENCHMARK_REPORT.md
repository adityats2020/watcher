# Watcher Benchmark Report

Evaluating **Watcher** (`watcher + agy` and `watcher + claude-code`) against native prompt caching and compaction, structured after **JetBrains Research (*"The Complexity Trap"*, NeurIPS 2025 DL4C)** and **Factory.ai (*"Evaluating Context Compression"*)**.

All data below comes from **neutral, reproducible benchmarks and cost models** (no private user session logs). Published trajectory baselines (**SWE-agent / OpenHands**: `16–35` turns/issue, up to `64+` on complex tasks; **JetBrains**: `~84%` of context is tool output).

---

## 1. Headline Benchmark Summary

| Benchmark / Workload | Setup Compared | Quality / Pass Rate | Token & Cost Delta | Takeaway |
| :--- | :--- | :---: | :---: | :--- |
| **Chained 3-Issue Go Sprint** (`go test` graded) | `agy --continue` vs. `watcher + agy` | **3/3** vs. **3/3** | **-26.2%** fresh input (`122s` -> `100s`) | Flat context & 1.2x faster across chained issues |
| **LongMemEval** (18 tasks, 6 memory categories) | `agy` full history vs. `watcher + agy` | **44.4%** vs. **44.4%** (tie) | **-35.2%** input tokens (`326.3k` -> `211.6k`) | Zero accuracy loss with 35% fewer input tokens |
| **Compaction Ablation** (6 `multi-session` tasks) | `new_session` / `post_compact` / `watcher` | **0/6** vs. **2/6** vs. **3/6** | ~`12–13k` input/task | Pre-compaction `topic.md` avoided `8 days -> 5 days` prose corruption |
| **1-Shot Short Burst** (`SWE-bench_Verified`, N=3) | `agy` vs. `watcher + agy` | *Ungraded (no Docker)* | **+25.5%** input overhead | **Boundary:** skip Watcher on short `<15`-turn 1-shots |
| **Cost Model: Continuous Sprint (Warm Cache)** (`agy-cli`) | Native vs. `watcher + agy-cli` | *Modeled (+2k/+350 reset)* | **-17.1%** (`$7.05` -> `$5.84`) | Preserves warm cache |
| **Cost Model: Continuous Sprint (Warm Cache)** (`claude-code`) | Native vs. `watcher + claude-code` | *Modeled (+2k/+350 reset)* | **-11.9%** (`$11.87` -> `$10.45`) | Preserves warm cache |
| **Cost Model: Interrupted Workday (Cold-Cache TTL)** (`agy-cli`) | Native vs. `watcher + agy-cli` | *Modeled (+2k/+350 reset)* | **-50.7%** (`$8.37` -> `$4.13`) | Avoids cold-cache re-prefill |
| **Cost Model: Interrupted Workday (Cold-Cache TTL)** (`claude-code`) | Native vs. `watcher + claude-code` | *Modeled (+2k/+350 reset)* | **-60.9%** (`$18.74` -> `$7.33`) | Avoids cold-cache re-prefill |

> **Watcher Base Cost (No Reset Invoked):** Static steering + fresh `topic.md` adds **~1,000 tokens once** on Turn 1 (**~$0.0013** at `agy` rates), cached on subsequent turns. `watcher` CLI itself makes **0 LLM calls ($0.00)**.

---

## 2. Cost vs. Session Length (When Overhead Drops Off)

Without periodic resets, context grows linearly per turn until auto-compaction, causing cumulative cost to scale **quadratically $O(T^2)$** up to the cliff. Watcher's `KEEP_WARM` policy protects short bursts (`0%` delta at 10 turns) and resets at cold-cache/cliff boundaries to keep scaling **linear $O(T)$**:

![Token Bloat Scaling](charts/token_bloat_scaling.svg)

![Net Benefit vs Session Length](charts/net_benefit_curve.svg)

| Session Length | Native Warm + Auto-Compact | Native Cold-Cache Bloat | `watcher + agy` ($O(T)$ Reset) | Net Savings vs. Cold Bloat |
| :---: | :---: | :---: | :---: | :---: |
| **10 turns** | $0.1969 | $0.1969 | **$0.1969** | **+0.0%** |
| **20 turns** | $0.5094 | $0.5563 | **$0.3708** | **+33.3%** |
| **40 turns** | $1.2365 | $1.4177 | **$0.7188** | **+49.3%** |
| **80 turns** | $2.6879 | $3.1582 | **$1.4147** | **+55.2%** |
| **120 turns** | $4.1426 | $4.9315 | **$2.1105** | **+57.2%** |
| **200 turns** | $7.0575 | $8.3924 | **$3.5023** | **+58.3%** |

---

## 3. Reproducibility & References

```bash
# Tier 1 ($0 Cost Model & Charts)
python benchmarks/replay/simulate.py --out benchmarks/results/tier1_replay.jsonl
python benchmarks/replay/bloat_scaling.py
python benchmarks/plot.py
python benchmarks/generate_report.py

# Tier 2 Live Canaries (using your agy / claude CLI)
python benchmarks/live/run_go_sprint.py --out benchmarks/results/tier2_go_sprint.jsonl
python benchmarks/live/run_longmemeval.py --dataset benchmarks/datasets/longmemeval_oracle.json --cli agy --limit 18 --balanced
```

- **References:** JetBrains Research & TUM (*"The Complexity Trap"*, NeurIPS 2025 DL4C); Factory.ai (*"Evaluating Context Compression"*); LongMemEval (ICLR 2025); SWE-bench Verified.
