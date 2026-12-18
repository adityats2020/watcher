package steering_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/steering"
	"github.com/adityats2020/watcher/internal/topic"
)

func TestMain(m *testing.M) {
	tmpHome, err := os.MkdirTemp("", "watcher-steering-test-home-*")
	if err == nil {
		defer os.RemoveAll(tmpHome)
		_ = os.Setenv("HOME", tmpHome)
		_ = os.Setenv("USERPROFILE", tmpHome)
	}
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, "WATCHER_") {
			_ = os.Unsetenv(k)
		}
	}
	os.Exit(m.Run())
}

func TestSteeringAndActiveTopic(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "steering-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	if err := steering.InitWatcherWorkspace(tempDir); err != nil {
		t.Fatalf("initializing workspace: %v", err)
	}

	// Verify AGENTS.md exists
	agentsFile := filepath.Join(tempDir, "AGENTS.md")
	if _, err := os.Stat(agentsFile); err != nil {
		t.Errorf("AGENTS.md not created: %v", err)
	}

	// Create topic
	top, err := topic.CreateTopic(tempDir, "perf-index", "Performance Indexes", nil, "")
	if err != nil {
		t.Fatalf("creating topic: %v", err)
	}

	// Set active
	if err := steering.SetActiveTopic(tempDir, top); err != nil {
		t.Fatalf("setting active topic: %v", err)
	}

	// Read active
	active, err := steering.GetActiveTopic(tempDir)
	if err != nil {
		t.Fatalf("getting active topic: %v", err)
	}

	if active.ID != "perf-index" {
		t.Errorf("expected active topic ID 'perf-index', got '%s'", active.ID)
	}

	// Create a subtopic and switch to it (verifies repeated symlink/junction replacement across OSes)
	sub, err := topic.CreateTopic(tempDir, "btree-tuning", "B-Tree Tuning", nil, "perf-index")
	if err != nil {
		t.Fatalf("creating subtopic: %v", err)
	}
	if err := steering.SetActiveTopic(tempDir, sub); err != nil {
		t.Fatalf("switching to subtopic: %v", err)
	}
	activeSub, err := steering.GetActiveTopic(tempDir)
	if err != nil {
		t.Fatalf("getting active subtopic: %v", err)
	}
	if activeSub.ID != "btree-tuning" {
		t.Errorf("expected active subtopic ID 'btree-tuning', got '%s'", activeSub.ID)
	}
}

func TestFallbackCopyResolvesCanonicalTopicPath(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "steering-fallback-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	if err := steering.InitWatcherWorkspace(tempDir); err != nil {
		t.Fatalf("initializing workspace: %v", err)
	}

	top, err := topic.CreateTopic(tempDir, "perf-index", "Performance Indexes", nil, "")
	if err != nil {
		t.Fatalf("creating topic: %v", err)
	}
	if err := steering.SetActiveTopic(tempDir, top); err != nil {
		t.Fatalf("setting active topic: %v", err)
	}

	// Simulate an unprivileged Windows fallback where .watcher/active is a plain directory copy
	activeDir := filepath.Join(tempDir, ".watcher", "active")
	_ = os.RemoveAll(activeDir)
	if err := os.MkdirAll(activeDir, 0755); err != nil {
		t.Fatalf("creating fallback active dir: %v", err)
	}
	content, err := os.ReadFile(top.FilePath)
	if err != nil {
		t.Fatalf("reading canonical topic.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(activeDir, "topic.md"), content, 0644); err != nil {
		t.Fatalf("writing fallback topic.md copy: %v", err)
	}

	active, err := steering.GetActiveTopic(tempDir)
	if err != nil {
		t.Fatalf("GetActiveTopic failed: %v", err)
	}
	if active.FilePath != top.FilePath {
		t.Errorf("expected canonical FilePath %q, got %q", top.FilePath, active.FilePath)
	}

	sub, err := topic.CreateTopic(tempDir, "btree-tuning", "B-Tree Tuning", nil, "perf-index")
	if err != nil {
		t.Fatalf("creating subtopic: %v", err)
	}
	if err := steering.SetActiveTopic(tempDir, sub); err != nil {
		t.Fatalf("switching away from fallback dir failed: %v", err)
	}
	activeSub, err := steering.GetActiveTopic(tempDir)
	if err != nil {
		t.Fatalf("getting active subtopic failed: %v", err)
	}
	if activeSub.FilePath != sub.FilePath {
		t.Errorf("expected canonical subtopic FilePath %q, got %q", sub.FilePath, activeSub.FilePath)
	}
}

