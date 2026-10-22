# ◈ watcher

> **The Topic Cockpit for AI Workflows.**  
> Ground every Claude Code, OpenAI Codex, and Antigravity session into an evergreen, git-tracked Knowledge Base. Eliminate context drift and quadratic token costs through disciplined, in-session checkpointing.

---

## 🌟 Why Watcher?

Modern AI coding agents (Claude Code, OpenAI Codex CLI, Google Antigravity `agy`) are powerful, but their conversational workflows suffer from three fundamental problems:

1. **The Context-Switching & "20 Open Tabs" Trap (Staff Engineers, SDMs & Tech Leads)**: Not all AI work is writing code in a single folder. Staff Engineers, SDMs, and Architects constantly juggle 10–20 parallel threads—RFC reviews, incident post-mortems, org/roadmap planning, cross-repo audits, and design spikes. Without Watcher, you are forced to keep 15 terminal tabs open out of fear of losing a session, manually `mkdir` and `cd` into dummy folders just to keep `--resume` threads separate, and scroll through hundreds of lines of raw chat logs when returning to a thread 4 days later.
2. **The Amnesiac Session Trap**: Chat sessions are ephemeral. When you close your terminal or run `/clear`, all architectural discoveries, discarded dead-ends, and decisions vanish.
3. **Quadratic Token Cost Bleed ($O(N^2)$)**: As uncheckpointed sessions drag beyond 20–30 turns, paying for 100k+ input tokens on *every single turn* multiplies costs by $4\times$ to $8\times$, while introducing severe hallucinations and cognitive decay.
4. **The Multi-Agent Silo**: Decisions made in Claude Code aren't accessible when you switch to Antigravity `agy`, Gemini CLI, Codex, or Copilot.

**`watcher`** solves this by shifting the atomic unit of AI work from the **folder or ephemeral chat session** to the **durable Topic**—giving you a single mission-control cockpit (`watcher`) where every workstream has its own executive summary (`topic.md`), decisions, next steps, and resumable session history.

```
                  ┌──────────────────────────────────────────────┐
                  │               ◈ WATCHER COCKPIT              │
                  │   Split-Pane TUI (Bubbletea + Glamour)       │
                  │   Topics Tree │ Rendered MADR Knowledge Base │
                  └──────────────────────┬───────────────────────┘
                                         │
                   Zero-Diff Indirection │ (Symlink: .watcher/active)
                                         ▼
                  ┌──────────────────────────────────────────────┐
                  │          .watcher/topics/<topic>/            │
                  │  ├── topic.md (MADR Architectural Decisions) │
                  │  └── sessions.jsonl (Lineage DAG)            │
                  └──────────────────────┬───────────────────────┘
                                         │
              ┌──────────────────────────┼──────────────────────────┐
              ▼                          ▼                          ▼
       󰚩 Claude Code             󰄛 Antigravity agy           󰧑 Codex CLI
   (CLAUDE.md / SKILL.md)      (.gemini/rules/watcher)        (AGENTS.md)
              │                          │                          │
              └──────────────────────────┼──────────────────────────┘
                                         │ In-Session Natural Language
                                         │ "Checkpoint our progress"
                                         ▼
                  ┌──────────────────────────────────────────────┐
                  │    Deterministic AST Checkpoint Update       │
                  │  - [x] Check off completed goals             │
                  │  ⚡ Append to Checkpoint History Table        │
                  │  💾 Snapshot saved to .watcher/history/      │
                  └──────────────────────────────────────────────┘
```

---

## ✨ Features

- **🌳 Hierarchical Topics & Subtopics**: Break sprawling epics into structured subtopics (`auth-system/oauth-provider`), each maintaining its own goals, Architectural Decision Records (MADRs), and checkpoint logs.
- **⚡ "Zero-Diff" Git Steering**: `AGENTS.md` is committed once with a static pointer. Switching topics updates a local gitignored symlink (`.watcher/active`). `git diff` produces **0 modified lines**.
- **🔒 Infallible Session Mapping**:
  - In-transcript cryptographic fingerprinting (`<!-- watcher:topic=... -->`).
  - Survives in-session `/clear` and `/compact` via child PID process-tree watching and transcript event tracking.
  - Multi-terminal isolation via `$WATCHER_TOPIC_PATH` (run parallel topics in separate panes without collision).
  - Orphan Inbox (`i`): Reconciles rogue CLI runs outside watcher in 1 click.
