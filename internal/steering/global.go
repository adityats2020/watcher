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

- **Activation:** Active if $WATCHER_TOPIC_PATH or $WATCHER_SESSION_ID is set, or a .watcher directory exists in the workspace, a parent directory, or your home directory; otherwise ignore this rule.
- **Orientation:** The active topic file is $WATCHER_TOPIC_PATH if set; otherwise the path printed by watcher current --path (run it again after /clear or watcher switch). Read that file before acting and follow its Goal and "## 2. Architectural Decisions (MADR)". Do not read or edit a repo's .watcher/active/topic.md directly: it can be a stale copy of a different topic.
- **Capture (Autonomous):** After completing a milestone (or reaching checkpoint_turns/checkpoint_tokens in .watcher/config.json, default ~15 turns), automatically update that topic file without waiting to be asked, so that a fresh session that never saw this conversation could continue exactly where you are: (1) under "### User instructions (verbatim)" in section 1, quote every instruction, preference, constraint or scope decision the user gave, in their own words, including casual remarks that narrow or widen the scope and such remarks inside issues, specs or documents they pasted; do not paraphrase, and keep earlier entries unless the user replaced them (mark "replaces: ..."); (2) key decisions and ruled-out approaches, with the reason, under "## 2. Architectural Decisions (MADR)"; (3) exact file paths touched, errors hit and how they were fixed, verification commands and pass/fail results; (4) the work in progress and the exact next step. Then run watcher checkpoint -m "<summary>". A checkpoint does not end the session: keep working. Afterward, advise the user if /clear is recommended.
- **Commands:**
  - Before /clear or /new, or on "checkpoint": watcher checkpoint -m "<summary>" --completed "<tasks>" --agent "<agent>"
  - "switch topic to X": watcher switch <X> -m "<summary>" (then advise /clear or /new)
  - "new topic X" / "subtopic X": watcher topic new "<X>" (add --parent <active-id> for subtopics)
`

const ClaudeSkillContent = `---
description: Natural language topic and checkpoint management for Watcher
allowed-tools: ["Bash", "GlobTool", "FileEdit"]
---
You manage the Watcher Knowledge Base for this project.

