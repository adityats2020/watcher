---
id: "multiplexer-integrations"
title: "Multiplexer Hooks (cmux, tmux, Zellij, Windows Terminal)"
status: "active"
tags:
  - "multiplexer"
  - "cmux"
  - "tmux"
  - "statusline"
created_at: 2026-10-21T13:00:00Z
updated_at: 2026-10-21T19:00:00Z
primary_agent: "antigravity-agy"
---
# Multiplexer Hooks (cmux, tmux, Zellij, Windows Terminal)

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
- Implement `cmux` socket auto-discovery when `$CMUX_SOCKET` is present.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 13:30 | antigravity-agy | Implemented watcher statusline command running in <3ms |
| `chk-02` | 2026-10-21 19:00 | claude-code | Added tmux and Zellij configuration documentation |
