---
id: "zero-diff-steering"
title: "Zero-Diff Git Steering via Indirection Pointers"
status: "active"
tags:
  - "git"
  - "steering"
  - "hygiene"
created_at: 2026-10-21T11:00:00Z
updated_at: 2026-10-21T17:30:00Z
primary_agent: "claude-code"
parent_topic: "core-architecture"
---
# Zero-Diff Git Steering via Indirection Pointers

## 1. Goal & Requirements
- Guarantee that switching topics never causes `git status` to be dirty.
- Support parallel terminal sessions on distinct topics without file collision.

## 2. Architectural Decisions (MADR)
### ADR-003: Indirection Symlink vs In-Place File Rewrites
- **Context**: In early designs, switching topics rewrote the root `AGENTS.md` file directly. This caused `git status` to constantly report `M AGENTS.md`, creating merge conflicts and accidental commits.
- **Decision**: Commit `AGENTS.md` once with a permanent static instruction: *"Check if environment variable $WATCHER_TOPIC_PATH is set or if .watcher/active/topic.md exists."* Manage `.watcher/active` as a git-ignored directory junction (Windows) or symlink (Unix).
- **Consequences**: `git status` reports 0 modified lines on topic switch.

## 3. Current State & Discoveries
- [x] Verified Windows directory junction fallback via `cmd /c mklink /J`.
- [x] Implemented fallback target reference file `.watcher/active.target`.
- [x] Automated end-to-end test in `cmd/watcher/main_test.go` verifying 0 dirty lines on `git status --porcelain`.

## 4. Next Steps
- Add shell hook for automatic topic switching upon `git checkout <branch>`.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 11:30 | claude-code | Replaced in-place AGENTS.md rewrite with .watcher/active indirection pointer |
| `chk-02` | 2026-10-21 17:30 | antigravity-agy | Windows junction and Unix symlink parity verified with unit tests |
