![Watcher Hero Banner](assets/hero-banner.svg)

[![Go: 1.22](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square)](go.mod) [![TUI: Bubbletea](https://img.shields.io/badge/TUI-Bubbletea-FF5500?style=flat-square)](internal/ui/tui.go) [![Spec: MADR](https://img.shields.io/badge/Spec-MADR-E09F3E?style=flat-square)](SPEC.md) [![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-10B981?style=flat-square)](LICENSE)

**Stop hoarding 20 terminal tabs—or burning tokens to context rot.**  
A keyboard-first cockpit for AI coding CLIs with two views in one TUI: a **Topics & MADR Tree (`[1]`)** for zero-diff context switching and automatic tab grouping, plus a live **Active Sessions Hub (`[2]` / `watcher hub`)** to monitor and jump to any running agent window.

- **Agents:** Claude Code · Antigravity (`agy` CLI & App) · Gemini CLI · OpenAI Codex · GitHub Copilot
- **Multiplexers:** `wmux` · `cmux` · `Herdr` · `tmux` *(plus window jump for Windows Terminal, VS Code, Cursor, iTerm2, and Terminal.app)*

> **When to use it:** Built for **long features, incidents, and multi-thread workdays** that you come back to after a break. Skip Watcher for quick one-offs. See the [Benchmark Report](docs/BENCHMARK_REPORT.md) (work in progress).

#### Plain Terminal (PowerShell)
![Watcher PowerShell Demo](assets/powershell-watcher.gif)

#### Automatic Topic Grouping (`wmux`)
![Watcher wmux Demo](assets/wmux-watcher.gif)

### ⚡ 15-Second Test Drive (Zero Repo/Config Changes)
```bash
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/adityats2020/watcher/main/scripts/install.sh | sh
watcher demo
```
```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/adityats2020/watcher/main/scripts/install.ps1 | iex
watcher demo
```

### 📊 Measured So Far ([Benchmark Report](docs/BENCHMARK_REPORT.md), work in progress)
Coming back to a session after the prompt cache expired (real 62-minute break, [EvoCode-Bench](https://arxiv.org/abs/2605.24110), Claude Code + Sonnet 5.5, audited). Same session, both arms paused at the same point, at 6 sizes; note arm repeated 2–3×, resume 1–2×:

| Session size when you left | `--resume` | Note + new session | Note is | Tests after the pause |
| :---: | :---: | :---: | :---: | :---: |
| 62K | `$0.62` | `$0.55` | 10% cheaper | same |
| 89K | `$1.52` | `$1.43` | 6% cheaper | same |
| 160K | `$1.20` | `$0.97` | 19% cheaper | same |
| 194K | `$1.22` | `$0.78` | **36% cheaper** | same |
| 224K | `$1.89` | `$1.13` | **40% cheaper** | same |
| 278K | `$1.85` | `$1.14` | **39% cheaper** | same |

Cost = coming back plus the next round of work (averages of 1–3 runs from the same stopping point). Each size continues into a different round of the task, so compare across a row, not down the columns.

**In short:** `--resume` after an hour re-writes about the **whole conversation** into the cache (≈ `$0.39` per 100K tokens on Sonnet 5.5, `$0.78` on Opus 5.5); a note + fresh start re-writes only a small new session, whatever the size. In our runs the note was **36–40% cheaper from ~200K up and 19% at 160K**; below ~100K it's close to even. One Opus 5.5 check matched Sonnet. Starting fresh **without** a note failed every round after the break in 2 of 3 tasks (it lost track of how the project was built). Under an hour, just resume.

![Back after an hour? For big sessions, start fresh from a note](docs/charts/whole_round.png)

> ⚠️ **Disclaimer:** approximate figures from one tool (Claude Code) and one benchmark, mostly Sonnet 5.5; one Opus 5.5 check at 160K matched it (29% cheaper, vs 6–33% across the three Sonnet runs there). The repeated design covers one task so far. Interactive Claude Code already compacts sessions of 200K+ tokens on its own after ~54 min idle, so large savings there are not expected. Earlier single runs, their known problems and the pending tests are in the report.

---

## ⚡ The Problem: AI Sessions Are Ephemeral. Your Work Isn't.

Juggling 10–20 parallel threads (features, RFCs, incidents, migrations) across CLI agents breaks down in four ways:
1. **Terminal Tab Hoarding**: Keeping 15 terminal windows open for days because closing a tab means losing track of which session was doing what.
2. **Manual Folder Gymnastics (`mkdir` & `cd`)**: Creating dummy folders just so `claude --continue` or `agy --continue` doesn't mix your threads together—or running everything in one directory where `--resume` becomes an unsearchable graveyard of unnamed chats.
3. **The 4-Day Cold-Start Penalty**: Coming back to a thread after 4 days of meetings, resuming a 300-line chat session, and having to re-read the entire scrollback just to remember: *"What did we decide? What's done? What's still open?"*
4. **Quadratic Token Bleed Until Compaction & Context Rot**: Resuming a 40-turn session reloads 80,000+ tokens of dead ends and stale tool outputs on *every turn* ($O(T^2)$ cumulative growth until lossy auto-compaction caps it at an elevated $O(T)$ baseline), multiplying API costs while degrading model reasoning.

---

## 💎 Enter `watcher`: Shift from Ephemeral Sessions to Durable Topics

**`watcher`** gives you a single, keyboard-first terminal cockpit where **Topics** and **Subtopics** are the first-class unit of work.

| Capability | Raw CLI (`--resume` in folders) | **╰>·_╯ Watcher Cockpit** |
| :--- | :--- | :--- |
| **Parallel Threads in One Repo / Home Dir** | ❌ Collides in one flat session list or forces dummy `mkdir`/`cd` folders | ✅ **Unlimited Topics & Subtopics** (`watcher switch`) in the same directory |
| **Monitoring Live Parallel Agents** | ❌ Hunting across 15 tabs to see which agent is blocked or waiting | ✅ **Live Sessions Hub (`watcher hub`)** surfaces pending permissions, questions, and running commands with 1-key `Enter` jump |
| **Returning After 4 Days** | ❌ Dumped at the bottom of 400 lines of raw chat history | ✅ **Executive MADR Brief (`topic.md`)** + last messages preview on the right pane |
| **Resuming Past Sessions** | ⚠️ Must remember which directory you started it in | ✅ **Press `Enter` on any `🕒 Session`** under its topic to resume directly |
| **Token Cost & Context Hygiene** | ❌ $O(T^2)$ token bloat until compaction as sessions drag past 30 turns | ✅ **1-Phrase Checkpointing** distills decisions & tasks so new sessions start lean |
| **Switching Between AI Tools** | ❌ Locked to a single vendor's local SQLite/JSONL cache | ✅ **Cross-Agent Continuity** across `claude`, `agy`, `codex`, and `copilot` |
| **Git Repository Cleanliness** | ⚠️ Editing `AGENTS.md` / `CLAUDE.md` per task dirties `git status` | ✅ **100% Zero-Diff Steering** via gitignored `.watcher/active` pointer |

### 🤖 Supported AI Tools & Capabilities Matrix
All 4 CLIs receive full terminal handover, `$WATCHER_TOPIC_PATH` env injection, multiplexer grouping (`cmux`, `wmux`, `Herdr`, `tmux`), live `● LIVE` lock tracking, and 1-key session resumption (`Enter` / `r`):

| AI Tool | Workspace Steering (`watcher init`) | Global Rules (`install --global`) | Session Resume (`Enter` / `r`) | Live `statusLine` & Transcript Preview |
| :--- | :--- | :--- | :--- | :--- |
| **Claude Code (`claude`)** | ✅ `CLAUDE.md`, `AGENTS.md` | ✅ `~/.claude/rules/watcher.md`, `SKILL.md`, `settings.json` | ✅ `--resume <id>` / `--continue` | ✅ Full (`statusLine` + JSONL preview) |
| **Antigravity CLI (`agy`)** | ✅ `.gemini/rules/watcher.md`, `AGENTS.md` | ✅ `~/.gemini/antigravity/rules/watcher.md` | ✅ `--conversation <id>` / `--continue` | ✅ Full (`statusLine` + JSONL preview) |
| **Antigravity App (`agy-app`)** | ✅ `.gemini/rules/watcher.md`, `AGENTS.md` | ✅ `~/.gemini/antigravity/rules/watcher.md` | — *(GUI Conversation Pane)* | ✅ Token telemetry (`watcher stats`) |
| **OpenAI Codex (`codex`)** | ✅ `AGENTS.md` | ✅ `~/.codex/AGENTS.md`, `instructions.md`, `rules/watcher.rules` | ✅ `resume <id>` / `resume --last` | — *(No CLI `statusLine` hook)* |
| **GitHub Copilot (`copilot`)** | ✅ `.github/copilot-instructions.md`, `AGENTS.md` | — *(Uses repo instructions)* | ✅ `--resume <id>` / `--continue` | — *(No CLI `statusLine` hook)* |

---

## 🖥️ Inside the Cockpit

Launch `watcher` from **any project repository**—or directly from your **home directory (`~`)** as your personal engineering mission control. Switch between **Topics (`[1]`)** and the **Live Active Sessions Hub (`[2]`)** at any time:

### 1. Live Active Sessions Hub (`[2]` inside `watcher`, or `watcher hub`)
Track every running AI session in one live board—sorted by **🔐 Pending Permission → ❓ Pending Response → ⚙ Working (incl. child shell commands) → 💤 Idle** and grouped by topic. Arrow through with **`↑`/`↓`** and press **`Enter`** to jump straight to that session's multiplexer tab or OS window.
![Watcher Active Sessions Hub](assets/screenshot-session-hub.png)

### 2. Topic Hierarchy & Live MADR Knowledge Base Preview
![Watcher TUI Cockpit](assets/screenshot-cockpit.png)

### 3. Instant Session Transcript Preview & 1-Key Session Resumption (`Enter` / `r`)
![Watcher Session Transcript Preview & Resume](assets/screenshot-session-resume.png)

### Zero-Shortcut Ergonomics: One Unified Tree + Live Hub
Everything lives in a single navigable tree with a built-in **`[1] Topics │ [2] Hub`** switcher. You don't need to memorize keychords—just use **`↑`/`↓`** and press **`Enter`**:
- **Press `Enter` on `⚡ Open Active Sessions Hub...` (or `2`)** $\to$ Switches to the live **Active Sessions Hub**; press **`Enter`** on any running session to jump straight to its multiplexer tab or terminal/IDE window.
- **Press `Enter` on a Topic (`📁`)** $\to$ Expands its subtopics, collapsed `🕒 Sessions (N)` group, and markdown files.
- **Press `Enter` on `🚀 Launch AI Session...`** $\to$ Opens the Agent Launcher (`Claude Code`, `Antigravity agy`, `OpenAI Codex`, `GitHub Copilot`) and hands 100% of the terminal window to the agent.
- **Expand `🕒 Sessions (N)` & select any Session (`🕒`)** $\to$ Previews recent messages in the side pane; press **`Enter`** to focus a live session or immediately **resume** a past conversation (`agy --conversation <id>`, `claude --resume <id>`, `codex resume <id>`).
- **Press `Enter` on `➕ New Subtopic...` or `➕ Create New Topic...`** $\to$ Type a single name (e.g. `"OAuth2 PKCE Flow"`); Watcher auto-generates the slug and MADR template.
- **Press `t` to Cycle Themes** $\to$ Switches the UI & animated Butterfly-`W` (`> _`) logo across *Industrial Carbon*, *Amber Phosphor*, *Mineral Sage*, and *Hyperion Night*.

---

## 🧩 Best Pairing Terminal Multiplexers (Automatic Topic Grouping)

Watcher follows a **1-Primary-Multiplexer-Per-OS** architecture ([ADR-009](SPEC.md)). Whenever you launch multiple AI sessions for the same topic—or branch into a `↳ subtopic`—Watcher automatically groups those tabs under the parent topic in your multiplexer sidebar and switches focus to them:

| OS | Recommended Pairing | How Watcher Integrates |
| :--- | :--- | :--- |
| **macOS** | [**`cmux`**](https://github.com/manaflow-ai/cmux) | Groups root topics & `↳ subtopics` into collapsible `workspace-group` sections via Unix socket IPC |
| **Windows** | **`wmux`** | Creates per-topic sidebar Workspaces with per-session Surfaces (tabs) and Win32 cross-window focus |
| **Linux / WSL2** | [**`Herdr`**](https://github.com/herdrdev/herdr) | Groups per-topic `spaces`, grouped tab bars, and live agent monitoring |
| **Linux / macOS / POSIX** | **`tmux`** (and **`Zellij`**) | Dedicated `=<topic>` sessions with grouped windows and sub-5ms `watcher statusline` |

### Windows — `wmux` (Topic Workspaces & Live Statusline)
![Watcher paired with wmux on Windows](assets/screenshot-wmux.png)

### Linux / WSL2 — `Herdr` (Grouped Topic Spaces, Tabs & Agent Monitor)
![Watcher paired with Herdr on Linux/WSL2](assets/screenshot-herdr.png)

### Linux / WSL2 — `tmux` (Per-Topic Session Windows & Sub-5ms Statusline)
![Watcher paired with tmux on Linux/WSL2](assets/screenshot-tmux.png)

---

## 🔄 How the Zero-Diff Steering Loop Works

```mermaid
flowchart LR
    subgraph Cockpit["1. Watcher TUI Cockpit"]
        SELECT["Select Topic or Subtopic"]
        POINTER[".watcher/active -> topics/(topic-id)"]
    end

    subgraph Agents["2. Full-Terminal AI Session"]
        LAUNCH["Claude | Antigravity agy | Gemini | Codex | Copilot"]
        STATUS["Live Statusline Bar\n📌 topic │ ⚡ 2 chk │ ⚠️ Ctx 48%"]
    end

    subgraph Memory["3. Evergreen Knowledge Base"]
        CHECKPOINT["Say 'checkpoint' in chat"]
        MADR["Updates topic.md\nGoals • MADRs • [x] Tasks • History"]
    end

    SELECT --> POINTER --> LAUNCH
    LAUNCH --> STATUS --> CHECKPOINT --> MADR
    MADR -.->|Next session starts fresh with full context| SELECT
```

### Live Statusline Hints Inside `agy` & `claude`
When you run `watcher install --global`, Watcher wires a live telemetry status bar directly into **Antigravity CLI (`agy`)** and **Claude Code (`claude`)**:
```text
╰>·_╯ WATCHER │ 📌 auth-system (Authentication Overhaul) │ ⚡ 2 chk │ 💡 Say "checkpoint" to save progress • "subtopic <name>" to branch
```
As your context window fills up, Watcher automatically nudges you before token costs spike:
```text
╰>·_╯ WATCHER │ 📌 auth-system (Authentication Overhaul) │ ⚡ 2 chk │ 🔥 Ctx 68% — type "checkpoint" then /clear to save tokens!
```

---

## 🚀 60-Second Quickstart

### 🧪 Zero-Risk Test Drive (`watcher demo`)
Want to explore Watcher **without modifying your existing repositories or global AI CLI configs** (`~/.claude`, `~/.gemini`, `~/.codex`)?
```bash
watcher demo
```
`watcher demo` creates a disposable Git + Watcher playground in your OS temp directory pre-populated with sample topics, subtopics, MADRs, and session previews, launches the TUI, and cleans itself up when you quit.
- All workspace steering files (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.gemini/rules/watcher.md`, `.github/copilot-instructions.md`) and multiplexer grouping work inside the demo folder.
- **Note**: Live `statusLine` telemetry in `agy` / `claude` requires global config (`watcher install --global`), so it is skipped in demo mode unless you have already installed global rules.
- Pass `watcher demo --keep` to preserve the temp directory after exiting (its path is printed so you can `cd` in and test CLI commands like `watcher status` or `watcher switch`).
- Pass `watcher demo --no-tui` to scaffold the playground and print its path without immediately opening the TUI.

### 1. Install
Download a prebuilt binary (no Go required), install with Go, or build from source:

- **Option A — Prebuilt Binary (Fastest, no Go required):**  
  Download the latest archive for macOS, Linux, or Windows from [GitHub Releases](https://github.com/adityats2020/watcher/releases) and place `watcher` (or `watcher.exe`) on your `PATH`.

```bash
# Option B: Go install (requires Go 1.22+)
go install github.com/adityats2020/watcher/cmd/watcher@latest

# Option C: Build from source
git clone https://github.com/adityats2020/watcher.git
cd watcher
go install ./cmd/watcher

# Preview exact files touched before modifying global configs (~/.claude, ~/.gemini, ~/.codex)
watcher install --global --dry-run

# Install global steering rules & statusline integration (revert anytime with --uninstall)
watcher install --global
```

### 2. Launch the Cockpit or Live Sessions Hub Anywhere
Run `watcher` in any Git repository—or in your home folder (`~`) to manage multi-project threads—or open the live Active Sessions Hub directly:
```bash
watcher          # Topics Cockpit + [2] Active Sessions Hub
watcher hub      # Open live Active Sessions Hub directly (--once / --json for CLI)
```

### 3. Speak Naturally Inside Your AI Sessions
Because your agents read `.watcher/active/topic.md` automatically, you never have to leave your chat or memorize CLI flags:
- 💬 ***"Let's checkpoint our progress"*** $\to$ The agent updates `topic.md`, checks off completed `- [x]` tasks, records new MADR architectural decisions, and appends a row to the Checkpoint History table.
- 💬 ***"Create a subtopic for Redis rate limiting"*** $\to$ The agent runs `watcher topic new "Redis Rate Limiting" --parent <active-topic>`.
- 💬 ***"Switch to topic latency-postmortem"*** $\to$ The agent runs `watcher switch latency-postmortem` with zero git diff.

---

> **Under the Hood:** Subcommands (`watcher checkpoint`, `watcher switch`, `watcher topic new`, `watcher stats`, `watcher hook`) are documented in [AGENTS.md](AGENTS.md) for your AI agents to invoke automatically—you only need `watcher` (TUI), `watcher hub`, `watcher demo`, and `watcher install --global`.

### 👥 Team Rollout & Git Hygiene
- **Commit `topic.md`, optional `sessions.jsonl`**: `.watcher/topics/*/topic.md` is clean Markdown designed for PR reviews and cross-engineer handoffs. If parallel branches generate noisy `sessions.jsonl` diffs, add `.watcher/topics/**/sessions.jsonl` to `.gitignore` while keeping `topic.md` tracked.
- **Cross-Surface Handoffs**: An architect using **Antigravity App** can record MADRs in `.watcher/active/topic.md`, and a teammate using **Claude Code** or **`agy` CLI** inherits the exact constraints on turn 1 with zero copy-pasting.

---

## 🎯 Real-World Use Cases

1. **Parallel Workstreams in a Single Repo**: Juggling *Auth Refactor*, *Webhook Retries*, *Prod Latency Investigation*, and *Flaky Tests* inside the same repository root without turning `--resume` into an unnamed soup of 30 mixed sessions.
2. **Multi-Day Features Without Context Rot**: Saying `"checkpoint"` at milestones distills MADR decisions and `[x]` progress into `topic.md`, so tomorrow's session starts crisp in ~1,500 tokens instead of replaying 100k+ tokens of dead-end debugging.
3. **Mid-Feature Tangents & Rabbit Holes (`Subtopics`)**: Saying `"subtopic Redis TLS Timeout"` branches a focused child topic when an unexpected bug pops up mid-task—keeping your main thread's context window clean while automatically grouping both tabs together in `cmux`, `wmux`, `Herdr`, or `tmux`.
4. **Multi-Agent Tag-Teaming**: Scoping architecture and MADRs in **Claude Code**, handing implementation of a subtopic to **Antigravity (`agy`)** or **OpenAI Codex**, and running a review pass in **GitHub Copilot**—all sharing the exact same `topic.md` decisions and history.
5. **Home-Directory (`~`) Mission Control for Staff+ & EMs**: Running `watcher` from `~` to organize cross-repo RFC reviews, architecture critiques, roadmap/headcount planning, and vendor evaluations that don't belong inside any single code repository.
6. **Live Incident Response & Post-Mortems**: Creating an incident topic where hypotheses, ruled-out causes, and mitigations are checkpointed as you debug—leaving you with a ready-made chronological post-mortem the moment the incident closes.
7. **Async PR Review Cycles Days Later**: Moving a topic into **`🗄️ Archived`** (`a`) once a PR is opened, then restoring it days later when review comments arrive so the agent immediately remembers *why* every architectural trade-off was made.
8. **Team Handoffs & Git-Tracked Architectural Memory**: Committing `.watcher/topics/` to Git so teammates (and their AI agents on different machines) inherit the exact MADR constraints, completed tasks, and checkpoint timeline instead of losing context inside one laptop's `~/.claude/` cache.

---

## ❓ FAQ

### "Can't I just keep my context in a folder and use `claude --resume`?"
**Yes—for a single task in an isolated folder over an afternoon, `cd folder && claude --resume` works great.** Plain folders start breaking down when you work across days, weeks, or shared repositories:
1. **Plain folders make *you* the file clerk.** You have to `mkdir`, `cd`, invent a `NOTES.md` layout, remember where you put things, and clean up `~/scratch/` graveyards yourself. Even in `~`, manual folders turn into flat sprawl with no hierarchy or preview. Watcher is **self-managed**: type a single name (or say `"subtopic ..."` in chat) and it handles slugging, MADR templates, nesting, session binding, and one-key archiving (`a`) automatically.
2. **You can't `mkdir` a new folder for every task inside one repo.** Multiple parallel threads (features, bug investigations, RFCs) share the same repo root, turning folder-level `--resume` into one flat, unnamed list of mixed sessions.
3. **Raw scrollback—and manual `NOTES.md` discipline—breaks down under deadline pressure.** `--resume` replays every dead end and 500-line stack trace, triggering context rot and quadratic token bloat. And while you *can* hand-roll a `PLAN.md` and remember to update it before `/clear`, Watcher turns that habit into ambient infrastructure: automatic turn-1 orientation, live context-window nudges, and distilled MADR checkpoints.
4. **Local CLI session caches lock you into one AI tool on one laptop.** You can't easily hand a `~/.claude/` session off to `agy`, `codex`, `gemini`, or a teammate. `.watcher/topics/` is vendor-neutral Markdown you can read, search, and commit to Git.
5. **Automation & multiplexer hygiene.** Watcher keeps `AGENTS.md`/`CLAUDE.md` zero-diff and automatically organizes open tabs across `cmux`, `wmux`, `Herdr`, and `tmux`.

### "Why not just use a separate `git worktree` per task?"
`git worktree` is great when you need simultaneous, conflicting edits to tracked source files on disk—and Watcher works cleanly inside worktrees too. But creating a full worktree for every bug investigation, sub-problem, architecture review, or PR follow-up forces you to duplicate `node_modules`, build caches, `.env` files, and port bindings. Switching topic context in Watcher updates a single gitignored pointer (`.watcher/active`) in `<5ms` with zero disk duplication.

### "Does Watcher wrap my AI CLI in a proxy or add terminal latency?"
**No.** Watcher obeys a strict **Full Terminal Handover** invariant: once you pick an agent and topic, Watcher updates `.watcher/active`, exits Bubbletea cleanly (`tea.Quit`), and hands raw `Stdin`/`Stdout`/`Stderr` directly to the underlying CLI (`claude`, `agy`, `gemini`, `codex`, `copilot`). There is no PTY middleware, zero keystroke latency, and 100% native terminal rendering.

### "Does switching topics dirty `git status` by rewriting `AGENTS.md` or `CLAUDE.md`?"
**Never.** `AGENTS.md`, `CLAUDE.md`, and `.gemini/rules/watcher.md` stay 100% static once initialized and simply instruct agents to read `.watcher/active/topic.md` (or `$WATCHER_TOPIC_PATH`). Switching topics only updates the gitignored `.watcher/active` symlink/junction, keeping `git diff` completely clean.

### "When do I NOT need Watcher?"
Skip Watcher for quick one-off terminal questions, single-turn shell scripts, or standalone throwaway directories where you will never return after closing the terminal.

---

## 📄 Documentation & Architecture

- [**Benchmark Report (`docs/BENCHMARK_REPORT.md`)**](docs/BENCHMARK_REPORT.md) — Resume vs. note after the prompt cache expires: method, audited results, pending tests, and how to reproduce.
- [**Native Token Optimization Audit (`docs/NATIVE_TOKEN_OPTIMIZATION.md`)**](docs/NATIVE_TOKEN_OPTIMIZATION.md) — How `agy` CLI, Antigravity App, and Claude Code handle caching, compaction, and TTLs.
- [**Technical Specification (`SPEC.md`)**](SPEC.md) — Data schemas, zero-diff symlink/junction architecture, and session transcript sync engine.
- [**UX & Visual Design System (`docs/UX_DESIGN_SPEC.md`)**](docs/UX_DESIGN_SPEC.md) — Color palettes, component layout, and TUI ergonomics.
- [**Agent Protocol (`AGENTS.md`)**](AGENTS.md) — Workspace steering rules and codebase map.

## 📜 License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE) for details.
