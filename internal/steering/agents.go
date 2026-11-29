package steering

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/topic"
)

const StaticAgentsMarkdown = `# AGENTS.md

<!-- WATCHER_STATIC_HEADER_START -->
## Active Workspace Context: watcher

This repository uses **Watcher** (` + "`watcher`" + `) to maintain an evergreen, hierarchical Knowledge Base of topics, subtopics, Architectural Decision Records (MADRs), and session checkpoints.

### 1. Context Orientation (Read Before Executing Tasks)
1. Run ` + "`watcher current --path`" + ` first (especially after ` + "`/clear`" + ` or ` + "`watcher switch`" + `) to resolve this session's exact topic file; if unavailable, check ` + "`$WATCHER_TOPIC_PATH`" + ` or read ` + "`.watcher/active/topic.md`" + `.
2. Before making architectural changes or writing code, read the active ` + "`topic.md`" + ` to understand:
   - **Section 1 (Goal & Requirements)**: Current scope and acceptance criteria.
   - **Section 2 (Architectural Decisions / MADR)**: Existing technical constraints and decisions (` + "`Context`" + `, ` + "`Decision`" + `, ` + "`Consequences`" + `).
   - **Section 3 & 4 (Current State & Next Steps)**: Completed vs. pending checklist items (` + "`- [x]`" + ` / ` + "`- [ ]`" + `).
   - **Section 5 (Checkpoint History)**: Chronological log of prior AI sessions.

### 2. In-Session Topic & Checkpoint Commands
Users rarely memorize CLI flags—execute these commands automatically when the conversation reaches a milestone, switches focus, or when requested in natural language:
- **Check active topic**: ` + "`watcher status`" + ` or ` + "`watcher current --path`" + `
- **Record a checkpoint** (after completing a milestone, before ` + "`/clear`" + ` or compaction, or every ~15 turns):
  ` + "```bash\n  watcher checkpoint -m \"<concise summary of work and decisions>\" --completed \"<task substring>\" --agent \"<agent-name>\"\n  ```" + `
- **Create a new topic or subtopic** (single string name; slug is auto-generated):
  ` + "```bash\n  watcher topic new \"<Topic Name>\"\n  watcher topic new \"<Subtopic Name>\" --parent <parent-topic-id>\n  ```" + `
- **Switch topic** (session-scoped inside Watcher sessions; pass ` + "`-m \"...\"`" + ` to checkpoint the previous topic first, or ` + "`--global`" + ` to update ` + "`.watcher/active`" + `):
  ` + "```bash\n  watcher switch <topic-id> -m \"<brief summary of work completed>\"\n  ```" + `
  Then run ` + "`/clear`" + ` (or ` + "`/new`" + ` in Codex/Copilot) or launch a fresh session so the previous conversation stays exclusively under the old topic.

### 3. MADR & Hygiene Rules
- **Record New Decisions**: When an architectural choice is made during a session, append a new ` + "`### ADR-XXX: <Title>`" + ` block under ` + "`## 2. Architectural Decisions (MADR)`" + ` in the active ` + "`topic.md`" + `.
- **Never Dirty Git Steering Files**: Never hardcode active topic content into ` + "`AGENTS.md`" + ` or ` + "`CLAUDE.md`" + `. Always read and update the topic file returned by ` + "`watcher current --path`" + ` (or ` + "`$WATCHER_TOPIC_PATH`" + ` / ` + "`.watcher/active/topic.md`" + `).
<!-- WATCHER_STATIC_HEADER_END -->
`

const ClaudePointerContent = `# CLAUDE.md

See [AGENTS.md](AGENTS.md) for the Watcher Topic Protocol and workspace rules.

## Quick Reference for Claude Code
1. **Read Active Topic First**: Run ` + "`watcher current --path`" + ` (or check ` + "`$WATCHER_TOPIC_PATH`" + `, falling back to ` + "`.watcher/active/topic.md`" + `) at the start of every session or after ` + "`/clear`" + `.
2. **Checkpoint Milestones**: Run ` + "`watcher checkpoint -m \"<summary>\" --completed \"<task>\" --agent \"claude-code\"`" + ` when completing tasks or before context compaction.
3. **Create Subtopics for Tangents**: Run ` + "`watcher topic new \"<Subtopic Name>\" --parent <active-topic-id>`" + ` when branching into a sub-problem.
`

