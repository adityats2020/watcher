# Native Token Optimization Audit: Antigravity (`agy` CLI vs. Antigravity App) & Claude Code

This document details how **Google Antigravity (`agy` CLI)**, **Antigravity App / IDE**, and **Claude Code** optimize token usage natively, where their prompt caching and compaction mechanisms succeed, and where **Watcher** provides measurable cost and quality improvements.

---

## 1. Executive Comparison Matrix

| Dimension | Antigravity CLI (`agy`) | Antigravity App / IDE | Claude Code (`claude`) |
| :--- | :--- | :--- | :--- |
| **Primary Interface** | Terminal TUI / headless CLI | Desktop Electron app / VS Code IDE | Terminal TUI / headless CLI (`claude -p`) |
| **Prompt Caching** | Automatic prefix caching (logged as `cache_read_tokens` in `transcript.jsonl`) | Same core prefix caching (`cache_read_tokens` in `transcript.jsonl`) | Explicit/automatic prefix breakpoints (`cache_read_input_tokens` ~90% discount, `cache_creation_input_tokens` ~1.25x write) |
| **Cache TTL** | Sliding ~15 min window (empirical idle-gap threshold) | Sliding ~15 min window | 5 min default (1 hr extended option) |
| **Context Compaction** | Auto-compact (`CHECKPOINT` summary around ~120K–250K tokens) & manual `/compact [focus]` | Per-conversation compaction + structured **Artifacts** & **Knowledge Items** | Auto-compact (default ~400K on 1M models via `CLAUDE_CODE_AUTO_COMPACT_WINDOW`) & manual `/compact`, `/clear` |
| **Static Prefix Anchors** | `AGENTS.md`, `GEMINI.md`, `.gemini/rules/*.md` | Workspace rules, `.agents/rules/`, `SKILL.md` | `CLAUDE.md` |
| **Telemetry Format** | `~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript.jsonl` | `~/.gemini/antigravity/brain/<id>/.system_generated/logs/transcript.jsonl` | `~/.claude/projects/<encoded-root>/<session-id>.jsonl` & `claude -p --output-format json` |
| **Built-in Isolation** | `/btw` (tangent isolation), `/fork`, `/rewind`, `/context` | Parallel conversation threads, subagents, artifacts | Subagents for research/exploration, `/context`, `/usage`, `/clear` |

---

## 2. Antigravity CLI (`agy`) vs. Antigravity App / IDE

### Shared Core Telemetry Schema
Both `agy` CLI and the Antigravity App emit identical per-turn token receipts in `transcript.jsonl` on every `PLANNER_RESPONSE` step:
```json
{
  "step_index": 1,
  "source": "MODEL",
  "type": "PLANNER_RESPONSE",
  "status": "DONE",
  "created_at": "2026-12-03T03:07:57Z",
  "input_tokens": 16180,
  "cache_read_tokens": 0,
  "output_tokens": 595
}
```
- **`input_tokens`**: Uncached prompt tokens processed on this turn (first turn, new user messages, new tool results, or full re-prefill after a cache miss/expiry).
- **`cache_read_tokens`**: Prefix tokens served from the KV prompt cache at a discounted rate.
- **`output_tokens`**: Generated response + tool call tokens.

### How Antigravity App Differs from `agy` CLI
1. **Artifacts & Plans**: Antigravity App materializes implementation plans, walkthroughs, and diffs into `.gemini/antigravity/brain/<conv-id>/` artifacts rather than keeping all intermediate reasoning inline in chat.
2. **Knowledge Items & Rules**: Persistent rules and skills are injected cleanly into the static system prefix, avoiding repeated user explanations.
3. **Subagent Context Isolation**: Heavy research or browser work runs in subagents with isolated context windows, returning concise summaries to the parent conversation.
4. **Where Antigravity App Still Leaks Context**:
   - Artifacts are **conversation-scoped** (bound to `<conv-id>`), not a git-tracked, hierarchical cross-tool Knowledge Base.
   - Switching to `agy` CLI, Claude Code, or Codex CLI leaves Antigravity App's conversation artifacts behind.
   - Returning to a long-running conversation after cache TTL expiry still re-prefills stale conversational turns unless the user manually starts a fresh conversation anchored on a summary.

---

## 3. Claude Code (`claude`) Token Mechanics

Claude Code relies heavily on Anthropic's prefix prompt caching:
- **Exact Prefix Matching**: System prompt + `CLAUDE.md` + tool definitions + prior turns form a strict prefix. Any mutation near the top invalidates the entire downstream cache.
- **Asymmetric Cache Pricing**:
  - `cache_creation_input_tokens`: ~1.25x base input price (5m TTL) or ~2.0x (1h TTL).
  - `cache_read_input_tokens`: ~0.10x base input price (90% discount).
- **Compaction Trade-off**:
  - Manual `/compact` or auto-compact summarizes older turns, which **rewrites the conversation prefix**, causing an immediate cache write + partial cache miss on the next turn.
  - Unstructured constraints given mid-chat can be lost during lossy summarization unless persisted in `CLAUDE.md` or `.watcher/active/topic.md`.

---

## 4. Where Native Optimizations Fail (and Where Watcher Wins)

| Failure Mode | What Happens Natively | How Watcher Fixes It |
| :--- | :--- | :--- |
| **1. Cold-Cache Resume** | User steps away >15–25 min (meeting, lunch, next day). Next prompt re-prefills 80K–150K stale tokens at 1.0x uncached price. | Watcher's `pre-prompt` hook detects `idle_gap > CacheTTL` and recommends `watcher checkpoint` + `/clear`, reloading only ~1.5K tokens of `topic.md` (**70–95% input savings**). |
| **2. Lossy Auto-Compact Cliff** | Session hits ~120K–250K (`agy`) or ~400K (`claude`). Auto-compact fires mid-task, dropping exact file paths, MADR rationale, or edge-case constraints. | Watcher's `PreCompact` hook & `85%` cliff guardrail record structured MADR decisions and checklist state into `topic.md` *before* compaction/reset. |
| **3. Multi-Topic Context Pollution** | Developer switches from Bug A to Feature B in the same terminal session, dragging Bug A's files and tool logs into every turn of Feature B. | `watcher switch <topic>` updates `.watcher/active` (gitignored junction) with **zero diff** to `AGENTS.md` / `CLAUDE.md`, keeping the static prefix cacheable while isolating topic state. |
| **4. Cross-Tool Handoff** | Planning in Antigravity App -> implementing in `claude` or `agy` CLI forces re-explaining the entire architecture from scratch. | `.watcher/topics/<id>/topic.md` is tool-agnostic and git-tracked, giving any agent instant structured orientation in <1.5K tokens. |
| **5. When NOT to Reset (Anti-Pattern)** | Naive "clear every 10 turns" destroys a warm 90%-discounted prefix cache during a fast continuous sprint. | Watcher's `internal/policy/` returns `KEEP_WARM` during short warm bursts, only resetting at high-ROI boundaries. |
