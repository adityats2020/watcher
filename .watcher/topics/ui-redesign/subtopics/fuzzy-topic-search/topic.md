---
id: fuzzy-topic-search
title: Fuzzy Topic Search & Filter Modal
status: active
tags:
    - search
    - fuzzy
    - modal
    - bubbles
created_at: 2026-10-21T11:00:00Z
updated_at: 2026-10-21T20:00:00Z
primary_agent: claude-code
parent_topic: ui-redesign
---
# Fuzzy Topic Search & Filter Modal

This subtopic covers the quick-open / fuzzy finder overlay allowing users to instantly jump to any topic or checkpoint across large workspaces.

## 1. Goal & Requirements
- Sub-millisecond keystroke latency when filtering across 100+ topics and checkpoints.
- Activated by `/` shortcut or clicking search in the status bar.
- Match on topic title, tag, slug, and MADR decision titles.

## 2. Architectural Decisions (MADR)
### ADR-011: Modified Smith-Waterman Fuzzy Scoring
- **Context**: Exact substring matching fails when developers misremember abbreviations or hyphenation (e.g. searching "pkce auth" for "oauth-pkce-flow").
- **Decision**: Implement ranked fuzzy matching prioritizing prefix matches, word boundaries, and tag hits.
- **Consequences**: Developers find topics with 2-3 keystrokes even across repositories with dozens of active workstreams.

## 3. Current State & Discoveries
- [x] In-memory topic search index built on TUI startup.
- [ ] Overlay rendering with Bubbles textinput.
- [ ] Jump-and-focus selection handler.

## 4. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 11:30 | claude-code | Implemented in-memory search indexer for topics and tags |
