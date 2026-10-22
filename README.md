<div align="center">

<img src="assets/logo.png" alt="Watcher Logo" width="180" />

# ◈ watcher

### **Mission Control for Parallel AI Threads.**

**Stop hoarding 20 terminal tabs out of fear of losing a session.**  
Organize every **Claude Code**, **Antigravity (`agy`)**, **Gemini CLI**, **OpenAI Codex**, and **GitHub Copilot** thread into an evergreen, resumable, zero-diff Knowledge Base.

[![Go Version](https://img.shields.io/badge/Go-1.22+-00ADD8?style=flat-square&logo=go)](https://go.dev)
[![TUI](https://img.shields.io/badge/TUI-Bubbletea_%2B_Lipgloss-7C3AED?style=flat-square)](#)
[![Agents](https://img.shields.io/badge/Agents-Claude_%7C_Antigravity_%7C_Gemini_%7C_Codex_%7C_Copilot-06B6D4?style=flat-square)](#)
[![License: MIT](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

<br />

<img src="assets/hero-banner.svg" alt="Watcher Hero Banner" width="100%" />

</div>

---

## ⚡ The Problem: AI Sessions Are Ephemeral. Your Work Isn't.

If you are a **Staff Engineer, Engineering Manager (SDM), Tech Lead, Architect, or AI Power User**, your day doesn't look like sitting in a single package writing one feature from start to finish.

Your reality is **constant context-switching across 10–20 parallel threads**:
- Reviewing 3 cross-team RFCs and architecture proposals
- Investigating a production latency spike or post-mortem
- Q4 roadmap, headcount, or strategy planning
- Prototyping a new auth flow while unblocking a teammate on a database migration

Today, running CLI agents across those threads forces you into a broken workflow:
1. **Terminal Tab Hoarding**: Keeping 15 terminal windows open for days because closing a tab means losing track of which session was doing what.
2. **Manual Folder Gymnastics (`mkdir` & `cd`)**: Creating dummy folders just so `claude --continue` or `agy --continue` doesn't mix your threads together—or worse, running everything in one directory where `--resume` becomes an unsearchable graveyard of unnamed chats.
3. **The 4-Day Cold-Start Penalty**: Coming back to a thread after 4 days of meetings, resuming a 300-line chat session, and having to re-read the entire scrollback just to remember: *"What did we decide? What's done? What's still open?"*
4. **Quadratic Token Bleed ($O(N^2)$) & Context Rot**: Resuming a 40-turn session reloads 80,000+ tokens of dead ends and stale tool outputs on *every turn*, multiplying API costs $5\times$ while degrading model reasoning.

---

## 💎 Enter `watcher`: Shift from Ephemeral Sessions to Durable Topics

**`watcher`** gives you a single, keyboard-first terminal cockpit where **Topics** and **Subtopics** are the first-class unit of work.

| Capability | Raw CLI (`--resume` in folders) | **◈ Watcher Cockpit** |
| :--- | :--- | :--- |
| **Parallel Threads in One Repo / Home Dir** | ❌ Collides in one flat session list or forces dummy `mkdir`/`cd` folders | ✅ **Unlimited Topics & Subtopics** (`watcher switch`) in the same directory |
| **Returning After 4 Days** | ❌ Dumped at the bottom of 400 lines of raw chat history | ✅ **Executive MADR Brief (`topic.md`)** + last messages preview on the right pane |
| **Resuming Past Sessions** | ⚠️ Must remember which directory you started it in | ✅ **Press `Enter` on any `🕒 Session`** under its topic to resume directly |
| **Token Cost & Context Hygiene** | ❌ $O(N^2)$ token bloat as sessions drag past 30 turns | ✅ **1-Phrase Checkpointing** distills decisions & tasks so new sessions start lean |
| **Switching Between AI Tools** | ❌ Locked to a single vendor's local SQLite/JSONL cache | ✅ **Cross-Agent Continuity** across `claude`, `agy`, `gemini`, `codex`, and `copilot` |
| **Git Repository Cleanliness** | ⚠️ Editing `AGENTS.md` / `CLAUDE.md` per task dirties `git status` | ✅ **100% Zero-Diff Steering** via gitignored `.watcher/active` pointer |

---

## 🖥️ Inside the Cockpit

Launch `watcher` from **any project repository**—or directly from your **home directory (`~`)** as your personal engineering mission control:

```text
◈ WATCHER  workspace ❯ Authentication Overhaul                            ⎇ main [clean]
╭──────────────────────────────────────────────╮  ╭────────────────────────────────────────────────────────╮
│ 📁 WORKSPACE TOPICS & TREE (24 items)        │  │ # Authentication & Authorization Overhaul              │
│                                              │  │                                                        │
│ ▼ 📁 Authentication Overhaul     ⚡ 2 ● ACTIVE│  │ ## 1. Goal & Requirements                              │
│     🚀 Launch AI Session...                  │  │ - Migrate legacy session tokens to Ed25519 JWTs        │
│   ▼ ↳ 📁 JWT Middleware          ⚡ 2 ● ACTIVE│  │ - Support zero-downtime refresh token rotation         │
│       🚀 Launch AI Session...                │  │                                                        │
│       🕒 Oct 21 16:15 (agy, 11 turns)        │  │ ## 2. Architectural Decisions (MADR)                   │
│       📄 topic.md                            │  │ ### ADR-001: HttpOnly SameSite=Strict Refresh Cookies  │
│   ▶ ↳ 📁 OAuth2 PKCE Flow        ⚡ 1 ● ACTIVE│  │ - Context: Prevent XSS token exfiltration in SPA       │
│     🕒 Oct 21 18:58 (agy, 4 turns)           │  │ - Decision: Store refresh tokens in HttpOnly cookies   │
│     🕒 Oct 21 15:00 (claude-code, 10 turns)  │  │                                                        │
│     📄 topic.md                              │  │ ## 3. Current State & Discoveries                      │
│     ➕ New Subtopic...                       │  │ - [x] Created refresh_tokens schema migration          │
│ ▶ 📁 Q4 Architecture RFCs        ⚡ 3 ● ACTIVE│  │ - [ ] Add unit tests for token family reuse detection  │
│ ▶ 📁 Latency Spike Postmortem    ⚡ 2 ● ACTIVE│  │                                                        │
│ ➕ Create New Topic...                       │  │ ## 5. Checkpoint History                               │
│                                              │  │ | chk-02 | 2026-10-21 15:45 | claude | Token rotation  │
╰──────────────────────────────────────────────╯  ╰────────────────────────────────────────────────────────╯
 [Enter] Select/Expand/Resume  [s] Launch Agent  [n] New Topic  [e] Edit  [Tab] Pane  [?] Help  [q] Quit
```

### Zero-Shortcut Ergonomics: One Unified Tree
Everything lives in a single navigable tree. You don't need to memorize complex keychords—just use **`↑`/`↓`** and press **`Enter`**:
- **Press `Enter` on a Topic (`📁`)** $\to$ Expands its subtopics, recorded sessions, and markdown files.
- **Press `Enter` on `🚀 Launch AI Session...`** $\to$ Opens the Agent Launcher (`Claude Code`, `Antigravity agy`, `Gemini CLI`, `OpenAI Codex`, `GitHub Copilot`) and hands 100% of the terminal window to the agent.
- **Highlight any Past Session (`🕒`)** $\to$ Previews the **last few conversation messages** right in the side window.
- **Press `Enter` on a Past Session (`🕒`)** $\to$ Immediately **resumes that exact conversation** in your terminal (`agy --conversation <id>`, `claude --resume <id>`, `codex resume <id>`).
- **Press `Enter` on `➕ New Subtopic...` or `➕ Create New Topic...`** $\to$ Type a single name (e.g. `"OAuth2 PKCE Flow"`); Watcher auto-generates the slug and MADR template.

---

## 🔄 How the Zero-Diff Steering Loop Works

```mermaid
flowchart LR
    subgraph Cockpit["1. Watcher TUI Cockpit"]
        SELECT["Select Topic or Subtopic"]
        POINTER[".watcher/active -> topics/<slug>"]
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
When you run `watcher install --global` (or launch an agent from Watcher), Watcher wires a live telemetry status bar directly into **Antigravity CLI (`agy`)** and **Claude Code (`claude`)**:
```text
◈ WATCHER │ 📌 auth-system (Authentication Overhaul) │ ⚡ 2 chk │ 💡 Say "checkpoint" to save progress • "subtopic <name>" to branch
```
As your context window fills up, Watcher automatically nudges you before token costs spike:
```text
◈ WATCHER │ 📌 auth-system (Authentication Overhaul) │ ⚡ 2 chk │ 🔥 Ctx 68% — type "checkpoint" then /clear to save tokens!
```

---

## 🚀 60-Second Quickstart

### 1. Build & Install
```bash
git clone https://github.com/watcher-org/watcher.git
cd watcher
go build -o bin/watcher ./cmd/watcher

# Install global steering rules & statusline integration for Claude, Antigravity, and Codex
./bin/watcher install --global
```

### 2. Launch the Cockpit Anywhere
Run `watcher` in any Git repository—or in your home folder (`~`) to manage multi-project threads:
```bash
watcher
```

### 3. Speak Naturally Inside Your AI Sessions
Because your agents read `.watcher/active/topic.md` automatically, you never have to leave your chat or memorize CLI flags:
- 💬 ***"Let's checkpoint our progress"*** $\to$ The agent updates `topic.md`, checks off completed `- [x]` tasks, records new MADR architectural decisions, and appends a row to the Checkpoint History table.
- 💬 ***"Create a subtopic for Redis rate limiting"*** $\to$ The agent runs `watcher topic new "Redis Rate Limiting" --parent <active-topic>`.
- 💬 ***"Switch to topic latency-postmortem"*** $\to$ The agent runs `watcher switch latency-postmortem` with zero git diff.

---

## 🛠️ Headless CLI Commands

For scripts, aliases, and terminal multiplexers (`tmux`, `cmux`, `zellij`, Starship):

```bash
watcher                        # Launch interactive TUI Cockpit
watcher init                   # Initialize .watcher/ and static AGENTS.md in current directory
watcher topic new "My Topic"   # Create a new topic (or add --parent <id> for a subtopic)
watcher switch <topic-id>      # Switch active topic (zero git diff)
watcher launch [agent]         # Launch agent in terminal (claude, agy, gemini, codex, copilot)
watcher resume [session-id]    # Resume the latest (or specified) session on the active topic
watcher checkpoint -m "..."    # Record a milestone checkpoint on the active topic
watcher status                 # Show active topic details and checkpoint count
watcher statusline             # Render live ANSI status bar for agy, claude, or tmux
watcher install --global       # Install global rules and statusLine hooks
```

---

## 📄 Documentation & Architecture

- [**Technical Specification (`SPEC.md`)**](SPEC.md) — Data schemas, zero-diff symlink/junction architecture, and session transcript sync engine.
- [**UX & Visual Design System (`docs/UX_DESIGN_SPEC.md`)**](docs/UX_DESIGN_SPEC.md) — "Hyperion Dark" color palette, component layout, and TUI ergonomics.
- [**Agent Protocol (`AGENTS.md`)**](AGENTS.md) — Workspace steering rules and codebase map.

## 📜 License

MIT License. See [LICENSE](LICENSE) for details.
