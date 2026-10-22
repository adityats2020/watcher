# Watcher Technical Specification (`SPEC.md`)

**Watcher** (`watcher`) is a cross-platform TUI cockpit and CLI orchestration engine for managing hierarchical **Topics**, **Subtopics**, **Architectural Decision Records (MADRs)**, and **AI Agent Sessions** across Claude Code, Google Antigravity (`agy`), Google Gemini CLI (`gemini`), and OpenAI Codex CLI.

---

## 1. Problem Statement & Core Loop

AI CLI workflows fail in two major ways:
1. **High-Velocity Context Switching (Staff Engineers, SDMs, Tech Leads)**: Senior technical leaders don't just sit in one package writing code—they switch across a dozen parallel threads (architecture reviews, incident investigations, RFCs, roadmap planning, multi-repo debugging) over days or weeks. Relying on "one folder per thread" forces tedious `mkdir`/`cd` ceremony, fear of closing terminal tabs, and zero executive summary when returning to a thread days later.
2. **Long-Session Context Rot & Cost**: Long-running AI sessions suffer from context window degradation, high per-turn token costs after turn 20, and lost architectural context across `/clear` or compaction boundaries.

**The Watcher Value Loop**:
1. **Select or Create Topic**: Organize work into git-tracked topics (`.watcher/topics/<slug>/topic.md`) and nested subtopics (`.watcher/topics/<parent>/subtopics/<slug>/topic.md`).
2. **Zero-Diff Steering**: Point `.watcher/active` (gitignored junction/symlink) at the active topic folder. Tracked root files (`AGENTS.md`, `CLAUDE.md`, `.gemini/rules/watcher.md`) permanently reference `.watcher/active/topic.md`.
3. **Full Terminal Agent Handover**: Launch the chosen AI CLI tool in the foreground of the current terminal with `$WATCHER_TOPIC_ID` and `$WATCHER_TOPIC_PATH` injected.
4. **In-Flight Checkpointing**: Record milestones, check off completed tasks, and append MADR decisions via `watcher checkpoint`, keeping `topic.md` evergreen so `/clear` or new sessions resume with zero context loss.

---

## 2. On-Disk Storage Layout

```text
<project-root>/
├── AGENTS.md                        # Tracked static steering file + project spec
├── CLAUDE.md                        # Tracked Claude pointer to AGENTS.md
├── .gemini/rules/watcher.md         # Tracked Antigravity rule pointer
└── .watcher/
    ├── active -> topics/<id>/       # Gitignored symlink (Unix) / junction (Windows)
    ├── active.target                # Gitignored fallback pointer file
    ├── history/<id>/<ts>.md         # Gitignored pre-session rollback snapshots
    └── topics/                      # Git-tracked Evergreen Knowledge Base
        └── <topic-id>/
            ├── topic.md             # YAML frontmatter + Markdown body + MADR + Checkpoints
            ├── sessions.jsonl       # Append-only session lineage DAG & recent messages
            └── subtopics/
                └── <subtopic-id>/
                    ├── topic.md
                    └── sessions.jsonl
```

### `topic.md` Schema
```markdown
---
id: auth-system
title: Authentication & Authorization Overhaul
status: active # active | paused | archived
tags: [security, backend]
created_at: 2026-10-21T10:00:00Z
updated_at: 2026-10-21T15:45:00Z
primary_agent: claude-code
parent_topic: ""
---
# Authentication & Authorization Overhaul

## 1. Goal & Requirements
- Primary objectives and requirements.

## 2. Architectural Decisions (MADR)
### ADR-001: Decision Title
- **Context**: Why the decision was needed.
- **Decision**: What was chosen.
- **Consequences**: Trade-offs and follow-up impacts.

## 3. Current State & Discoveries
- [x] Completed item
- [ ] Pending item

## 4. Next Steps
- [ ] Immediate next action

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 11:30 | claude-code | Initial schema and token logic |
```

---

## 3. Unified TUI Architecture (`internal/ui/`)

### Polymorphic Unified Tree (`internal/ui/tree.go`)
All entities live in a single navigable tree (`BuildUnifiedTree`):
- `ItemTypeTopic`: Root topic or subtopic (`▶ 📁` collapsed, `▼ 📁` expanded). `Enter` toggles expansion and sets the topic active.
- `ItemTypeActionLaunch`: `🚀 Launch AI Session...`. `Enter` opens the Agent Launcher modal for that topic.
- `ItemTypeSession`: `🕒 <Date> (<Agent>, <N> turns)`. Selecting renders the session metadata table and the **last few conversation messages** in the right-hand Glamour preview window.
- `ItemTypeFile`: `📄 <filename>`. Selecting previews the file in the right pane; `Enter` opens it in the user's editor (`$EDITOR` -> `$VISUAL` -> `code.cmd` -> `notepad.exe` on Windows -> `nano`/`vim`/`vi` on Unix).
- `ItemTypeActionNewSubtopic`: `➕ New Subtopic...`. `Enter` opens the single-string creation modal pre-scoped to the parent topic.
- `ItemTypeActionNewRoot`: `➕ Create New Topic...`. `Enter` opens the single-string creation modal for a root topic.

### Clean Terminal Handover (`internal/ui/tui.go` & `cmd/watcher/main.go`)
- Selecting an agent in `LauncherModal` checks `AgentOption.IsAvailable()` (`exec.LookPath`).
- If available, `Model.PendingLaunch` is set and Bubbletea exits cleanly via `tea.Quit`, restoring standard console modes before `launchAgentInTerminal` runs the CLI tool in the foreground.
- When the user exits the agent CLI, control returns directly to the user's shell prompt.
