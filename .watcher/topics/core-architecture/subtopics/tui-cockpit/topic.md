---
id: tui-cockpit
title: Unified Sidebar Tree & TUI Cockpit
status: active
tags:
    - bubbletea
    - lipgloss
    - tui
    - unified-tree
created_at: 2026-10-21T18:00:00Z
updated_at: 2026-10-21T22:30:00Z
primary_agent: claude-code
parent_topic: core-architecture
---
# Unified Sidebar Tree & TUI Cockpit

This subtopic covers the design and implementation of the unified tree navigation in Watcher.

## 1. Goal & Requirements
- Eliminate disconnected tabs and shortcut-heavy workflows.
- Single unified sidebar containing topics, subtopics, sessions, files, and actions.
- Pressing `Enter` expands/collapses topics and executes inline actions.

## 2. Architectural Decisions (MADR)
### ADR-008: Zero-Shortcuts Direct Manipulation Tree
- **Context**: In complex TUIs, users forget hotkeys (`s` for session, `n` for new topic, `e` for edit).
- **Decision**: Represent all primary actions as first-class tree nodes (`🚀 Launch...`, `➕ New Subtopic...`, `📄 files`, `🕒 sessions`). Pressing `Enter` executes the node directly.
- **Consequences**: Immediate discoverability for novice users, while keyboard shortcuts remain as optional accelerators for power users.

## 3. Current State & Discoveries
- [x] Unified tree model with `ItemType` polymorphic nodes.
- [x] Resilient Windows editor fallback (`code.cmd` -> `notepad.exe`).
- [x] Session transcript preview in right-hand pane.

## 4. Next Steps
- Add breadcrumb click navigation for mouse-enabled terminals.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 19:15 | claude-code | Scaffolded ItemType polymorphic tree structure |
| `chk-02` | 2026-10-21 22:30 | antigravity-agy | Wired Enter key expansion and action execution |
