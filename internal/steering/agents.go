package steering

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/watcher-org/watcher/internal/topic"
)

const StaticAgentsMarkdown = `# AGENTS.md

<!-- WATCHER_STATIC_HEADER_START -->
## Active Workspace Context: watcher
Check if environment variable $WATCHER_TOPIC_PATH is set or if '.watcher/active/topic.md' exists.
If present, read it before executing any task. Follow its goals, adhere to its Architectural Decisions (MADR), and record new decisions and checkpoints.
<!-- WATCHER_STATIC_HEADER_END -->
`

const ClaudePointerContent = `# CLAUDE.md
See AGENTS.md for workspace rules and active topic context.
`

const GeminiRuleContent = `# Antigravity Watcher Rule
See AGENTS.md and .watcher/active/topic.md for active topic objectives and architecture decisions.
`

// EnsureStaticSteeringFiles scaffolds the static zero-diff steering files into a project.
func EnsureStaticSteeringFiles(rootDir string) error {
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

	geminiDir := filepath.Join(rootDir, ".gemini", "rules")
	_ = os.MkdirAll(geminiDir, 0755)
	geminiFile := filepath.Join(geminiDir, "watcher.md")
	if _, err := os.Stat(geminiFile); os.IsNotExist(err) {
		_ = os.WriteFile(geminiFile, []byte(GeminiRuleContent), 0644)
	}

	return nil
}

// InitWatcherWorkspace initializes .watcher directory structure in rootDir and scaffolds a starter topic if empty.
func InitWatcherWorkspace(rootDir string) error {
	watcherDir := filepath.Join(rootDir, ".watcher")
	for _, sub := range []string{"topics", "history", "locks"} {
		if err := os.MkdirAll(filepath.Join(watcherDir, sub), 0755); err != nil {
			return fmt.Errorf("creating .watcher/%s: %w", sub, err)
		}
	}

	if err := EnsureStaticSteeringFiles(rootDir); err != nil {
		return err
	}

	// Auto-scaffold starter dogfood topic if no topics exist yet
	topicsDir := filepath.Join(watcherDir, "topics")
	entries, err := os.ReadDir(topicsDir)
	if err == nil && len(entries) == 0 {
		top, err := topic.CreateTopic(rootDir, "getting-started", "Quickstart & Topic Guide", []string{"onboarding", "tutorial"}, "")
		if err == nil {
			_ = SetActiveTopic(rootDir, top)
		}
	}

	return nil
}