func TestInstallGlobalRulesIsolatedHome(t *testing.T) {
	fakeHome, err := os.MkdirTemp("", "watcher-home-*")
	if err != nil {
		t.Fatalf("creating fake home: %v", err)
	}
	defer os.RemoveAll(fakeHome)

	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)

	paths, err := steering.InstallGlobalRules()
	if err != nil {
		t.Fatalf("InstallGlobalRules failed: %v", err)
	}
	if len(paths) == 0 {
		t.Fatalf("expected global rule files to be installed, got 0")
	}

	expectedFiles := []string{
		filepath.Join(fakeHome, ".claude", "rules", "watcher.md"),
		filepath.Join(fakeHome, ".claude", "skills", "watcher", "SKILL.md"),
		filepath.Join(fakeHome, ".gemini", "antigravity", "rules", "watcher.md"),
		filepath.Join(fakeHome, ".codex", "instructions.md"),
		filepath.Join(fakeHome, ".codex", "AGENTS.md"),
		filepath.Join(fakeHome, ".codex", "rules", "watcher.rules"),
		filepath.Join(fakeHome, ".claude", "settings.json"),
		filepath.Join(fakeHome, ".gemini", "antigravity-cli", "settings.json"),
	}
	for _, f := range expectedFiles {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("expected global config %s to exist: %v", f, err)
		}
	}
}

func TestInstallGlobalRulesPreservesExistingCodexAndSettings(t *testing.T) {
	fakeHome, err := os.MkdirTemp("", "watcher-home-preserve-*")
	if err != nil {
		t.Fatalf("creating fake home: %v", err)
	}
	defer os.RemoveAll(fakeHome)

	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)

	// Pre-populate custom ~/.codex/instructions.md
	codexDir := filepath.Join(fakeHome, ".codex")
	_ = os.MkdirAll(codexDir, 0755)
	codexFile := filepath.Join(codexDir, "instructions.md")
	customCodex := "# Personal Codex Preferences\nAlways write idiomatic Go.\n"
	if err := os.WriteFile(codexFile, []byte(customCodex), 0644); err != nil {
		t.Fatalf("writing custom codex instructions: %v", err)
	}

	// Pre-populate custom ~/.claude/settings.json with unrelated key + existing custom statusLine
	claudeDir := filepath.Join(fakeHome, ".claude")
	_ = os.MkdirAll(claudeDir, 0755)
	claudeSettings := filepath.Join(claudeDir, "settings.json")
	customJSON := "{\n  \"model\": \"opus\",\n  \"statusLine\": {\n    \"type\": \"command\",\n    \"command\": \"my-custom-statusline\"\n  }\n}\n"
	if err := os.WriteFile(claudeSettings, []byte(customJSON), 0644); err != nil {
		t.Fatalf("writing custom claude settings: %v", err)
	}

	// Call InstallGlobalRules twice to verify non-destructive + idempotent behavior
	if _, err := steering.InstallGlobalRules(); err != nil {
		t.Fatalf("1st InstallGlobalRules failed: %v", err)
	}
	if _, err := steering.InstallGlobalRules(); err != nil {
		t.Fatalf("2nd InstallGlobalRules failed: %v", err)
	}

	codexData, err := os.ReadFile(codexFile)
	if err != nil {
		t.Fatalf("reading codex instructions: %v", err)
	}
	codexStr := string(codexData)
	if !strings.Contains(codexStr, "Always write idiomatic Go.") {
		t.Errorf("expected custom codex instructions to be preserved, got:\n%s", codexStr)
	}
	if strings.Count(codexStr, steering.GlobalRuleStartMarker) != 1 || strings.Count(codexStr, steering.GlobalRuleEndMarker) != 1 {
		t.Errorf("expected exactly 1 marked Watcher rule block in codex instructions, got:\n%s", codexStr)
	}

	settingsData, err := os.ReadFile(claudeSettings)
	if err != nil {
		t.Fatalf("reading claude settings: %v", err)
	}
	if !strings.Contains(string(settingsData), `"model": "opus"`) {
		t.Errorf("expected unrelated settings keys to be preserved, got:\n%s", string(settingsData))
	}
	if !strings.Contains(string(settingsData), "statusline") {
		t.Errorf("expected Watcher statusLine to be updated, got:\n%s", string(settingsData))
	}

	bakData, err := os.ReadFile(claudeSettings + ".watcher.bak")
	if err != nil {
		t.Fatalf("expected backup file %s.watcher.bak to be created: %v", claudeSettings, err)
	}
	if !strings.Contains(string(bakData), "my-custom-statusline") {
		t.Errorf("expected backup to preserve prior statusLine command, got:\n%s", string(bakData))
	}
}

