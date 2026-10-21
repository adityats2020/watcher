---
id: "core-architecture"
title: "Watcher Core Architecture & Engine"
status: "active"
tags:
  - "architecture"
  - "golang"
  - "design"
created_at: 2026-10-21T09:00:00Z
updated_at: 2026-10-21T21:30:00Z
primary_agent: "claude-code"
---
# Watcher Core Architecture & Engine

This topic documents the core engineering design of the Watcher CLI and TUI engine.

---

## 1. Goal & Requirements
- Single static zero-dependency binary compiling across macOS, Linux, and Windows.
- Sub-5ms startup latency for prompt integration and tmux/cmux statusline calls.
- Full parity between terminal TUI cockpit and headless automation CLI.

## 2. Architectural Decisions (MADR)
### ADR-001: Go and Charm Stack Selection
- **Context**: TUI tools require high rendering performance, resilient cross-platform ConPTY support on Windows, and friction-free single-binary distribution.
- **Decision**: Build in Go using Charm libraries (`bubbletea`, `lipgloss`, `glamour`, `bubbles`).
- **Consequences**: Unidirectional Model-Update-View architecture prevents rendering race conditions. Native Glamour library renders Markdown with rich terminal syntax highlighting.

### ADR-002: Dual-Surface Architecture (CLI Engine + TUI Cockpit)
- **Context**: Power users need fast non-interactive commands for shell scripts, prompt integration (Starship / Oh-My-Zsh), and tmux status bars, while also wanting a rich visual TUI for browsing.
- **Decision**: Structure `cmd/watcher/main.go` to boot the full TUI when invoked without arguments, while exposing subcommands (`current`, `switch`, `checkpoint`, `status`, `statusline`, `install`).
- **Consequences**: A single binary serves both the interactive developer and automated background scripts.

## 3. Current State & Discoveries
- [x] Implemented YAML frontmatter and Markdown AST store (`internal/topic/store.go`).
- [x] Implemented safe checkpoint mutator and pre-session rollback snapshots (`internal/checkpoint/mutator.go`).
- [x] Verified zero-diff active topic symlink/junction manager (`internal/steering/symlink.go`).
- [x] Built interactive dual-pane TUI with agent launch modal (`internal/ui/`).
- [ ] Implement post-session reconciliation modal detecting untouched `topic.md`.

## 4. Next Steps
- Add subtopic creation shortcut (`C`) in the interactive TUI.
- Connect `fsnotify` transcript observer to track session UUID changes across `/clear`.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 09:30 | claude-code | Initial domain models, frontmatter parser, and AST store |
| `chk-02` | 2026-10-21 16:45 | antigravity-agy | Headless CLI subcommands and automated unit test suite |
| `chk-03` | 2026-10-21 21:30 | claude-code | Interactive agent launch modal and process handoff via tea.ExecProcess |
