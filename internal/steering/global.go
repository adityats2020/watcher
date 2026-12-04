package steering

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	GlobalRuleStartMarker = "<!-- WATCHER_GLOBAL_RULE_START -->"
	GlobalRuleEndMarker   = "<!-- WATCHER_GLOBAL_RULE_END -->"
)

const GlobalWatcherRuleContent = `# Watcher Global Steering Rule

## Activation Check
1. If .watcher exists in the workspace (or $WATCHER_TOPIC_PATH / $WATCHER_SESSION_ID is set), run watcher current --path first (especially after /clear or watcher switch) to get the exact active topic.md path.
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
   - Before /clear or /new: Always run watcher checkpoint -m "<summary>" first so decisions and progress are saved.
   - User says "checkpoint" -> Execute: watcher checkpoint -m "<summary>" --completed "<tasks>" --agent "<agent-name>"
   - User says "switch topic to X" -> Execute: watcher switch <X> -m "<summary of work completed>" (and remind user to run /clear or /new, or start a fresh session, so the prior transcript stays on the old topic)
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

	// 3. Codex CLI (~/.codex/instructions.md and ~/.codex/AGENTS.md) - upsert inside markers
	codexDir := filepath.Join(home, ".codex")
	_ = os.MkdirAll(codexDir, 0755)
	codexFile := filepath.Join(codexDir, "instructions.md")
	if err := upsertMarkedMarkdown(codexFile, GlobalWatcherRuleContent); err == nil {
		installedPaths = append(installedPaths, codexFile)
	}
	codexAgentsFile := filepath.Join(codexDir, "AGENTS.md")
	if err := upsertMarkedMarkdown(codexAgentsFile, GlobalWatcherRuleContent); err == nil {
		installedPaths = append(installedPaths, codexAgentsFile)
	}
	codexRulesDir := filepath.Join(codexDir, "rules")
	_ = os.MkdirAll(codexRulesDir, 0755)
	codexRuleFile := filepath.Join(codexRulesDir, "watcher.rules")
	codexWatcherRules := `# Allow Watcher CLI topic, checkpoint, and session commands without confirmation prompts