const GeminiRuleContent = `# Antigravity Watcher Steering Rule

See [AGENTS.md](../../AGENTS.md) for the Watcher Topic Protocol and workspace rules.

- Run ` + "`watcher current --path`" + ` first (or check ` + "`$WATCHER_TOPIC_PATH`" + `, falling back to ` + "`.watcher/active/topic.md`" + `), especially after ` + "`/clear`" + ` or ` + "`watcher switch`" + `, and read that topic file before executing tasks.
- Record milestones with ` + "`watcher checkpoint -m \"<summary>\" --completed \"<task>\" --agent \"antigravity-agy\"`" + `.
`

const GeminiPointerContent = `# GEMINI.md

See [AGENTS.md](AGENTS.md) for the Watcher Topic Protocol and workspace rules.

## Quick Reference for Gemini CLI
1. **Read Active Topic First**: Run ` + "`watcher current --path`" + ` (or check ` + "`$WATCHER_TOPIC_PATH`" + `, falling back to ` + "`.watcher/active/topic.md`" + `) at the start of every session or after ` + "`/clear`" + `.
2. **Checkpoint Milestones**: Run ` + "`watcher checkpoint -m \"<summary>\" --completed \"<task>\" --agent \"gemini\"`" + ` when completing tasks.
3. **Create Subtopics for Tangents**: Run ` + "`watcher topic new \"<Subtopic Name>\" --parent <active-topic-id>`" + ` when branching into a sub-problem.
`

const CopilotPointerContent = `# Copilot Instructions

See [AGENTS.md](../AGENTS.md) for the Watcher Topic Protocol and workspace rules.

## Quick Reference for GitHub Copilot CLI
1. **Read Active Topic First**: Run ` + "`watcher current --path`" + ` (or check ` + "`$WATCHER_TOPIC_PATH`" + `, falling back to ` + "`.watcher/active/topic.md`" + `) at the start of every session or after ` + "`/clear`" + `.
2. **Checkpoint Milestones**: Run ` + "`watcher checkpoint -m \"<summary>\" --completed \"<task>\" --agent \"copilot\"`" + ` when completing tasks.
3. **Create Subtopics for Tangents**: Run ` + "`watcher topic new \"<Subtopic Name>\" --parent <active-topic-id>`" + ` when branching into a sub-problem.
`

const WatcherInternalGitignore = `# Ephemeral local Watcher state (auto-generated; keep topics/ tracked in Git)
/active
/active.target
/history/
/cache/
/locks/
/*.lock
/local.json
/mux_groups.json
/theme
/orphans.jsonl
`

// EnsureStaticSteeringFiles scaffolds the static zero-diff steering files into a project.
func EnsureStaticSteeringFiles(rootDir string) error {
	absRoot, absErr := filepath.Abs(rootDir)
	if absErr != nil {
		absRoot = filepath.Clean(rootDir)
	}
	home, homeErr := os.UserHomeDir()
	isHomeRoot := homeErr == nil && home != "" && strings.EqualFold(absRoot, filepath.Clean(home))

	if !isHomeRoot {
		agentsFile := filepath.Join(rootDir, "AGENTS.md")
		if data, err := os.ReadFile(agentsFile); err == nil {
			// Already exists, check if header is present
			if !strings.Contains(string(data), "WATCHER_STATIC_HEADER_START") {
				content := string(data) + "\n\n" + StaticAgentsMarkdown
				_ = os.WriteFile(agentsFile, []byte(content), 0644)
			}
		} else {
			_ = os.WriteFile(agentsFile, []byte(StaticAgentsMarkdown), 0644)
		}

		claudeFile := filepath.Join(rootDir, "CLAUDE.md")
		if _, err := os.Stat(claudeFile); os.IsNotExist(err) {
			_ = os.WriteFile(claudeFile, []byte(ClaudePointerContent), 0644)
		}

		geminiRootFile := filepath.Join(rootDir, "GEMINI.md")
		if _, err := os.Stat(geminiRootFile); os.IsNotExist(err) {
			_ = os.WriteFile(geminiRootFile, []byte(GeminiPointerContent), 0644)
		}

		githubDir := filepath.Join(rootDir, ".github")
		_ = os.MkdirAll(githubDir, 0755)
		copilotFile := filepath.Join(githubDir, "copilot-instructions.md")
		if _, err := os.Stat(copilotFile); os.IsNotExist(err) {
			_ = os.WriteFile(copilotFile, []byte(CopilotPointerContent), 0644)
		}
	}

	geminiDir := filepath.Join(rootDir, ".gemini", "rules")
	_ = os.MkdirAll(geminiDir, 0755)
	geminiFile := filepath.Join(geminiDir, "watcher.md")
	if _, err := os.Stat(geminiFile); os.IsNotExist(err) {
		_ = os.WriteFile(geminiFile, []byte(GeminiRuleContent), 0644)
	}

	return nil
}

