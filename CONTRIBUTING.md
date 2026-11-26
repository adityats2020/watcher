# Contributing to Watcher

Thank you for contributing to Watcher!

## Local Setup & Verification

Watcher requires **Go 1.22+** with no CGO dependencies.

```bash
git clone https://github.com/adityats2020/watcher.git
cd watcher

# Static analysis & full test suite (all packages + Zero-Diff E2E tests)
go vet ./...
go test -v ./...

# Build binary locally
go build -o bin/watcher ./cmd/watcher
```

## Core Architectural Invariants

Before submitting a pull request, please ensure your change preserves all five invariants:

1. **Zero-Diff Git Steering**: Switching topics (`watcher switch`) must only update ephemeral files under `.watcher/` (ignored via `.watcher/.gitignore`), never tracked steering files (`AGENTS.md`, `CLAUDE.md`, `.gemini/rules/watcher.md`).
2. **Single Unified Sidebar Tree**: Topics, subtopics, sessions, topic files, and inline actions share one tree navigated with `↑`/`↓` and `Enter`.
3. **Single-String Topic Creation**: Creating a topic or subtopic requires only a single name string; the slug is derived automatically via `topic.Slugify()`.
4. **Full Terminal Handover & Clean Return**: Launching an AI session exits Bubbletea cleanly (`tea.Quit`) before handing raw `Stdin`/`Stdout`/`Stderr` to the child CLI, and returns directly to the shell prompt on exit.
5. **ANSI Width Safety**: Always measure styled terminal widths using `lipgloss.Width()` (never byte length `len()`).

## License

Watcher is licensed under the [Apache License, Version 2.0](LICENSE). Under Section 5 of the Apache License 2.0, any Contribution intentionally submitted for inclusion in this repository is governed by the terms and conditions of the Apache License 2.0 unless explicitly stated otherwise.
