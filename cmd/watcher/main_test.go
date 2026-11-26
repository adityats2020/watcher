package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adityats2020/watcher/internal/checkpoint"
	"github.com/adityats2020/watcher/internal/steering"
	"github.com/adityats2020/watcher/internal/topic"
)

func TestEndToEndWorkflowAndZeroDiff(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-e2e-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// 1. Initialize Git in the test repo
	gitInitCmd := exec.Command("git", "init")
	gitInitCmd.Dir = tempDir
	if err := gitInitCmd.Run(); err != nil {
		t.Fatalf("git init failed: %v", err)
	}
	for _, kv := range [][2]string{{"user.email", "ci@watcher.dev"}, {"user.name", "Watcher CI"}} {
		cfgCmd := exec.Command("git", "config", kv[0], kv[1])
		cfgCmd.Dir = tempDir
		_ = cfgCmd.Run()
	}

	// 2. Initialize Watcher workspace (must create self-contained .watcher/.gitignore)
	if err := steering.InitWatcherWorkspace(tempDir); err != nil {
		t.Fatalf("InitWatcherWorkspace failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tempDir, ".watcher", ".gitignore")); err != nil {
		t.Fatalf("expected InitWatcherWorkspace to create .watcher/.gitignore: %v", err)
	}

	// Verify AGENTS.md, CLAUDE.md, and .gemini/rules/watcher.md exist
	for _, f := range []string{"AGENTS.md", "CLAUDE.md", filepath.Join(".gemini", "rules", "watcher.md")} {
		if _, err := os.Stat(filepath.Join(tempDir, f)); err != nil {
			t.Errorf("expected %s to be created: %v", f, err)
		}
	}

	// 3. Create initial topic A
	topA, err := topic.CreateTopic(tempDir, "auth-system", "Authentication Overhaul", []string{"security"}, "")
	if err != nil {
		t.Fatalf("creating topic A: %v", err)
	}

	// 4. Set topic A active
	if err := steering.SetActiveTopic(tempDir, topA); err != nil {
		t.Fatalf("setting topic A active: %v", err)
	}

	// Commit initial state to git
	gitAddCmd := exec.Command("git", "add", ".")
	gitAddCmd.Dir = tempDir
	_ = gitAddCmd.Run()

	gitCommitCmd := exec.Command("git", "commit", "-m", "initial state")
	gitCommitCmd.Dir = tempDir
	_ = gitCommitCmd.Run()

	// 5. Create topic B
	topB, err := topic.CreateTopic(tempDir, "ui-redesign", "UI Redesign", []string{"tui"}, "")
	if err != nil {
		t.Fatalf("creating topic B: %v", err)
	}

	// 6. Switch active topic to B
	if err := steering.SetActiveTopic(tempDir, topB); err != nil {
		t.Fatalf("switching to topic B: %v", err)
	}

	// Read active topic -> should be topic B
	active, err := steering.GetActiveTopic(tempDir)
	if err != nil {
		t.Fatalf("getting active topic: %v", err)
	}
	if active.ID != "ui-redesign" {
		t.Errorf("expected active topic to be ui-redesign, got %s", active.ID)
	}

	// 7. Perform a checkpoint on topic B
	mut := checkpoint.NewMutator()
	chkID, err := mut.AppendCheckpoint(active, "claude-code", "Added responsive split-pane layout")
	if err != nil {
		t.Fatalf("appending checkpoint: %v", err)
	}
	if chkID != "chk-02" {
		t.Errorf("expected checkpoint chk-02, got %s", chkID)
	}

	// Simulate ephemeral lock & mux state files
	_ = os.WriteFile(filepath.Join(tempDir, ".watcher", "locks", "live-test.json"), []byte("{}"), 0644)
	_ = os.WriteFile(filepath.Join(tempDir, ".watcher", "mux_groups.json"), []byte("{}"), 0644)

	// 8. CRITICAL: Verify ZERO-DIFF on AGENTS.md/steering files and ephemeral .watcher state
	gitStatusCmd := exec.Command("git", "status", "--porcelain")
	gitStatusCmd.Dir = tempDir
	out, err := gitStatusCmd.Output()
	if err != nil {
		t.Fatalf("git status failed: %v", err)
	}

	// AGENTS.md, CLAUDE.md, and .gemini rules should NOT be marked modified (M),
	// and ephemeral .watcher state (active, active.target, locks, mux_groups.json) must remain gitignored.
	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "M AGENTS.md") || strings.HasPrefix(line, "M CLAUDE.md") {
			t.Errorf("CRITICAL FAILURE: Zero-diff violated! Steering file modified: %s", line)
		}
		for _, ephemeral := range []string{".watcher/active", ".watcher/active.target", ".watcher/locks", ".watcher/mux_groups.json"} {
			if strings.Contains(line, ephemeral) {
				t.Errorf("CRITICAL FAILURE: Ephemeral watcher state not gitignored by .watcher/.gitignore: %s", line)
			}
		}
	}
}
