---
id: clear-compaction-lineage
title: Tracking Lineage Across /clear & Compaction
status: active
tags:
    - compaction
    - lineage
    - claude-code
    - antigravity
created_at: 2026-10-21T14:00:00Z
updated_at: 2026-10-21T20:30:00Z
primary_agent: claude-code
parent_topic: ai-session-binding
---
# Tracking Lineage Across /clear & Compaction

This subtopic covers tracking session UUID transitions when a developer issues `/clear` or the AI tool automatically summarizes earlier turns during long-running tasks.

## 1. Goal & Requirements
- Automatically detect when a session UUID changes while working within the same topic.
- Chain the new session ID to its ancestor (`parent_id`) in `sessions.jsonl`.
- Ensure new steering prompts immediately reload the evergreen `topic.md` without losing architectural decisions.

## 2. Architectural Decisions (MADR)
### ADR-014: Session Lineage Chaining via Transcript Hashes
- **Context**: When an agent resets context (e.g. `/clear`), a new JSONL transcript is initiated on disk.
- **Decision**: Watcher observes the transcript directory. If a new transcript starts within 15 seconds of an active topic session terminating, it links the previous session ID as the `parent_id`.
- **Consequences**: The session history renders as an unbroken directed acyclic graph (DAG).

## 3. Current State & Discoveries
- [x] Implemented parent-child lineage model in `internal/session/lineage.go`.
- [x] Verified transcript timestamp proximity matching.
- [ ] Add visual tree connector in preview pane for session ancestor cards.

## 4. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 14:30 | claude-code | Designed session lineage DAG model and parent_id tracking |
| `chk-02` | 2026-10-21 20:30 | antigravity-agy | Validated transcript directory observation logic |
