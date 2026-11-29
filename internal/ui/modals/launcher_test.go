package modals_test

import (
	"strings"
	"testing"
	"time"

	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui/modals"
)

func TestLauncherModalRender(t *testing.T) {
	now := time.Now().UTC()
	top := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:        "auth-system",
			Title:     "Authentication System",
			Status:    topic.StatusActive,
			CreatedAt: now,
			UpdatedAt: now,
		},
	}

	modal := modals.NewLauncherModal(top)

	rendered := modal.Render(100, 30)

	// Check core visual elements
	if !strings.Contains(rendered, "LAUNCH AI AGENT SESSION") {
		t.Errorf("missing modal title")
	}
	if !strings.Contains(rendered, "Authentication System") {
		t.Errorf("missing target topic name")
	}
	if !strings.Contains(rendered, "Claude Code") {
		t.Errorf("missing Claude Code agent option")
	}
	if !strings.Contains(rendered, "Antigravity CLI") {
		t.Errorf("missing Antigravity CLI agent option")
	}
	if !strings.Contains(rendered, "OpenAI Codex CLI") {
		t.Errorf("missing OpenAI Codex CLI agent option")
	}
	if !strings.Contains(rendered, "Ready") && !strings.Contains(rendered, "Not Found") {
		t.Errorf("missing availability badge")
	}
}

func TestLauncherBuildCommand(t *testing.T) {
	top := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:    "test-topic",
			Title: "Test",
		},
	}

	modal := modals.NewLauncherModal(top)

	// Default selection is 0: Claude Code
	cmd := modal.BuildCommand("/test/dir")
	if cmd.Dir != "/test/dir" {
		t.Errorf("expected cmd.Dir to be /test/dir, got %s", cmd.Dir)
	}
	if len(cmd.Args) < 1 || !strings.Contains(cmd.Args[0], "claude") {
		t.Errorf("expected command 'claude', got %v", cmd.Args)
	}

	// Selection 1: Antigravity agy
	modal.SelectedIdx = 1
	cmdAgy := modal.BuildCommand("/test/dir")
	if len(cmdAgy.Args) < 1 || !strings.Contains(cmdAgy.Args[0], "agy") {
		t.Errorf("expected command 'agy', got %v", cmdAgy.Args)
	}

	// Selection 2: OpenAI Codex
	modal.SelectedIdx = 2
	cmdCodex := modal.BuildCommand("/test/dir")
	if len(cmdCodex.Args) < 1 || !strings.Contains(cmdCodex.Args[0], "codex") {
		t.Errorf("expected command 'codex', got %v", cmdCodex.Args)
	}
}

func TestAgentOptionIsAvailable(t *testing.T) {
	optAvailable := modals.AgentOption{
		Name:    "PowerShell",
		Command: "powershell.exe",
	}
	// PowerShell is standard on Windows
	if !optAvailable.IsAvailable() {
		// on unix might be bash
		optBash := modals.AgentOption{Name: "sh", Command: "sh"}
		if !optBash.IsAvailable() {
			t.Logf("neither powershell nor sh found in environment")
		}
	}

	optNonExistent := modals.AgentOption{
		Name:    "NonExistentCLI",
		Command: "definitely_not_a_real_cli_12345_xyz",
	}
	if optNonExistent.IsAvailable() {
		t.Errorf("expected non-existent CLI to not be available")
	}
}
