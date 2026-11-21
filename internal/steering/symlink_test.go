package steering_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/watcher-org/watcher/internal/steering"
	"github.com/watcher-org/watcher/internal/topic"
)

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
		filepath.Join(fakeHome, ".claude", "settings.json"),
		filepath.Join(fakeHome, ".gemini", "antigravity-cli", "settings.json"),
	}
	for _, f := range expectedFiles {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("expected global config %s to exist: %v", f, err)
		}
	}
}
