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
## Watcher Knowledge Base

1. **Read Active Topic First**: Read the active topic file: ` + "`$WATCHER_TOPIC_PATH`" + ` if set, otherwise the path printed by ` + "`watcher current --path`" + ` (run it again after ` + "`/clear`" + ` or ` + "`watcher switch`" + `). Never use a repo's ` + "`.watcher/active/topic.md`" + ` copy, which can be stale. Follow its Goal, MADRs, and pending ` + "`- [ ]`" + ` tasks.
2. **Autonomous Checkpointing**: After completing a milestone (or reaching ` + "`checkpoint_turns`" + `/` + "`checkpoint_tokens`" + ` in ` + "`.watcher/config.json`" + `, default ~15 turns) and before ` + "`/clear`" + `, automatically update ` + "`topic.md`" + ` without waiting to be asked, so a fresh session could continue exactly where you are: the user's instructions, constraints and scope decisions quoted verbatim under ` + "`### User instructions (verbatim)`" + ` (including remarks inside pasted issues or specs; keep earlier entries unless replaced), exact file paths touched, architectural decisions & ruled-out approaches with the reason (` + "`### ADR-XXX: <Title>`" + ` under ` + "`## 2. Architectural Decisions (MADR)`" + `), errors and fixes, verification results, the work in progress with the exact next step, and pending ` + "`- [ ]`" + ` next steps, then run ` + "`watcher checkpoint`" + `. A checkpoint does not end the session. Never hardcode active topic state into ` + "`AGENTS.md`" + ` or ` + "`CLAUDE.md`" + `.
3. **Commands**:
   - Checkpoint (at milestones or before ` + "`/clear`" + `): ` + "`watcher checkpoint -m \"<summary>\" --completed \"<task>\" --agent \"<agent>\"`" + `
   - New topic / subtopic: ` + "`watcher topic new \"<Name>\"`" + ` (add ` + "`--parent <id>`" + ` for subtopics)
   - Switch topic: ` + "`watcher switch <id> -m \"<summary>\"`" + ` (then run ` + "`/clear`" + `)
<!-- WATCHER_STATIC_HEADER_END -->
`

const ClaudePointerContent = `# CLAUDE.md

Watcher workspace: read the active topic file: ` + "`$WATCHER_TOPIC_PATH`" + ` if set, otherwise the path printed by ` + "`watcher current --path`" + ` (run it again after ` + "`/clear`" + `). Read that file before coding; never use a repo's ` + "`.watcher/active/topic.md`" + ` copy, which can be stale. Keep verbatim user instructions, MADRs, and the exact next step updated in ` + "`topic.md`" + ` (see ` + "`AGENTS.md`" + `).
- Checkpoint (milestones / pre-` + "`/clear`" + `): ` + "`watcher checkpoint -m \"<summary>\" --completed \"<task>\" --agent \"claude-code\"`" + `
- Branch subtopic: ` + "`watcher topic new \"<Name>\" --parent <active-id>`" + `
`

const GeminiRuleContent = `# Antigravity Watcher Steering Rule

Read the active topic file: ` + "`$WATCHER_TOPIC_PATH`" + ` if set, otherwise the path printed by ` + "`watcher current --path`" + ` (run it again after ` + "`watcher switch`" + `). Read that file before executing tasks; never use a repo's ` + "`.watcher/active/topic.md`" + ` copy, which can be stale. Keep verbatim user instructions, MADRs, and the exact next step updated in ` + "`topic.md`" + ` (see ` + "`AGENTS.md`" + `).
- Checkpoint: ` + "`watcher checkpoint -m \"<summary>\" --completed \"<task>\" --agent \"antigravity-agy\"`" + `
`

const GeminiPointerContent = `# GEMINI.md

Watcher workspace: read the active topic file: ` + "`$WATCHER_TOPIC_PATH`" + ` if set, otherwise the path printed by ` + "`watcher current --path`" + ` (run it again after ` + "`/clear`" + `). Read that file before coding; never use a repo's ` + "`.watcher/active/topic.md`" + ` copy, which can be stale. Keep verbatim user instructions, MADRs, and the exact next step updated in ` + "`topic.md`" + ` (see ` + "`AGENTS.md`" + `).
- Checkpoint: ` + "`watcher checkpoint -m \"<summary>\" --completed \"<task>\" --agent \"gemini\"`" + `
- Branch subtopic: ` + "`watcher topic new \"<Name>\" --parent <active-id>`" + `
`

const CopilotPointerContent = `# Copilot Instructions

Watcher workspace: read the active topic file: ` + "`$WATCHER_TOPIC_PATH`" + ` if set, otherwise the path printed by ` + "`watcher current --path`" + ` (run it again after ` + "`/new`" + `). Read that file before coding; never use a repo's ` + "`.watcher/active/topic.md`" + ` copy, which can be stale. Keep verbatim user instructions, MADRs, and the exact next step updated in ` + "`topic.md`" + ` (see ` + "`AGENTS.md`" + `).
- Checkpoint: ` + "`watcher checkpoint -m \"<summary>\" --completed \"<task>\" --agent \"copilot\"`" + `
- Branch subtopic: ` + "`watcher topic new \"<Name>\" --parent <active-id>`" + `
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
