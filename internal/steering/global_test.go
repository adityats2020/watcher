package steering

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallGlobalRulesFreshAndIdempotent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	paths, err := InstallGlobalRules()
	if err != nil {
		t.Fatalf("InstallGlobalRules failed: %v", err)
	}
	if len(paths) == 0 {
		t.Fatalf("expected installed paths, got none")
	}

	codexRules := filepath.Join(home, ".codex", "rules", "watcher.rules")
	data, err := os.ReadFile(codexRules)
	if err != nil {
		t.Fatalf("expected %s to exist: %v", codexRules, err)
	}
	if !strings.Contains(string(data), `pattern = ["watcher"]`) || !strings.Contains(string(data), `decision = "allow"`) {
		t.Errorf("unexpected watcher.rules content:\n%s", string(data))
	}

	claudeSettings := filepath.Join(home, ".claude", "settings.json")
	raw, err := os.ReadFile(claudeSettings)
	if err != nil {
		t.Fatalf("expected %s to exist: %v", claudeSettings, err)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid claude settings JSON: %v", err)
	}
	perms, _ := parsed["permissions"].(map[string]interface{})
	allow, _ := perms["allow"].([]interface{})
	if len(allow) < 5 {
		t.Errorf("expected at least 5 watcher allow rules, got %v", allow)
	}

	// Idempotent second run must not duplicate allow rules or hooks
	if _, err := InstallGlobalRules(); err != nil {
		t.Fatalf("second InstallGlobalRules failed: %v", err)
	}
	raw2, _ := os.ReadFile(claudeSettings)
	var parsed2 map[string]interface{}
	_ = json.Unmarshal(raw2, &parsed2)
	allow2 := parsed2["permissions"].(map[string]interface{})["allow"].([]interface{})
	if len(allow2) != len(allow) {
		t.Errorf("expected idempotent allow list length %d, got %d", len(allow), len(allow2))
	}

	// Verify cross-AI hooks & rules were installed cleanly
	for _, check := range []struct {
		path    string
		substrs []string
	}{
		{filepath.Join(home, ".gemini", "config", "hooks.json"), []string{`"watcher"`, `"SessionStart"`, `session-start --agent agy`}},
		{filepath.Join(home, ".gemini", "GEMINI.md"), []string{GlobalRuleStartMarker, `User instructions (verbatim)`}},
		{filepath.Join(home, ".gemini", "settings.json"), []string{`"PreCompress"`, `"SessionStart"`, `"SessionEnd"`, `--agent gemini`}},
		{filepath.Join(home, ".codex", "hooks.json"), []string{`"PreCompact"`, `"SessionStart"`, `--agent codex`}},
		{filepath.Join(home, ".copilot", "hooks", "watcher.json"), []string{`"sessionStart"`, `"sessionEnd"`, `--agent copilot`}},
	} {
		b, err := os.ReadFile(check.path)
		if err != nil {
			t.Fatalf("expected %s to exist: %v", check.path, err)
		}
		for _, sub := range check.substrs {
			if !strings.Contains(string(b), sub) {
				t.Errorf("%s missing %q:\n%s", check.path, sub, string(b))
			}
		}
	}

	// Verify UninstallGlobalRules cleans up owned files and Antigravity watcher hook
	if _, err := UninstallGlobalRules(); err != nil {
		t.Fatalf("UninstallGlobalRules failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".copilot", "hooks", "watcher.json")); !os.IsNotExist(err) {
		t.Errorf("expected copilot watcher.json to be removed on uninstall")
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini", "config", "hooks.json")); !os.IsNotExist(err) {
		t.Errorf("expected empty Antigravity hooks.json to be removed on uninstall")
	}
}

