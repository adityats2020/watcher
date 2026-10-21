---
id: "cmux-macos"
title: "cmux Native macOS Integration"
status: "active"
tags:
  - "cmux"
  - "macos"
  - "ghostty"
created_at: 2026-10-21T15:00:00Z
updated_at: 2026-10-21T19:30:00Z
primary_agent: "claude-code"
parent_topic: "multiplexer-integrations"
---
# cmux Native macOS Integration

## 1. Goal & Requirements
- Seamlessly integrate Watcher with `cmux` (the native macOS terminal workspace built on Ghostty tech).
- Automatically name workspaces to `📌 [<topic-id>]` and illuminate agent notification rings.

## 2. Architectural Decisions (MADR)
### ADR-008: cmux Socket IPC Protocol
- **Context**: `cmux` runs as a native AppKit/Swift application exposing a Unix domain socket at `$CMUX_SOCKET`.
- **Decision**: When `cmux` is detected, send workspace rename commands via the socket: `cmux workspace rename "📌 [" + topic.ID + "]"`.
- **Consequences**: Vertical tabs in the `cmux` sidebar immediately reflect the active architectural topic.

## 3. Current State & Discoveries
- [x] Researched `cmux` CLI and socket specification.
- [x] Implemented environment variable detection for `$CMUX_SOCKET` and `$TERM_PROGRAM=cmux`.
- [ ] Connect notification ring alerts when session is waiting for input or crosses Turn 20.

## 4. Next Steps
- Add test fixture mocking `cmux` socket responses.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 15:30 | claude-code | Researched cmux IPC socket and designed tab renaming hook |