- **🎨 "Hyperion Dark" Bubbletea TUI**:
  - 30% Topic Tree Sidebar / 70% Glamour-rendered Markdown Viewport.
  - `lipgloss.AdaptiveColor` with dark/light terminal support.
  - Fuzzy Search (`Ctrl+P` / `/`), Agent Launch Modal (`s`), Checkpoint Timeline (`c`).
- **💰 Quadratic Cost Guardrail**: Visual indicators urge checkpointing at Turn 15–20. Condensing 100k conversational tokens into a dense 2k `topic.md` saves **45% to 72% on monthly token bills**.
- **🌐 Global Rules Auto-Discovery**: `watcher install --global` configures Claude Code, Antigravity, and Codex globally. When in a watcher project, rules activate automatically; in normal projects, they stay 100% dormant.
- **🪟 Multiplexer Native**: Built-in tab & status integration for `cmux` (macOS), `tmux`, `zellij`, and Windows Terminal.

---

## 🚀 Quick Start

### 1. Installation

```bash
# Clone and build with Go
git clone https://github.com/your-org/watcher.git
cd watcher
go build -o bin/watcher cmd/watcher/main.go

# Install globally to your PATH
sudo mv bin/watcher /usr/local/bin/  # (Or add bin\watcher.exe to PATH on Windows)

# Install global steering rules to Claude, Antigravity, and Codex
watcher install --global
```

### 2. Initialize in Your Project

```bash
cd ~/projects/my-cool-project

# Initialize .watcher directory and zero-diff AGENTS.md
watcher init

# Create your first topic
watcher topic new auth-jwt --title "JWT Authentication Overhaul"
```

### 3. Launch the Cockpit

```bash
watcher
```

- Navigate topics with `j` / `k` (or arrow keys).
- Press `s` or `Enter` to open the Agent Launcher.
- Pick your preferred tool: `[1] Claude Code`, `[2] Antigravity agy`, `[3] Codex CLI`.
- Code away! The AI will automatically read your topic MADRs and guide you to checkpoint every 15–20 turns.

---

## ⌨️ TUI Keyboard Shortcuts

| Key | Action |
| :--- | :--- |
| `j` / `k` or `↓` / `↑` | Navigate topic tree |
| `Enter` or `s` | Open Agent Launch Modal |
| `n` | Create new Topic or Subtopic |
| `/` or `Ctrl+P` | Fuzzy search topics, tags, and MADRs |
| `Tab` | Switch focus between Tree and Markdown Viewport |
| `d` / `u` | Scroll Markdown Viewport down / up |
| `c` | Open Checkpoint Timeline Cards |
| `e` | Open active `topic.md` in `$EDITOR` |
| `a` | Archive / Unarchive selected topic |
| `i` | Open Stray Session Inbox |
| `?` | Toggle Help Menu |
| `q` or `Ctrl+C` | Quit |

---

## 💬 In-Session Natural Language Commands

When chatting with Claude Code, Codex, or Antigravity, you never need to remember CLI syntax. Speak naturally:

* *"Let's checkpoint our progress"* $\to$ AI runs `watcher checkpoint`, checks off tasks, and logs the milestone.
* *"Switch to topic database-migration"* $\to$ AI runs `watcher switch database-migration`.
* *"Spin off a subtopic for token expiration"* $\to$ AI runs `watcher topic new token-expiry --parent auth-jwt`.
* *"What did we decide about refresh cookies?"* $\to$ AI quotes the exact ADR from `topic.md`.
* *"Draft a PR description"* $\to$ AI runs `watcher export pr` and formats your PR.

---

## 📁 Repository & File Structure

```
.watcher/
├── active                        # Symlink -> topics/<active-topic-id> (Gitignored)
├── history/                      # Pre-session rollback snapshots (Gitignored)
├── topics/                       # Git-tracked topic knowledge bases
│   ├── auth-jwt/
│   │   ├── topic.md              # Frontmatter + MADR decisions + checkpoints
│   │   ├── sessions.jsonl        # Session lineage DAG
│   │   └── subtopics/
│   │       └── pkce-flow/
│   │           └── topic.md
│   └── perf-indexes/
│       └── topic.md
└── config.yaml                   # Workspace settings
```

---

## 📄 License

MIT License. See [LICENSE](LICENSE) for details.
