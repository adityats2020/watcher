# AGENTS.md

<!-- WATCHER_STATIC_HEADER_START -->
## Active Workspace Context: watcher

This repository uses **Watcher** (`watcher`) to maintain an evergreen, hierarchical Knowledge Base of topics, subtopics, Architectural Decision Records (MADRs), and session checkpoints.

### 1. Context Orientation (Read Before Executing Tasks)
1. Check if environment variable `$WATCHER_TOPIC_PATH` is set; otherwise run `watcher current --path`. Never use the repo's `.watcher/active/topic.md` copy, which can be stale.
2. Before making architectural changes or writing code, read the active `topic.md` to understand:
   - **Section 1 (Goal & Requirements)**: Current scope and acceptance criteria.
   - **Section 2 (Architectural Decisions / MADR)**: Existing technical constraints and decisions (`Context`, `Decision`, `Consequences`).
   - **Section 3 & 4 (Current State & Next Steps)**: Completed vs. pending checklist items (`- [x]` / `- [ ]`).
   - **Section 5 (Checkpoint History)**: Chronological log of prior AI sessions.

### 2. In-Session Topic & Checkpoint Commands
Users rarely memorize CLI flags—execute these commands automatically when the conversation reaches a milestone, switches focus, or when requested in natural language:
- **Check active topic**: `watcher status` or `watcher current --path`
- **Record a checkpoint** (after completing a milestone, before `/clear` or compaction, or every ~15 turns):
  ```bash
  watcher checkpoint -m "<concise summary of work and decisions>" --completed "<task substring>" --agent "<agent-name>"
  ```
- **Create a new topic or subtopic** (single string name; slug is auto-generated):
  ```bash
  watcher topic new "<Topic Name>"
  watcher topic new "<Subtopic Name>" --parent <parent-topic-id>
  ```
- **Switch active topic** (zero-diff symlink/junction update):
  ```bash
  watcher switch <topic-id>
  ```

### 3. MADR & Hygiene Rules
- **Record New Decisions**: When an architectural choice is made during a session, append a new `### ADR-XXX: <Title>` block under `## 2. Architectural Decisions (MADR)` in the active `topic.md`.
- **Never Dirty Git Steering Files**: Never hardcode active topic content into `AGENTS.md` or `CLAUDE.md`. Always read and update the active topic file: `$WATCHER_TOPIC_PATH` if set, otherwise the path printed by `watcher current --path`.
<!-- WATCHER_STATIC_HEADER_END -->

---

## Watcher Project Engineering Specification

For complete architectural specifications, data schemas, and UX invariants of the `watcher` codebase itself, see [SPEC.md](SPEC.md).

### Codebase Package Map
- `cmd/watcher/main.go`: Dual-surface entrypoint (interactive Bubbletea TUI when invoked without args; fast headless CLI subcommands: `init`, `current`, `switch`, `launch`/`run`, `topic new`, `checkpoint`, `status`, `statusline`, `install --global`).
- `internal/topic/`: YAML frontmatter & Markdown AST parser (`store.go`), slug generator (`Slugify`), and hierarchical topic/subtopic loader (`ListTopics`, `CreateTopic`).
- `internal/steering/`: Zero-diff symlink/directory junction manager (`symlink.go` creating `.watcher/active`), static workspace steering files (`agents.go`), and global agent rule installer (`global.go`).
- `internal/checkpoint/`: Safe checkpoint table appender, task checklist completer (`- [ ]` -> `- [x]`), and pre-session rollback snapshotter (`mutator.go`).
- `internal/session/`: Append-only `sessions.jsonl` lineage DAG store (`lineage.go`), transcript parser supporting Claude Code / Gemini / OpenAI formats (`transcript.go`), and stray session detector (`observer.go`).
- `internal/ui/`: Bubbletea TUI cockpit (`tui.go`), unified polymorphic sidebar tree (`tree.go`), Hyperion Dark Lipgloss theme (`theme/theme.go`), single-string topic creation modal (`modals/new_topic.go`), and pre-flight checked agent launcher modal (`modals/launcher.go`).

### Core Architectural Invariants (DO NOT VIOLATE)
1. **Zero-Diff Git Steering**: Switching topics (`watcher switch`) must only update `.watcher/active` (which is gitignored) and never modify tracked root steering files (`AGENTS.md`, `CLAUDE.md`, `.gemini/rules/watcher.md`).
2. **Single Unified Sidebar Tree**: Topics, subtopics, recorded sessions (`🕒`), topic files (`📄`), and inline actions (`🚀 Launch AI Session...`, `➕ New Subtopic...`, `➕ Create New Topic...`) live in a single unified tree. Pressing `Enter` expands/collapses topics or executes the selected item directly—no shortcut memorization required.
3. **Single-String Topic Creation**: Creating a topic or subtopic only requires a single name string; the filesystem slug is auto-generated via `topic.Slugify()`.
4. **Full Terminal Handover & Clean Shell Return**: Launching an AI session from the TUI cleanly exits Bubbletea (`tea.Quit`) before handing 100% of the terminal console (`os.Stdin`, `os.Stdout`, `os.Stderr`) to the agent process, and returns directly to the user's shell prompt when the agent exits.
5. **ANSI Width Safety**: Always use `lipgloss.Width()` (never `len()`) when computing terminal layout widths to prevent ANSI line-wrapping bugs.

### Build & Test Commands
```bash
# Run full unit, UX, and E2E zero-diff test suite
go test -v ./...

# Build binary
go build -v -o bin/watcher.exe ./cmd/watcher
```
