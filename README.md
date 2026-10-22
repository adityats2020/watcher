![Watcher Logo][watcher-logo]

![Watcher Hero Banner](assets/hero-banner.png)

[![Go: 1.22](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square)](go.mod) [![TUI: Bubbletea](https://img.shields.io/badge/TUI-Bubbletea-FF5500?style=flat-square)](internal/ui/tui.go) [![Spec: MADR](https://img.shields.io/badge/Spec-MADR-E09F3E?style=flat-square)](SPEC.md) [![License: MIT](https://img.shields.io/badge/License-MIT-10B981?style=flat-square)](LICENSE)

**Stop hoarding 20 terminal tabs out of fear of losing a session.**  
Organize every **Claude Code**, **Antigravity (`agy`)**, **Gemini CLI**, **OpenAI Codex**, and **GitHub Copilot** thread into an evergreen, resumable, zero-diff Knowledge Base.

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

### 1. Topic Hierarchy & Live MADR Knowledge Base Preview
![Watcher TUI Cockpit](assets/screenshot-cockpit.png)

### 2. Instant Session Transcript Preview & 1-Key Session Resumption (`Enter` / `r`)
![Watcher Session Transcript Preview & Resume](assets/screenshot-session-resume.png)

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

[watcher-logo]: https://img.shields.io/badge/WATCHER-MISSION_CONTROL_FOR_PARALLEL_AI_THREADS-161615?style=for-the-badge&labelColor=161615&color=FF5500&logo=data:image/svg%2Bxml;base64,PHN2ZyB4bWxucz0naHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmcnIHZpZXdCb3g9JzAgMCA2NCA0NCc+PHBhdGggZmlsbD0nI0Y0RjBFQScgZD0nTTIsMWgydjFoLTJ6TTYxLDFoMXYxaC0xek0yLDJoN3YxaC03ek01NiwyaDd2MWgtN3pNMiwzaDIwdjFoLTIwek00MywzaDIwdjFoLTIwek0yLDRoMjN2MWgtMjN6TTQwLDRoMjN2MWgtMjN6TTMsNWgyNHYxaC0yNHpNMzgsNWgyNHYxaC0yNHpNNCw2aDI1djFoLTI1ek0zNiw2aDI1djFoLTI1ek00LDdoNXYxaC01ek0yMCw3aDEwdjFoLTEwek0zNSw3aDEwdjFoLTEwek01Niw3aDR2MWgtNHpNNSw4aDV2MWgtNXpNMjMsOGg4djFoLTh6TTM0LDhoN3YxaC03ek01NSw4aDV2MWgtNXpNNiw5aDR2MWgtNHpNMjUsOWg2djFoLTZ6TTMzLDloN3YxaC03ek01NSw5aDR2MWgtNHpNNiwxMGg0djFoLTR6TTI3LDEwaDV2MWgtNXpNMzMsMTBoNXYxaC01ek01NSwxMGg0djFoLTR6TTYsMTFoNHYxaC00ek0yOCwxMWg5djFoLTl6TTU1LDExaDR2MWgtNHpNNiwxMmg0djFoLTR6TTI4LDEyaDl2MWgtOXpNNTQsMTJoNXYxaC01ek02LDEzaDR2MWgtNHpNMjksMTNoN3YxaC03ek01NCwxM2g1djFoLTV6TTYsMTRoNHYxaC00ek0yOSwxNGg3djFoLTd6TTU0LDE0aDV2MWgtNXpNNiwxNWg0djFoLTR6TTMwLDE1aDV2MWgtNXpNNTQsMTVoNXYxaC01ek02LDE2aDV2MWgtNXpNMzAsMTZoNXYxaC01ek01NCwxNmg1djFoLTV6TTYsMTdoNXYxaC01ek0zMCwxN2g1djFoLTV6TTU0LDE3aDV2MWgtNXpNNiwxOGg1djFoLTV6TTMwLDE4aDV2MWgtNXpNNTQsMThoNHYxaC00ek03LDE5aDR2MWgtNHpNMzAsMTloNXYxaC01ek01NCwxOWg0djFoLTR6TTcsMjBoNHYxaC00ek0zMCwyMGg1djFoLTV6TTU0LDIwaDR2MWgtNHpNNywyMWg0djFoLTR6TTMwLDIxaDV2MWgtNXpNNTQsMjFoNHYxaC00ek03LDIyaDR2MWgtNHpNMzAsMjJoNXYxaC01ek01NCwyMmg0djFoLTR6TTcsMjNoNHYxaC00ek0zMCwyM2g1djFoLTV6TTUzLDIzaDV2MWgtNXpNNywyNGg1djFoLTV6TTMwLDI0aDV2MWgtNXpNNTMsMjRoNXYxaC01ek04LDI1aDR2MWgtNHpNMzAsMjVoNXYxaC01ek01MywyNWg0djFoLTR6TTgsMjZoNHYxaC00ek0zMCwyNmg1djFoLTV6TTUzLDI2aDR2MWgtNHpNOCwyN2g0djFoLTR6TTI5LDI3aDd2MWgtN3pNNTMsMjdoNHYxaC00ek04LDI4aDV2MWgtNXpNMjksMjhoN3YxaC03ek01MiwyOGg1djFoLTV6TTksMjloNHYxaC00ek0yOSwyOWg3djFoLTd6TTUyLDI5aDR2MWgtNHpNOSwzMGg0djFoLTR6TTI4LDMwaDh2MWgtOHpNNTIsMzBoNHYxaC00ek05LDMxaDV2MWgtNXpNMjgsMzFoOXYxaC05ek01MSwzMWg1djFoLTV6TTEwLDMyaDR2MWgtNHpNMjgsMzJoNHYxaC00ek0zMywzMmg0djFoLTR6TTUxLDMyaDR2MWgtNHpNMTAsMzNoNXYxaC01ek0yNywzM2g1djFoLTV6TTMzLDMzaDV2MWgtNXpNNTAsMzNoNXYxaC01ek0xMCwzNGg1djFoLTV6TTI3LDM0aDR2MWgtNHpNMzQsMzRoNHYxaC00ek01MCwzNGg0djFoLTR6TTExLDM1aDV2MWgtNXpNMjYsMzVoNXYxaC01ek0zNCwzNWg1djFoLTV6TTQ5LDM1aDV2MWgtNXpNMTIsMzZoNXYxaC01ek0yNSwzNmg1djFoLTV6TTM1LDM2aDV2MWgtNXpNNDgsMzZoNXYxaC01ek0xMiwzN2g1djFoLTV6TTI0LDM3aDZ2MWgtNnpNMzUsMzdoNXYxaC01ek00OCwzN2g1djFoLTV6TTEzLDM4aDV2MWgtNXpNMjMsMzhoNnYxaC02ek0zNiwzOGg2djFoLTZ6TTQ2LDM4aDZ2MWgtNnpNMTQsMzloMTR2MWgtMTR6TTM3LDM5aDE0djFoLTE0ek0xNCw0MGgxM3YxaC0xM3pNMzgsNDBoMTN2MWgtMTN6TTE1LDQxaDExdjFoLTExek0zOSw0MWgxMHYxaC0xMHpNMTcsNDJoOHYxaC04ek00MCw0Mmg4djFoLTh6TTE5LDQzaDR2MWgtNHpNNDIsNDNoNHYxaC00eicvPjxwYXRoIGZpbGw9JyNGRjU1MDAnIGQ9J00xOCwxM2gxdjFoLTF6TTE4LDE0aDJ2MWgtMnpNMTksMTVoMnYxaC0yek0yMCwxNmgydjFoLTJ6TTIxLDE3aDN2MWgtM3pNMjIsMThoMnYxaC0yek0yMiwxOWgzdjFoLTN6TTIxLDIwaDN2MWgtM3pNMjAsMjFoM3YxaC0zek0xOSwyMmgzdjFoLTN6TTE4LDIzaDN2MWgtM3pNMzksMjNoMTB2MWgtMTB6TTE4LDI0aDJ2MWgtMnpNMzksMjRoMTB2MWgtMTB6TTE4LDI1aDF2MWgtMXonLz48L3N2Zz4=&logoWidth=34