prefix_rule(
    pattern = ["watcher"],
    decision = "allow",
    justification = "Allow Watcher topic, checkpoint, and session management commands without prompting",
)
`
	if runtime.GOOS == "windows" {
		codexWatcherRules += `prefix_rule(
    pattern = ["watcher.exe"],
    decision = "allow",
    justification = "Allow Watcher topic, checkpoint, and session management commands without prompting",
)
`
	}
	if err := os.WriteFile(codexRuleFile, []byte(codexWatcherRules), 0644); err == nil {
		installedPaths = append(installedPaths, codexRuleFile)
	} else {
		installedPaths = append(installedPaths, fmt.Sprintf("%s (skipped: %v)", codexRuleFile, err))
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

	// 5. Configure StatusLine & Watcher auto-allow permissions in Claude Code (~/.claude/settings.json)
	claudeSettingsFile := filepath.Join(home, ".claude", "settings.json")
	if err := upsertClaudePermissions(claudeSettingsFile, []string{
		"Bash(watcher *)",
		"Bash(watcher)",
		"Read(.watcher/**)",
		"Edit(.watcher/**)",
		"Write(.watcher/**)",
	}); err == nil {
		installedPaths = append(installedPaths, claudeSettingsFile+" (permissions)")
	} else {
		installedPaths = append(installedPaths, fmt.Sprintf("%s (permissions skipped: %v)", claudeSettingsFile, err))
	}
	if err := upsertJSONStatusLine(claudeSettingsFile, map[string]interface{}{
		"type":    "command",
		"command": statuslineCmd,
		"padding": 0,
	}); err == nil {
		installedPaths = append(installedPaths, claudeSettingsFile+" (statusLine)")
	} else {
		installedPaths = append(installedPaths, fmt.Sprintf("%s (statusLine skipped: %v)", claudeSettingsFile, err))
	}
	if err := upsertClaudeHooks(claudeSettingsFile, resolveHookCommand(home, "pre-compact --agent claude"), resolveHookCommand(home, "session-end --agent claude")); err == nil {
		installedPaths = append(installedPaths, claudeSettingsFile+" (hooks: PreCompact, SessionEnd)")
	}

	return installedPaths, nil
}

// GlobalInstallPlan returns the exact list of files and sections modified by InstallGlobalRules without writing to disk.
func GlobalInstallPlan() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("getting user home dir: %w", err)
	}
	return []string{
		filepath.Join(home, ".claude", "rules", "watcher.md") + " (create/overwrite)",
		filepath.Join(home, ".claude", "skills", "watcher", "SKILL.md") + " (create/overwrite)",
		filepath.Join(home, ".gemini", "antigravity", "rules", "watcher.md") + " (create/overwrite)",
		filepath.Join(home, ".codex", "instructions.md") + " (upsert WATCHER_GLOBAL_RULE markers)",
		filepath.Join(home, ".codex", "AGENTS.md") + " (upsert WATCHER_GLOBAL_RULE markers)",
		filepath.Join(home, ".codex", "rules", "watcher.rules") + " (create/overwrite)",
		filepath.Join(home, ".gemini", "antigravity-cli", "settings.json") + " (set statusLine)",
		filepath.Join(home, ".claude", "settings.json") + " (add watcher permissions + statusLine + PreCompact/SessionEnd hooks)",
	}, nil
}

// UninstallGlobalRules cleanly reverts Watcher's global rule files and marked sections.
func UninstallGlobalRules() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("getting user home dir: %w", err)
	}

	var reverted []string
	ownedFiles := []string{
		filepath.Join(home, ".claude", "rules", "watcher.md"),
		filepath.Join(home, ".claude", "skills", "watcher", "SKILL.md"),
		filepath.Join(home, ".gemini", "antigravity", "rules", "watcher.md"),
		filepath.Join(home, ".codex", "rules", "watcher.rules"),
	}
	for _, f := range ownedFiles {
		if _, err := os.Stat(f); err == nil {
			if err := os.Remove(f); err == nil {
				reverted = append(reverted, f+" (removed)")
			}
		}
	}

	for _, mf := range []string{
		filepath.Join(home, ".codex", "instructions.md"),
		filepath.Join(home, ".codex", "AGENTS.md"),
	} {
		if stripMarkedMarkdown(mf) {
			reverted = append(reverted, mf+" (stripped WATCHER_GLOBAL_RULE block)")
		}
	}

	return reverted, nil
}

func stripMarkedMarkdown(filePath string) bool {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	existing := string(data)
	startIdx := strings.Index(existing, GlobalRuleStartMarker)
	endIdx := strings.Index(existing, GlobalRuleEndMarker)
	if startIdx == -1 || endIdx == -1 || endIdx <= startIdx {
		return false
	}
	before := strings.TrimRight(existing[:startIdx], "\r\n")
	after := strings.TrimLeft(existing[endIdx+len(GlobalRuleEndMarker):], "\r\n")
	var updated string
	if before != "" && after != "" {
		updated = before + "\n\n" + after
	} else {
		updated = before + after
	}
	if updated == "" {
		return os.Remove(filePath) == nil
	}
	return os.WriteFile(filePath, []byte(updated+"\n"), 0644) == nil
}

func resolveStatuslineCommand(home string) string {
	// Check common Go install locations first so statusLine works even if subshell PATH is minimal
	exeName := "watcher"
	if runtime.GOOS == "windows" {
		exeName = "watcher.exe"
	}

	candidates := []string{
		filepath.Join(home, "go", "bin", exeName),
		filepath.Join(home, ".local", "bin", exeName),
	}
	if gopath := strings.TrimSpace(os.Getenv("GOPATH")); gopath != "" {
		candidates = append([]string{filepath.Join(gopath, "bin", exeName)}, candidates...)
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

func resolveHookCommand(home, hookArgs string) string {
	sl := resolveStatuslineCommand(home)
	if strings.HasSuffix(sl, " statusline") {
		return strings.TrimSuffix(sl, "statusline") + "hook " + hookArgs
	}
	return "watcher hook " + hookArgs
}

func upsertClaudeHooks(filePath, preCompactCmd, sessionEndCmd string) error {
	settings := make(map[string]interface{})
	if data, err := os.ReadFile(filePath); err == nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &settings); err != nil {
			return fmt.Errorf("parsing existing settings JSON: %w", err)
		}
	}
	hooks, ok := settings["hooks"].(map[string]interface{})
	if !ok || hooks == nil {
		hooks = make(map[string]interface{})
	}
	for event, cmd := range map[string]string{
		"PreCompact": preCompactCmd,
		"SessionEnd": sessionEndCmd,
	} {
		existing, _ := hooks[event].([]interface{})
		already := false
		for _, item := range existing {
			if b, err := json.Marshal(item); err == nil && strings.Contains(string(b), "watcher hook ") {
				already = true
				break
			}
		}
		if !already {
			existing = append(existing, map[string]interface{}{
				"hooks": []map[string]interface{}{
					{"type": "command", "command": cmd},
				},
			})
			hooks[event] = existing
		}
	}
	settings["hooks"] = hooks
	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return err
	}
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filePath, append(out, '\n'), 0644)
}

func upsertMarkedMarkdown(filePath, content string) error {
	wrapped := GlobalRuleStartMarker + "\n" + strings.TrimSpace(content) + "\n" + GlobalRuleEndMarker + "\n"

	data, err := os.ReadFile(filePath)
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return os.WriteFile(filePath, []byte(wrapped), 0644)
	}

	existing := string(data)
	startIdx := strings.Index(existing, GlobalRuleStartMarker)
	endIdx := strings.Index(existing, GlobalRuleEndMarker)
	if startIdx >= 0 && endIdx > startIdx {
		afterEnd := existing[endIdx+len(GlobalRuleEndMarker):]
		afterEnd = strings.TrimLeft(afterEnd, "\r\n")
		beforeStart := strings.TrimRight(existing[:startIdx], "\r\n")

		var updated strings.Builder
		if beforeStart != "" {
			updated.WriteString(beforeStart)
			updated.WriteString("\n\n")
		}
		updated.WriteString(strings.TrimSuffix(wrapped, "\n"))
		if afterEnd != "" {
			updated.WriteString("\n\n")
			updated.WriteString(afterEnd)
		} else {
			updated.WriteByte('\n')
		}
		return os.WriteFile(filePath, []byte(updated.String()), 0644)
	}

	if strings.Contains(existing, "# Watcher Global Steering Rule") {
		// Existing unmanaged Watcher rule already present; do not duplicate or wipe surrounding instructions
		return nil
	}

	combined := strings.TrimRight(existing, "\r\n") + "\n\n" + wrapped
	return os.WriteFile(filePath, []byte(combined), 0644)
}

func upsertJSONStatusLine(settingsPath string, statusLineConfig map[string]interface{}) error {
	settings := make(map[string]interface{})
	if data, err := os.ReadFile(settingsPath); err == nil {
		if len(bytes.TrimSpace(data)) > 0 {
			if err := json.Unmarshal(data, &settings); err != nil {
				return fmt.Errorf("parsing %s: %w", settingsPath, err)
			}
			if slMap, ok := settings["statusLine"].(map[string]interface{}); ok {
				if existingCmd, ok := slMap["command"].(string); ok && strings.TrimSpace(existingCmd) != "" && !strings.Contains(existingCmd, "watcher") {
					_ = os.WriteFile(settingsPath+".watcher.bak", data, 0644)
				}
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return err
	}
	settings["statusLine"] = statusLineConfig

	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath, append(out, '\n'), 0644)
}

func upsertClaudePermissions(settingsPath string, requiredAllows []string) error {
	settings := make(map[string]interface{})
	if data, err := os.ReadFile(settingsPath); err == nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &settings); err != nil {
			return fmt.Errorf("parsing %s: %w", settingsPath, err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return err
	}

	perms, _ := settings["permissions"].(map[string]interface{})
	if perms == nil {
		perms = make(map[string]interface{})
	}
	denied := make(map[string]bool)
	if rawDeny, ok := perms["deny"].([]interface{}); ok {
		for _, item := range rawDeny {
			if s, ok := item.(string); ok && s != "" {
				denied[s] = true
			}
		}
	}
	var allowList []string
	seen := make(map[string]bool)
	if rawAllow, ok := perms["allow"].([]interface{}); ok {
		for _, item := range rawAllow {
			if s, ok := item.(string); ok && s != "" && !seen[s] {
				allowList = append(allowList, s)
				seen[s] = true
			}
		}
	}
	for _, req := range requiredAllows {
		if !seen[req] && !denied[req] {
			allowList = append(allowList, req)
			seen[req] = true
		}
	}
	perms["allow"] = allowList
	settings["permissions"] = perms

	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath, append(out, '\n'), 0644)
}
