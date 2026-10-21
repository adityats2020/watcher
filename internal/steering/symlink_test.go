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
}
