# Antigravity Watcher Steering Rule

See [AGENTS.md](../../AGENTS.md), [SPEC.md](../../SPEC.md), and the active topic file: `$WATCHER_TOPIC_PATH` if set, otherwise the path printed by `watcher current --path`, for active topic objectives, MADR architectural decisions, and checkpoint history.

- Always read the active topic file: `$WATCHER_TOPIC_PATH` if set, otherwise the path printed by `watcher current --path`, before executing tasks. Never use the repo's `.watcher/active/topic.md` copy, which can be stale.
- Adhere to all recorded MADR decisions in Section 2 of `topic.md`.
- Record milestones with `watcher checkpoint -m "<summary>" --completed "<task>" --agent "antigravity-agy"`.