// InitWatcherWorkspace initializes .watcher directory structure in rootDir and scaffolds starter dogfood topics if empty.
func InitWatcherWorkspace(rootDir string) error {
	watcherDir := filepath.Join(rootDir, ".watcher")
	for _, sub := range []string{"topics", "history", "locks"} {
		if err := os.MkdirAll(filepath.Join(watcherDir, sub), 0755); err != nil {
			return fmt.Errorf("creating .watcher/%s: %w", sub, err)
		}
	}

	internalGitignore := filepath.Join(watcherDir, ".gitignore")
	if _, err := os.Stat(internalGitignore); os.IsNotExist(err) {
		if err := os.WriteFile(internalGitignore, []byte(WatcherInternalGitignore), 0644); err != nil {
			return fmt.Errorf("writing .watcher/.gitignore: %w", err)
		}
	}

	if err := EnsureStaticSteeringFiles(rootDir); err != nil {
		return err
	}

	// Auto-scaffold starter dogfood topics & subtopic if no topics exist yet
	topicsDir := filepath.Join(watcherDir, "topics")
	entries, err := os.ReadDir(topicsDir)
	if err == nil && len(entries) == 0 {
		now := time.Now().UTC()

		// 1. Starter Topic: getting-started
		top, err := topic.CreateTopic(rootDir, "getting-started", "Quickstart & Topic Guide", []string{"onboarding", "tutorial"}, "")
		if err == nil {
			_ = SetActiveTopic(rootDir, top)
			_, _ = topic.CreateTopic(rootDir, "workflow-guide", "Checkpoints & Context Compaction Guide", []string{"workflow", "checkpoints"}, "getting-started")
			_ = session.RecordSession(rootDir, "getting-started", session.SessionRecord{
				SessionID: "sess-init-01",
				TopicID:   "getting-started",
				Agent:     "claude-code",
				Trigger:   "launch",
				StartedAt: now.Add(-15 * time.Minute),
				EndedAt:   now,
				Turns:     4,
				Summary:   "Initialized Watcher workspace and verified zero-diff topic steering",
				Messages: []session.SessionMessage{
					{
						Role:      "user",
						Content:   "How do I use Watcher to keep context clean across AI sessions?",
						Timestamp: now.Add(-14 * time.Minute).Format("15:04"),
					},
					{
						Role:      "assistant",
						Content:   "Select any topic in the unified tree with `Enter` to expand its subtopics, sessions, and files. Launch an agent on `🚀 Launch AI Session...`, and ask the agent to `checkpoint` whenever you finish a milestone!",
						Timestamp: now.Add(-12 * time.Minute).Format("15:04"),
					},
				},
			})
		}

		// 2. Second Starter Topic: core-architecture
		archTop, err := topic.CreateTopic(rootDir, "core-architecture", "Core Architecture & MADR Decisions", []string{"architecture", "madr"}, "")
		if err == nil && archTop != nil {
			_ = session.RecordSession(rootDir, "core-architecture", session.SessionRecord{
				SessionID: "sess-arch-01",
				TopicID:   "core-architecture",
				Agent:     "antigravity-agy",
				Trigger:   "launch",
				StartedAt: now.Add(-10 * time.Minute),
				EndedAt:   now,
				Turns:     6,
				Summary:   "Recorded initial architectural decision template and module boundaries",
				Messages: []session.SessionMessage{
					{
						Role:      "user",
						Content:   "Record our core architectural boundaries as MADR records in this topic.",
						Timestamp: now.Add(-9 * time.Minute).Format("15:04"),
					},
					{
						Role:      "assistant",
						Content:   "Documented ADR-001 under Section 2 of `topic.md` with Context, Decision, and Consequences.",
						Timestamp: now.Add(-5 * time.Minute).Format("15:04"),
					},
				},
			})
		}
	}

	return nil
}
