package modals_test

import (
	"strings"
	"testing"
	"time"

	"github.com/watcher-org/watcher/internal/topic"
	"github.com/watcher-org/watcher/internal/ui/modals"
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
	if !strings.Contains(rendered, "Codex CLI") {
		t.Errorf("missing Codex CLI agent option")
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
	if cmd.Path == "" && cmd.Args[0] != "claude" {
		t.Errorf("expected command 'claude', got %v", cmd.Args)
	}

	// Selection 1: Antigravity agy
	modal.SelectedIdx = 1
	cmdAgy := modal.BuildCommand("/test/dir")
	if cmdAgy.Args[0] != "agy" || cmdAgy.Args[1] != "run" {
		t.Errorf("expected command 'agy run', got %v", cmdAgy.Args)
	}
}
