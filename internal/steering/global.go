package steering

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const GlobalWatcherRuleContent = `# Watcher Global Steering Rule

## Activation Check
1. Check if environment variable $WATCHER_TOPIC_PATH is set.
2. Otherwise, check if .watcher/active/topic.md exists in current directory or any parent.
3. If NEITHER exists, ignore this rule entirely and proceed normally.

## Watcher Topic Protocol (When Active)
You are operating within an active Watcher Knowledge Base.
1. Context Orientation: Read the active topic.md before taking action. Adhere to its goals and recorded Architectural Decision Records (MADRs).
2. In-Flight Knowledge Capture: Whenever an important technical decision is made, record it under "## 2. Architectural Decisions (MADR)" in the active topic.md and run watcher checkpoint.
3. Turn-Threshold Nudge (Turns 15–20):
   When reaching ~15–20 turns and completing a milestone, proactively ask the user:
   "We have completed [milestone]. Would you like me to checkpoint our progress to topic.md so you have a clean slate to continue?"
4. Natural Language Action Routing:
   - User says "checkpoint" -> Execute: watcher checkpoint -m "<summary>" --completed "<tasks>" --agent "<agent-name>"
   - User says "switch topic to X" -> Execute: watcher switch <X>
   - User says "new topic X" -> Execute: watcher topic new "<X>"
   - User says "subtopic X" -> Execute: watcher topic new "<X>" --parent <active-id>
`

const ClaudeSkillContent = `---
description: Natural language topic and checkpoint management for Watcher
allowed-tools: ["Bash", "GlobTool", "FileEdit"]
---
You manage the Watcher Knowledge Base for this project.

When user prompts for topic operations:
- Checkpoint: Run 'watcher checkpoint -m "$ARGUMENTS"'
- Switch Topic: Run 'watcher switch $ARGUMENTS'
- New Topic/Subtopic: Run 'watcher topic new $ARGUMENTS'

Always verify that .watcher/active/topic.md exists before modifying.
`

// InstallGlobalRules installs steering rules into Claude, Antigravity, and Codex global configs.
func InstallGlobalRules() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("getting user home dir: %w", err)
	}

	var installedPaths []string

	// 1. Claude Code (~/.claude/rules/watcher.md and ~/.claude/skills/watcher/SKILL.md)
	claudeRulesDir := filepath.Join(home, ".claude", "rules")
	_ = os.MkdirAll(claudeRulesDir, 0755)
	claudeRuleFile := filepath.Join(claudeRulesDir, "watcher.md")
	if err := os.WriteFile(claudeRuleFile, []byte(GlobalWatcherRuleContent), 0644); err == nil {
		installedPaths = append(installedPaths, claudeRuleFile)
	}

	claudeSkillDir := filepath.Join(home, ".claude", "skills", "watcher")
	_ = os.MkdirAll(claudeSkillDir, 0755)
	claudeSkillFile := filepath.Join(claudeSkillDir, "SKILL.md")
	if err := os.WriteFile(claudeSkillFile, []byte(ClaudeSkillContent), 0644); err == nil {
		installedPaths = append(installedPaths, claudeSkillFile)
	}

	// 2. Google Antigravity (~/.gemini/antigravity/rules/watcher.md)
	agyRulesDir := filepath.Join(home, ".gemini", "antigravity", "rules")
	_ = os.MkdirAll(agyRulesDir, 0755)
	agyRuleFile := filepath.Join(agyRulesDir, "watcher.md")
	if err := os.WriteFile(agyRuleFile, []byte(GlobalWatcherRuleContent), 0644); err == nil {
		installedPaths = append(installedPaths, agyRuleFile)
	}

	// 3. Codex CLI (~/.codex/instructions.md)
	codexDir := filepath.Join(home, ".codex")
	_ = os.MkdirAll(codexDir, 0755)
	codexFile := filepath.Join(codexDir, "instructions.md")
	if err := os.WriteFile(codexFile, []byte(GlobalWatcherRuleContent), 0644); err == nil {
		installedPaths = append(installedPaths, codexFile)
	}

	// 4. Configure StatusLine in Antigravity CLI (~/.gemini/antigravity-cli/settings.json)
	statuslineCmd := resolveStatuslineCommand(home)
	agyCliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	_ = os.MkdirAll(agyCliDir, 0755)
	agySettingsFile := filepath.Join(agyCliDir, "settings.json")
	if err := upsertJSONStatusLine(agySettingsFile, map[string]interface{}{
		"type":               "command",
		"command":            statuslineCmd,
		"padding":            0,
		"enabled":            true,
		"stack_with_default": true,
		"stackWithDefault":   true,
	}); err == nil {
		installedPaths = append(installedPaths, agySettingsFile+" (statusLine)")
	}

	// 5. Configure StatusLine in Claude Code (~/.claude/settings.json)
	claudeSettingsFile := filepath.Join(home, ".claude", "settings.json")
	if err := upsertJSONStatusLine(claudeSettingsFile, map[string]interface{}{
		"type":    "command",
		"command": statuslineCmd,
		"padding": 0,
	}); err == nil {
		installedPaths = append(installedPaths, claudeSettingsFile+" (statusLine)")
	}

	return installedPaths, nil
}

func resolveStatuslineCommand(home string) string {
	// Check common Go install locations first so statusLine works even if subshell PATH is minimal
	exeName := "watcher"
	if runtime.GOOS == "windows" {
		exeName = "watcher.exe"
	}

	candidates := []string{
		filepath.Join(home, "go-sdk", "go", "bin", exeName),
		filepath.Join(home, "go", "bin", exeName),
	}
	if p, err := exec.LookPath(exeName); err == nil {
		candidates = append([]string{p}, candidates...)
	}
	if exe, err := os.Executable(); err == nil && !strings.Contains(exe, "go-build") && !strings.Contains(exe, ".test") {
		candidates = append([]string{exe}, candidates...)
	}

	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			clean := filepath.ToSlash(c)
			if strings.Contains(clean, " ") {
				return fmt.Sprintf("\"%s\" statusline", clean)
			}
			return fmt.Sprintf("%s statusline", clean)
		}
	}

	return "watcher statusline"
}

func upsertJSONStatusLine(settingsPath string, statusLineConfig map[string]interface{}) error {
	settings := make(map[string]interface{})
	if data, err := os.ReadFile(settingsPath); err == nil && len(data) > 0 {
		_ = json.Unmarshal(data, &settings)
	}
	settings["statusLine"] = statusLineConfig

	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath, append(out, '\n'), 0644)
}
