---
id: env-injection-guard
title: Multi-Pane Terminal Isolation & Environment Guards
status: active
tags:
    - isolation
    - tmux
    - env
    - conpty
created_at: 2026-10-21T15:00:00Z
updated_at: 2026-10-21T19:00:00Z
primary_agent: antigravity-agy
parent_topic: ai-session-binding
---
# Multi-Pane Terminal Isolation & Environment Guards

This subtopic addresses preventing cross-talk between concurrent agent sessions running across multiple terminal tabs, panes, or tmux sessions in the same repository.

## 1. Goal & Requirements
- Support running Topic A with Claude Code in Pane 1 while running Topic B with Antigravity in Pane 2.
- Prevent global environment leaks or race conditions on `.watcher/active`.
- Topic switching in Pane 1 must not disrupt in-flight commands in Pane 2.

## 2. Architectural Decisions (MADR)
### ADR-015: Process-Local Environment Precedence
- **Context**: In multi-pane setups, the global pointer `.watcher/active` reflects whichever topic was switched most recently.
- **Decision**: All agent invocations explicitly prioritize process-local `$WATCHER_TOPIC_PATH` and `$WATCHER_TOPIC_ID` over `.watcher/active`.
- **Consequences**: An agent spawned in Pane 1 retains its exact topic binding even if another terminal switches `.watcher/active` to Topic B.

## 3. Current State & Discoveries
- [x] Injected `$WATCHER_TOPIC_PATH` and `$WATCHER_TOPIC_ID` in `cmd.Env` during `tea.ExecProcess`.
- [x] Global steering rules prioritize `$WATCHER_TOPIC_PATH` over `.watcher/active/topic.md`.
- [x] Tested simultaneous agent execution across split panes.

## 4. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 15:30 | antigravity-agy | Configured process-local env var precedence in launcher |
| `chk-02` | 2026-10-21 19:00 | claude-code | Validated multi-terminal isolation across split panes |
