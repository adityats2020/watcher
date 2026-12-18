# CLAUDE.md

See [AGENTS.md](AGENTS.md) and [SPEC.md](SPEC.md) for the complete Watcher Topic Protocol, architecture specifications, and codebase invariants.

## Quick Reference for Claude Code
1. **Read Active Topic First**: Read the active topic file: `$WATCHER_TOPIC_PATH` if set, otherwise the path printed by `watcher current --path`, at the start of every session or after `/clear`.
2. **Checkpoint Milestones**: Run `watcher checkpoint -m "<summary>" --completed "<task>" --agent "claude-code"` when completing tasks or before context compaction.
3. **Create Subtopics for Tangents**: Run `watcher topic new "<Subtopic Name>" --parent <active-topic-id>` when branching into a sub-problem.
4. **Run Tests Before Committing**: Run `go test -v ./...` to verify all unit, TUI, and zero-diff E2E tests pass.
