---
id: "getting-started"
title: "Quickstart & Developer Onboarding Guide"
status: "active"
tags:
  - "tutorial"
  - "onboarding"
  - "quickstart"
created_at: 2026-10-21T08:00:00Z
updated_at: 2026-10-21T21:00:00Z
primary_agent: "claude-code"
---
# ◈ Quickstart & Developer Onboarding Guide

Welcome to **Watcher**, the Topic Cockpit for AI Workflows! 

This repository uses Watcher to document and manage its own architecture, decisions, and development sprints. This guide will walk you through the essential concepts and keyboard workflows.

---

## 1. Goal & Requirements
- Learn how Watcher organizes work into **Topics** and **Subtopics**.
- Experience seamless AI agent launching with Claude Code, Antigravity `agy`, and Codex CLI.
- Master in-session natural language checkpointing to eliminate token cost runaway.

## 2. Architectural Decisions (MADR)
### ADR-000: Topic-First Development Paradigm
- **Context**: AI conversations are ephemeral and amnesiac. Developers lose architectural continuity whenever sessions end or get compacted.
- **Decision**: All development work must be anchored to a topic document (`topic.md`) containing clear goals, MADRs, current progress, and checkpoint history.
- **Consequences**: AI agents read this file on turn 1, preventing hallucinations, context drift, and repetitive manual prompt explanations.

## 3. The 60-Second Interactive Tour
Try these commands right now inside the Watcher cockpit:

- [x] **Step 1: Navigate Topics** — Use `j` and `k` (or `↓` and `↑`) to move up and down the topic tree on the left.
- [x] **Step 2: Read Knowledge Base** — Press `Tab` to shift focus to this preview pane. Scroll up and down with `d` (half-page down) and `u` (half-page up).
- [ ] **Step 3: Launch an Agent** — Press `s` or `Enter` to open the **Launch Modal**. Pick your AI tool (`[1] Claude Code`, `[2] Antigravity agy`, `[3] Codex CLI`). Watcher will suspend the TUI and hand over foreground terminal control.
- [ ] **Step 4: Natural Language Checkpoint** — During your AI session, simply say:
  > *"We finished the initial task. Let's checkpoint our progress."*
  The agent will invoke `watcher checkpoint` behind the scenes, update this file, and log a checkpoint entry.
- [ ] **Step 5: Return to Cockpit** — Exit the agent session (`/exit` or `exit`). Watcher instantly resumes with the updated checkpoint timeline!

## 4. Next Steps
- Explore the **Core Architecture** topic (`core-architecture`) to see how Watcher eliminates git pollution and quadratic token costs.
- Check out **Multiplexer Integrations** (`multiplexer-integrations`) to configure your `tmux`, `cmux`, or `zellij` status bar.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 08:30 | system | Initial onboarding guide scaffolded |
| `chk-02` | 2026-10-21 21:00 | claude-code | Added interactive 60-second tour and keyboard shortcuts |