When checkpointing to the active topic file ($WATCHER_TOPIC_PATH, else the path from watcher current --path) before /clear or at milestones, write it so a fresh session could continue exactly where you are, and capture:
- The user's instructions, preferences, constraints and scope decisions, quoted verbatim under ### User instructions (verbatim) in section 1 (including remarks inside issues or specs they pasted; keep earlier entries unless replaced)
- Exact file paths modified or investigated
- Architectural decisions and ruled-out approaches, with the reason (under ## 2. Architectural Decisions (MADR))
- Errors hit and how they were fixed; verification commands run and their pass/fail results
- The work in progress and the exact next step, plus pending next steps (- [ ])

A checkpoint does not end the session: keep working unless the user chooses to /clear.

Commands:
- Checkpoint: Run 'watcher checkpoint -m "$ARGUMENTS"'
- Switch Topic: Run 'watcher switch $ARGUMENTS'
- New Topic/Subtopic: Run 'watcher topic new $ARGUMENTS'

Always resolve the topic file ($WATCHER_TOPIC_PATH, else watcher current --path) and verify it exists before modifying.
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

	// 2. Google Antigravity (~/.gemini/antigravity/rules/watcher.md + ~/.gemini/config/hooks.json)
	agyRulesDir := filepath.Join(home, ".gemini", "antigravity", "rules")
	_ = os.MkdirAll(agyRulesDir, 0755)
	agyRuleFile := filepath.Join(agyRulesDir, "watcher.md")
	if err := os.WriteFile(agyRuleFile, []byte(GlobalWatcherRuleContent), 0644); err == nil {
		installedPaths = append(installedPaths, agyRuleFile)
	}
	agyHooksFile := filepath.Join(home, ".gemini", "config", "hooks.json")
	if err := upsertAntigravityHooks(agyHooksFile, resolveHookCommand(home, "session-start --agent agy")); err == nil {
		installedPaths = append(installedPaths, agyHooksFile+" (hooks: SessionStart)")
	} else {
		installedPaths = append(installedPaths, fmt.Sprintf("%s (hooks skipped: %v)", agyHooksFile, err))
	}

	// 2b. Gemini CLI (~/.gemini/GEMINI.md + ~/.gemini/settings.json hooks)
	geminiDir := filepath.Join(home, ".gemini")
	_ = os.MkdirAll(geminiDir, 0755)
	geminiMdFile := filepath.Join(geminiDir, "GEMINI.md")
	if err := upsertMarkedMarkdown(geminiMdFile, GlobalWatcherRuleContent); err == nil {
		installedPaths = append(installedPaths, geminiMdFile)
	}
	geminiSettingsFile := filepath.Join(geminiDir, "settings.json")
	if err := upsertEventHooks(geminiSettingsFile, map[string]string{
		"PreCompress":  resolveHookCommand(home, "pre-compact --agent gemini"),
		"SessionStart": resolveHookCommand(home, "session-start --agent gemini"),
		"SessionEnd":   resolveHookCommand(home, "session-end --agent gemini"),
		"BeforeTool":   resolveHookCommand(home, "pre-tool --agent gemini"),
		"AfterTool":    resolveHookCommand(home, "post-tool --agent gemini"),
		"Notification": resolveHookCommand(home, "notification --agent gemini"),
		"AfterAgent":   resolveHookCommand(home, "stop --agent gemini"),
	}, "*"); err == nil {
		installedPaths = append(installedPaths, geminiSettingsFile+" (hooks: PreCompress, SessionStart, SessionEnd, Hub Status)")
	} else {
		installedPaths = append(installedPaths, fmt.Sprintf("%s (hooks skipped: %v)", geminiSettingsFile, err))
	}

	// 3. Codex CLI (~/.codex/instructions.md, ~/.codex/AGENTS.md, ~/.codex/rules/watcher.rules, ~/.codex/hooks.json)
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
	codexHooksFile := filepath.Join(codexDir, "hooks.json")
	if err := upsertEventHooks(codexHooksFile, map[string]string{
		"PreCompact":   resolveHookCommand(home, "pre-compact --agent codex"),
		"SessionStart": resolveHookCommand(home, "session-start --agent codex"),
	}, ""); err == nil {
		installedPaths = append(installedPaths, codexHooksFile+" (hooks: PreCompact, SessionStart)")
	} else {
		installedPaths = append(installedPaths, fmt.Sprintf("%s (hooks skipped: %v)", codexHooksFile, err))
	}

	// 3b. GitHub Copilot CLI (~/.copilot/hooks/watcher.json)
	copilotHooksFile := filepath.Join(home, ".copilot", "hooks", "watcher.json")
	if err := writeCopilotHooks(
		copilotHooksFile,
		resolveHookCommand(home, "session-start --agent copilot"),
		resolveHookCommand(home, "session-end --agent copilot"),
	); err == nil {
		installedPaths = append(installedPaths, copilotHooksFile+" (hooks: sessionStart, sessionEnd)")
	} else {
		installedPaths = append(installedPaths, fmt.Sprintf("%s (hooks skipped: %v)", copilotHooksFile, err))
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
	globalWatcherDir := filepath.Join(home, ".watcher")
	if err := upsertClaudePermissions(claudeSettingsFile, []string{
		"Bash(watcher *)",
		"Bash(watcher)",
		"Read(.watcher/**)",
		"Edit(.watcher/**)",
		"Write(.watcher/**)",
		"Read(~/.watcher/**)",
		"Edit(~/.watcher/**)",
		"Write(~/.watcher/**)",
	}, []string{globalWatcherDir}); err == nil {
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
	if err := upsertClaudeHooks(claudeSettingsFile, home); err == nil {
		installedPaths = append(installedPaths, claudeSettingsFile+" (hooks: PreCompact, SessionStart, SessionEnd, Hub Status)")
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
		filepath.Join(home, ".gemini", "config", "hooks.json") + " (upsert watcher SessionStart hook)",
		filepath.Join(home, ".gemini", "GEMINI.md") + " (upsert WATCHER_GLOBAL_RULE markers)",
		filepath.Join(home, ".gemini", "settings.json") + " (add PreCompress/SessionStart/SessionEnd hooks)",
		filepath.Join(home, ".codex", "instructions.md") + " (upsert WATCHER_GLOBAL_RULE markers)",
		filepath.Join(home, ".codex", "AGENTS.md") + " (upsert WATCHER_GLOBAL_RULE markers)",
		filepath.Join(home, ".codex", "rules", "watcher.rules") + " (create/overwrite)",
		filepath.Join(home, ".codex", "hooks.json") + " (add PreCompact/SessionStart hooks)",
		filepath.Join(home, ".copilot", "hooks", "watcher.json") + " (create/overwrite sessionStart/sessionEnd hooks)",
		filepath.Join(home, ".gemini", "antigravity-cli", "settings.json") + " (set statusLine)",
		filepath.Join(home, ".claude", "settings.json") + " (add watcher permissions + statusLine + PreCompact/SessionStart/SessionEnd hooks)",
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
		filepath.Join(home, ".copilot", "hooks", "watcher.json"),
	}
	for _, f := range ownedFiles {
		if _, err := os.Stat(f); err == nil {
			if err := os.Remove(f); err == nil {
				reverted = append(reverted, f+" (removed)")
			}
		}
	}

	for _, mf := range []string{
		filepath.Join(home, ".gemini", "GEMINI.md"),
		filepath.Join(home, ".codex", "instructions.md"),
		filepath.Join(home, ".codex", "AGENTS.md"),
	} {
		if stripMarkedMarkdown(mf) {
			reverted = append(reverted, mf+" (stripped WATCHER_GLOBAL_RULE block)")
		}
	}

	agyHooksFile := filepath.Join(home, ".gemini", "config", "hooks.json")
	if removeAntigravityHooks(agyHooksFile) {
		reverted = append(reverted, agyHooksFile+" (removed watcher hook)")
	}

	// Event hooks merged into shared settings files (Claude Code, Gemini CLI, Codex CLI).
	for _, hf := range []string{
		filepath.Join(home, ".claude", "settings.json"),
		filepath.Join(home, ".gemini", "settings.json"),
		filepath.Join(home, ".codex", "hooks.json"),
	} {
		if n := removeEventHooks(hf); n > 0 {
			reverted = append(reverted, fmt.Sprintf("%s (removed %d watcher hook(s))", hf, n))
		}
	}

	return reverted, nil
}

// isWatcherHookCommand reports whether a hook command was installed by Watcher
// (any form produced by resolveHookCommand: "watcher hook ...", "<path>/watcher.exe hook ...").
func isWatcherHookCommand(cmd string) bool {
	c := strings.ToLower(filepath.ToSlash(cmd))
	if !strings.Contains(c, "watcher") {
		return false
	}
	for _, ev := range []string{"pre-compact", "session-start", "session-end", "pre-prompt", "permission-request", "notification", "pre-tool", "post-tool", "stop"} {
		if strings.Contains(c, " hook "+ev) {
			return true
		}
	}
	return false
}

// removeEventHooks deletes Watcher command hooks from a {"hooks": {"<Event>": [...]}} settings
// file, leaving every other hook and setting untouched. It returns the number of hooks removed.
func removeEventHooks(filePath string) int {
	data, err := os.ReadFile(filePath)
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return 0
	}
	settings := make(map[string]interface{})
	if err := json.Unmarshal(data, &settings); err != nil {
		return 0
	}
	hooks, ok := settings["hooks"].(map[string]interface{})
	if !ok {
		return 0
	}
	removed := 0
	for event, raw := range hooks {
		groups, ok := raw.([]interface{})
		if !ok {
			continue
		}
		var keptGroups []interface{}
		for _, g := range groups {
			gm, ok := g.(map[string]interface{})
			if !ok {
				keptGroups = append(keptGroups, g)
				continue
			}
			inner, ok := gm["hooks"].([]interface{})
			if !ok {
				keptGroups = append(keptGroups, g)
				continue
			}
			var keptInner []interface{}
			for _, h := range inner {
				if hm, ok := h.(map[string]interface{}); ok {
					if cmd, _ := hm["command"].(string); isWatcherHookCommand(cmd) {
						removed++
						continue
					}
				}
				keptInner = append(keptInner, h)
			}
			if len(keptInner) == 0 {
				continue
			}
			gm["hooks"] = keptInner
			keptGroups = append(keptGroups, gm)
		}
		if len(keptGroups) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = keptGroups
		}
	}
	if removed == 0 {
		return 0
	}
	if len(hooks) == 0 {
		delete(settings, "hooks")
	}
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return 0
	}
	if err := os.WriteFile(filePath, append(out, '\n'), 0644); err != nil {
		return 0
	}
	return removed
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

