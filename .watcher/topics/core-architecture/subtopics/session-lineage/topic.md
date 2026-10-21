---
id: "session-lineage"
title: "Infallible Session Lineage & Lineage DAG"
status: "active"
tags:
  - "sessions"
  - "lineage"
  - "claude"
created_at: 2026-10-21T12:00:00Z
updated_at: 2026-10-21T18:00:00Z
primary_agent: "claude-code"
parent_topic: "core-architecture"
---
# Infallible Session Lineage & Lineage DAG

## 1. Goal & Requirements
- Prevent session disconnection when developers run `/clear` or `/compact` inside Claude Code.
- Track provenance and ancestry of multiple session UUIDs spawned under a single topic.

## 2. Architectural Decisions (MADR)
### ADR-004: 5-Pillar Binding Architecture
- **Context**: Claude Code `/clear` creates a brand-new `.jsonl` file on disk with a new UUID. A naive launcher loses track of the new file.
- **Decision**: Implement a 5-pillar binding system:
  1. In-transcript cryptographic fingerprint on Turn 1 (`<!-- watcher:topic=... -->`).
  2. PID process tree tracking matching child file creation.
  3. Environment-scoped `$WATCHER_TOPIC_PATH` for multi-terminal isolation.
  4. Session Lineage DAG (`parent_id` tracking in `sessions.jsonl`).
  5. Stray Session Inbox for reconciling rogue CLI runs.
- **Consequences**: Zero session loss across `/clear`, `/compact`, and `/resume`.

## 3. Current State & Discoveries
- [x] Defined `SessionRecord` and JSONL append store (`internal/session/lineage.go`).
- [x] Built project path encoder matching Claude Code's encoded directory slugs (`internal/session/observer.go`).
- [x] Unit tests passing for lineage logging and parent-child tracking.

## 4. Next Steps
- Implement real-time `fsnotify` daemon for live background transcript parsing.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 12:30 | claude-code | Documented /clear and /compact failure modes and designed Lineage DAG |
