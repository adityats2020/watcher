---
id: multiplexer-integrations
title: Multiplexer Hooks (cmux, wmux, Herdr, tmux)
status: active
tags:
    - multiplexer
    - cmux
    - wmux
    - herdr
    - tmux
    - statusline
created_at: 2026-10-21T13:00:00Z
updated_at: 2026-11-26T20:33:44.6079362Z
primary_agent: antigravity-agy
---
# Multiplexer Hooks (cmux, wmux, Herdr, tmux)

This topic covers how Watcher bridges the gap between terminal multiplexers and AI agent sessions.

---

## 1. Goal & Requirements
- Sub-5ms statusline command for `tmux`, `zellij`, and `cmux`.
- Dynamic tab and window title updates matching the active topic.
- Dedicated tab creation inside `cmux` on macOS via Unix socket IPC.

## 2. Architectural Decisions (MADR)
### ADR-007: Sub-5ms Statusline Execution
- **Context**: Status bars in `tmux` and `zellij` execute scripts every 1 to 5 seconds. If the CLI command takes 100ms+, it causes terminal input lag.
- **Decision**: Optimize `watcher statusline` to avoid disk walks. Read `.watcher/active.target` or environment variable directly, inspect only `topic.md`'s checkpoint count, and print `[<topic-id> | ⚡ <count>]` in $< 3\text{ms}$.
- **Consequences**: Zero input lag or cursor hesitation in power user status bars.

### ADR-008: Topic-Grouped Sidebar Tabs (`cmux`, `wmux`, `tmux`)
- **Context**: When running multiple AI sessions across topics and subtopics in `cmux` (macOS) or `wmux` (Windows equivalent of `cmux`), tabs quickly scatter across the sidebar, forcing developers to hunt for related sessions.
- **Decision**: Introduce `internal/mux` to automatically group every launched session under its **Root Topic ID** (`Topic.GroupID()`). Root topics create/join a sidebar group named `<topic-id>`, and subtopics automatically join their parent topic's sidebar group (`<parent-topic-id>`) with a `↳ <subtopic-id>` indicator. Persist workspace group membership in `.watcher/mux_groups.json`.
- **Consequences**: Opening a 2nd session in a topic or any of its subtopics automatically places that session inside the parent topic's sidebar group in `cmux` (`cmux workspace-group`), `wmux` (`wmux` grouped prefix + `reorder-workspace`), and `tmux` (`move-window -a`).

### ADR-009: 1-Primary-Multiplexer-Per-OS Architecture, Cross-Window Focus & Live Session Locks
- **Context**: Supporting overlapping multiplexers per OS created inconsistent tab grouping, cross-window focus bugs (multiple `wmux`/Windows Terminal windows, single-status-bar `tmux` session collisions, and `Herdr` dual-UI snapshot conflicts), and static `ACTIVE`/`PAUSED` badges misled users about whether a session was actually running.
- **Decision**: Standardize `internal/mux` on 1 primary sidebar multiplexer per OS: `cmux` on macOS (`workspace-group` + `osascript` activation), `wmux` on Windows (per-topic Workspaces + per-session Surfaces + Win32 `WatcherWin32::ForceForeground` cross-window activation), and `Herdr` (`herdr workspace`/`tab`/`pane` + `hc` fallback) + per-topic `tmux` sessions (`=<groupID>`) on Linux. Track live processes via `.watcher/locks/live-*.json` (`internal/session/live.go`) to render `● LIVE` (`● N LIVE`) badges exclusively, and group archived topics under a collapsible `🗄️ Archived (N)` sidebar node.
- **Consequences**: Verified end-to-end across multiple windows on Windows (`wmux`) and Linux/WSL2 (`tmux` and `Herdr`); tree status noise is eliminated while preserving Zero-Diff Git Steering.

## 3. Configuration Recipes

### tmux Status Bar
Add this line to your `~/.tmux.conf`:
```tmux
set -g status-right '#(watcher statusline) | %H:%M'
```

### Zellij Status Bar
Configure in `~/.config/zellij/config.kdl` using a command pane running `watcher statusline`.

### Windows Terminal Dynamic Titles
Watcher emits standard OSC title escape sequences (`\x1b]0;watcher: <topic>\x07`) to set the tab title dynamically.

## 4. Next Steps
- [x] Verify `wmux` multi-window topic/subtopic grouping and cross-window focus on Windows.
- [x] Verify `tmux` and `Herdr` multi-window topic/subtopic grouping and WSL2 interactive test labs on Linux.
- [x] Live-test `cmux` workspace-group routing and cross-window focus on macOS.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 13:30 | antigravity-agy | Implemented watcher statusline command running in <3ms |
| `chk-02` | 2026-10-21 19:00 | claude-code | Added tmux and Zellij configuration documentation |
| `chk-03` | 2026-11-21 03:13 | antigravity-agy | Implemented 1-primary-mux-per-OS (wmux, Herdr, tmux, cmux), live session locks, collapsible Archived tree, responsive footer, and WSL2 labs |
| `chk-04` | 2026-11-26 20:33 | antigravity-agy | Verified live cmux multi-session, cross-topic, and subtopic workspace-group routing on macOS via ttyd/cloudflared CI lab |