func upsertClaudeHooks(filePath, home string) error {
	return upsertEventHooks(filePath, map[string]string{
		"PreCompact":        resolveHookCommand(home, "pre-compact --agent claude"),
		"SessionStart":      resolveHookCommand(home, "session-start --agent claude"),
		"SessionEnd":        resolveHookCommand(home, "session-end --agent claude"),
		"PermissionRequest": resolveHookCommand(home, "permission-request --agent claude"),
		"Notification":      resolveHookCommand(home, "notification --agent claude"),
		"PreToolUse":        resolveHookCommand(home, "pre-tool --agent claude"),
		"PostToolUse":       resolveHookCommand(home, "post-tool --agent claude"),
		"UserPromptSubmit":  resolveHookCommand(home, "pre-prompt --agent claude"),
		"Stop":              resolveHookCommand(home, "stop --agent claude"),
	}, "")
}

// upsertEventHooks merges Watcher command hooks into a settings/hooks JSON file using the
// standard {"hooks": {"<Event>": [{"matcher": ..., "hooks": [{"type":"command","command":...}]}]}}
// schema used by Claude Code, Gemini CLI, and Codex CLI.
func upsertEventHooks(filePath string, eventCmds map[string]string, matcher string) error {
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
	for event, cmd := range eventCmds {
		existing, _ := hooks[event].([]interface{})
		already := false
		for _, item := range existing {
			if b, err := json.Marshal(item); err == nil && strings.Contains(string(b), "watcher hook ") {
				already = true
				break
			}
		}
		if !already {
			entry := map[string]interface{}{
				"hooks": []map[string]interface{}{
					{"type": "command", "command": cmd},
				},
			}
			if matcher != "" {
				entry["matcher"] = matcher
			}
			existing = append(existing, entry)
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

// upsertAntigravityHooks merges a top-level "watcher" hook entry into ~/.gemini/config/hooks.json
// using Antigravity's named-hook schema with flat SessionStart handlers.
func upsertAntigravityHooks(filePath, sessionStartCmd string) error {
	doc := make(map[string]interface{})
	if data, err := os.ReadFile(filePath); err == nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("parsing existing Antigravity hooks JSON: %w", err)
		}
	}
	doc["watcher"] = map[string]interface{}{
		"SessionStart": []map[string]interface{}{
			{
				"type":    "command",
				"command": sessionStartCmd,
				"timeout": 10,
			},
		},
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return err
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filePath, append(out, '\n'), 0644)
}

func removeAntigravityHooks(filePath string) bool {
	data, err := os.ReadFile(filePath)
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return false
	}
	doc := make(map[string]interface{})
	if err := json.Unmarshal(data, &doc); err != nil {
		return false
	}
	if _, ok := doc["watcher"]; !ok {
		return false
	}
	delete(doc, "watcher")
	if len(doc) == 0 {
		return os.Remove(filePath) == nil
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false
	}
	return os.WriteFile(filePath, append(out, '\n'), 0644) == nil
}

