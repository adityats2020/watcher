---
id: ai-session-binding
title: AI Session Binding & Compaction Resilience
status: active
tags:
    - session-lineage
    - compaction
    - resilience
    - architecture
created_at: 2026-10-21T10:00:00Z
updated_at: 2026-10-21T21:00:00Z
primary_agent: claude-code
---
# AI Session Binding & Compaction Resilience

This topic documents the architecture for ensuring a 100% clean, persistent mapping between AI sessions and topics across compaction, `/clear`, agent restarts, and multi-terminal environments.

---

## 1. Goal & Requirements
- **Zero Loss of Context on `/clear`**: When a developer runs `/clear` or the model triggers context compaction, the new session UUID must remain linked to the same topic.
- **Lineage DAG**: Track parent-child session relationships (`parent_id`) so the full conversation ancestry can be reconstructed.
- **Multi-Terminal Isolation**: Ensure concurrent sessions in different terminal tabs or tmux panes never cross-contaminate their active topics.

## 2. Architectural Decisions (MADR)
### ADR-013: 5-Pillar Session Binding Model
- **Context**: Relying purely on environment variables (`$WATCHER_TOPIC_ID`) fails when users spawn subshells, run tmux windows, or use agent `/clear` commands that spawn new process trees.
- **Decision**: Combine 5 complementary binding vectors:
  1. **Process Environment**: `$WATCHER_TOPIC_PATH` and `$WATCHER_TOPIC_ID` injected at agent launch.
  2. **Zero-Diff Junction**: Permanent pointer `.watcher/active/topic.md` referenced by global rules.
  3. **Filesystem Watcher (`fsnotify`)**: Background observer tracking transcript modifications in `~/.claude/projects/` and `.gemini/`.
  4. **Lineage Ledger (`sessions.jsonl`)**: Append-only log recording every session UUID, agent name, parent UUID, turn count, and summary.
  5. **Rollback Snapshot Guard**: Pre-session snapshot of `topic.md` saved to `.watcher/history/` before agent execution.
- **Consequences**: Even if an agent crashes or loses process state, Watcher immediately detects the session lineage and recovers the correct topic.

## 3. Current State & Discoveries
- [x] Implemented `internal/session/lineage.go` with JSONL append ledger.
- [x] Wired parent session tracking for `/clear` transitions.
- [x] Verified zero-diff active topic symlink/junction manager.
- [ ] Add real-time transcript compaction alert badge in TUI.

## 4. Next Steps
- Implement proactive compaction warning when token turn count exceeds 25.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 10:30 | claude-code | Formulated 5-Pillar Session Binding MADR decision |
| `chk-02` | 2026-10-21 16:45 | antigravity-agy | Implemented sessions.jsonl ledger and lineage parser |
| `chk-03` | 2026-10-21 21:00 | claude-code | Connected tea.ExecProcess handoff with pre-session snapshots |
