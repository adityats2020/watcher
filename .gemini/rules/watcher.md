# Antigravity Watcher Steering Rule

See [AGENTS.md](../../AGENTS.md), [SPEC.md](../../SPEC.md), and `.watcher/active/topic.md` for active topic objectives, MADR architectural decisions, and checkpoint history.

- Always read `.watcher/active/topic.md` (or `$WATCHER_TOPIC_PATH`) before executing tasks.
- Adhere to all recorded MADR decisions in Section 2 of `topic.md`.
- Record milestones with `watcher checkpoint -m "<summary>" --completed "<task>" --agent "antigravity-agy"`.