func TestHomeRootSkipsRootSteeringFiles(t *testing.T) {
	fakeHome, err := os.MkdirTemp("", "watcher-home-skip-*")
	if err != nil {
		t.Fatalf("creating fake home: %v", err)
	}
	defer os.RemoveAll(fakeHome)

	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)

	if err := steering.InitWatcherWorkspace(fakeHome); err != nil {
		t.Fatalf("InitWatcherWorkspace in fakeHome failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(fakeHome, "AGENTS.md")); !os.IsNotExist(err) {
		t.Errorf("expected ~/AGENTS.md NOT to be created in home root")
	}
	if _, err := os.Stat(filepath.Join(fakeHome, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Errorf("expected ~/CLAUDE.md NOT to be created in home root")
	}
	if _, err := os.Stat(filepath.Join(fakeHome, "GEMINI.md")); !os.IsNotExist(err) {
		t.Errorf("expected ~/GEMINI.md NOT to be created in home root")
	}
	if _, err := os.Stat(filepath.Join(fakeHome, ".watcher", ".gitignore")); err != nil {
		t.Errorf("expected ~/.watcher/.gitignore to be created: %v", err)
	}

	// Verify normal project workspace DOES receive all 5 tool steering files
	projDir, err := os.MkdirTemp("", "watcher-proj-steering-*")
	if err != nil {
		t.Fatalf("creating projDir: %v", err)
	}
	defer os.RemoveAll(projDir)
	if err := steering.EnsureStaticSteeringFiles(projDir); err != nil {
		t.Fatalf("EnsureStaticSteeringFiles failed: %v", err)
	}
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", filepath.Join(".gemini", "rules", "watcher.md"), filepath.Join(".github", "copilot-instructions.md")} {
		if _, err := os.Stat(filepath.Join(projDir, rel)); err != nil {
			t.Errorf("expected project steering file %s to exist: %v", rel, err)
		}
	}
}

func TestSessionScopedSwitchDoesNotLeakToGlobalOrOtherSessions(t *testing.T) {
	tempDir := t.TempDir()
	if err := steering.InitWatcherWorkspace(tempDir); err != nil {
		t.Fatalf("InitWatcherWorkspace: %v", err)
	}

	topA, err := topic.CreateTopic(tempDir, "topic-a", "Topic Alpha", nil, "")
	if err != nil {
		t.Fatalf("CreateTopic A: %v", err)
	}
	topB, err := topic.CreateTopic(tempDir, "topic-b", "Topic Beta", nil, "")
	if err != nil {
		t.Fatalf("CreateTopic B: %v", err)
	}

	if err := steering.SetActiveTopic(tempDir, topA); err != nil {
		t.Fatalf("SetActiveTopic A: %v", err)
	}

	_ = session.SaveSessionBinding(tempDir, session.SessionBinding{
		RootSessionID: "sess-1",
		SessionID:     "sess-1",
		TopicID:       topA.ID,
		TopicPath:     topA.FilePath,
		Agent:         "claude",
		PID:           os.Getpid(),
	})
	_ = session.SaveSessionBinding(tempDir, session.SessionBinding{
		RootSessionID: "sess-2",
		SessionID:     "sess-2",
		TopicID:       topA.ID,
		TopicPath:     topA.FilePath,
		Agent:         "claude",
		PID:           os.Getpid(),
	})

	// Switch ONLY sess-1 to topic-b
	if _, err := session.SwitchSessionBinding(tempDir, "sess-1", topB.ID, topB.FilePath); err != nil {
		t.Fatalf("SwitchSessionBinding: %v", err)
	}

	// sess-1 now sees topic-b even if WATCHER_TOPIC_PATH still points to topic-a
	t.Setenv("WATCHER_TOPIC_PATH", topA.FilePath)
	t.Setenv("WATCHER_SESSION_ID", "sess-1")
	got1, err := steering.GetActiveTopic(tempDir)
	if err != nil || got1.ID != topB.ID {
		t.Errorf("expected sess-1 to resolve to topic-b, got %v (err=%v)", got1, err)
	}

	// sess-2 still sees topic-a
	t.Setenv("WATCHER_SESSION_ID", "sess-2")
	got2, err := steering.GetActiveTopic(tempDir)
	if err != nil || got2.ID != topA.ID {
		t.Errorf("expected sess-2 to remain pinned on topic-a, got %v (err=%v)", got2, err)
	}

	// Unset session/topic env -> global .watcher/active still points to topic-a
	t.Setenv("WATCHER_SESSION_ID", "")
	t.Setenv("WATCHER_TOPIC_PATH", "")
	gotGlobal, err := steering.GetActiveTopic(tempDir)
	if err != nil || gotGlobal.ID != topA.ID {
		t.Errorf("expected global .watcher/active to remain topic-a, got %v (err=%v)", gotGlobal, err)
	}
}