func TestInstallGlobalRulesPreservesExistingUserSettingsAndRespectsDeny(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	claudeDir := filepath.Join(home, ".claude")
	_ = os.MkdirAll(claudeDir, 0755)
	claudeSettings := filepath.Join(claudeDir, "settings.json")
	existingClaude := `{
  "theme": "dark-daltonized",
  "statusLine": {
    "type": "command",
    "command": "custom-starship-line"
  },
  "permissions": {
    "allow": ["Bash(git status)", "Bash(watcher)"],
    "deny": ["Edit(.watcher/**)"]
  }
}
`
	if err := os.WriteFile(claudeSettings, []byte(existingClaude), 0644); err != nil {
		t.Fatal(err)
	}

	codexDir := filepath.Join(home, ".codex")
	codexRulesDir := filepath.Join(codexDir, "rules")
	_ = os.MkdirAll(codexRulesDir, 0755)
	defaultRules := filepath.Join(codexRulesDir, "default.rules")
	_ = os.WriteFile(defaultRules, []byte("# user custom rule\n"), 0644)
	codexAgents := filepath.Join(codexDir, "AGENTS.md")
	_ = os.WriteFile(codexAgents, []byte("# User Custom Codex Rules\nKeep my rules.\n"), 0644)

	if _, err := InstallGlobalRules(); err != nil {
		t.Fatalf("InstallGlobalRules failed: %v", err)
	}

	// Custom statusLine backed up
	bakData, err := os.ReadFile(claudeSettings + ".watcher.bak")
	if err != nil || !strings.Contains(string(bakData), "custom-starship-line") {
		t.Errorf("expected custom statusLine backup, got err=%v", err)
	}

	raw, _ := os.ReadFile(claudeSettings)
	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal updated settings: %v", err)
	}
	if parsed["theme"] != "dark-daltonized" {
		t.Errorf("expected user theme preserved, got %v", parsed["theme"])
	}
	perms := parsed["permissions"].(map[string]interface{})
	allowStrs := make(map[string]bool)
	for _, v := range perms["allow"].([]interface{}) {
		allowStrs[v.(string)] = true
	}
	if !allowStrs["Bash(git status)"] || !allowStrs["Bash(watcher *)"] {
		t.Errorf("expected both user and watcher allow rules, got %v", allowStrs)
	}
	if allowStrs["Edit(.watcher/**)"] {
		t.Errorf("expected explicitly denied Edit(.watcher/**) not to be added to allow")
	}

	// Codex default.rules and user AGENTS.md preserved
	defData, _ := os.ReadFile(defaultRules)
	if string(defData) != "# user custom rule\n" {
		t.Errorf("expected default.rules untouched, got %q", string(defData))
	}
	agentsData, _ := os.ReadFile(codexAgents)
	if !strings.Contains(string(agentsData), "Keep my rules.") || !strings.Contains(string(agentsData), GlobalRuleStartMarker) {
		t.Errorf("expected user Codex AGENTS.md preserved with Watcher block, got:\n%s", string(agentsData))
	}
}

func TestInstallGlobalRulesSkipsMalformedJSONWithoutOverwriting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	claudeDir := filepath.Join(home, ".claude")
	_ = os.MkdirAll(claudeDir, 0755)
	claudeSettings := filepath.Join(claudeDir, "settings.json")
	malformed := "{ invalid json, // comment"
	_ = os.WriteFile(claudeSettings, []byte(malformed), 0644)

	paths, err := InstallGlobalRules()
	if err != nil {
		t.Fatalf("InstallGlobalRules should not abort on one malformed file: %v", err)
	}

	got, _ := os.ReadFile(claudeSettings)
	if string(got) != malformed {
		t.Errorf("expected malformed user settings.json to remain untouched, got %q", string(got))
	}

	joined := strings.Join(paths, "\n")
	if !strings.Contains(joined, "permissions skipped:") || !strings.Contains(joined, "statusLine skipped:") {
		t.Errorf("expected skipped warnings in output, got:\n%s", joined)
	}
}

// Uninstall must remove the hooks install added to shared settings files and keep the user's own hooks.
func TestUninstallRemovesWatcherEventHooksOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	claudeSettings := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(claudeSettings), 0755); err != nil {
		t.Fatal(err)
	}
	userHook := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo mine"}]}]},"model":"opus"}`
	if err := os.WriteFile(claudeSettings, []byte(userHook), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallGlobalRules(); err != nil {
		t.Fatalf("install: %v", err)
	}
	if _, err := UninstallGlobalRules(); err != nil {
		t.Fatalf("uninstall: %v", err)
	}

	for _, f := range []string{
		claudeSettings,
		filepath.Join(home, ".gemini", "settings.json"),
		filepath.Join(home, ".codex", "hooks.json"),
	} {
		data, err := os.ReadFile(f)
		if err != nil {
			continue // never created is fine
		}
		if isWatcherHookCommand(string(data)) || strings.Contains(string(data), " hook session-start") {
			t.Errorf("%s still has a watcher hook after uninstall:\n%s", f, data)
		}
	}
	data, _ := os.ReadFile(claudeSettings)
	if !strings.Contains(string(data), "echo mine") || !strings.Contains(string(data), `"model": "opus"`) {
		t.Errorf("uninstall removed the user's own settings:\n%s", data)
	}
}