// writeCopilotHooks writes ~/.copilot/hooks/watcher.json using GitHub Copilot CLI's v1 hook schema.
func writeCopilotHooks(filePath, sessionStartCmd, sessionEndCmd string) error {
	ps := func(cmd string) string {
		if strings.HasPrefix(cmd, "\"") {
			return "& " + cmd // PowerShell runs a quoted executable path only via the call operator
		}
		return cmd
	}
	payload := map[string]interface{}{
		"version": 1,
		"hooks": map[string]interface{}{
			"sessionStart": []map[string]interface{}{
				{
					"type":       "command",
					"bash":       sessionStartCmd,
					"powershell": ps(sessionStartCmd),
					"timeoutSec": 10,
				},
			},
			"sessionEnd": []map[string]interface{}{
				{
					"type":       "command",
					"bash":       sessionEndCmd,
					"powershell": ps(sessionEndCmd),
					"timeoutSec": 10,
				},
			},
		},
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return err
	}
	out, err := json.MarshalIndent(payload, "", "  ")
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

func upsertClaudePermissions(settingsPath string, requiredAllows []string, additionalDirs []string) error {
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

	var addDirs []string
	seenDir := make(map[string]bool)
	if rawDirs, ok := perms["additionalDirectories"].([]interface{}); ok {
		for _, item := range rawDirs {
			if s, ok := item.(string); ok && s != "" && !seenDir[s] {
				addDirs = append(addDirs, s)
				seenDir[s] = true
			}
		}
	}
	for _, d := range additionalDirs {
		if d != "" && !seenDir[d] {
			addDirs = append(addDirs, d)
			seenDir[d] = true
		}
	}
	if len(addDirs) > 0 {
		perms["additionalDirectories"] = addDirs
	}

	settings["permissions"] = perms

	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath, append(out, '\n'), 0644)
}
