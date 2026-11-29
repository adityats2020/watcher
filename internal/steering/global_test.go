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

	// Idempotent second run must not duplicate allow rules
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
