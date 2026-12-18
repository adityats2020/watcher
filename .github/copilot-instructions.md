# Copilot Instructions

See [AGENTS.md](../AGENTS.md) for the Watcher Topic Protocol and workspace rules.

## Quick Reference for GitHub Copilot CLI
1. **Read Active Topic First**: Read the active topic file: `$WATCHER_TOPIC_PATH` if set, otherwise the path printed by `watcher current --path`, at the start of every session or after `/clear`.
2. **Checkpoint Milestones**: Run `watcher checkpoint -m "<summary>" --completed "<task>" --agent "copilot"` when completing tasks.
3. **Create Subtopics for Tangents**: Run `watcher topic new "<Subtopic Name>" --parent <active-topic-id>` when branching into a sub-problem.
