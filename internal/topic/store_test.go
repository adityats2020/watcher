package topic_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/watcher-org/watcher/internal/topic"
)

func TestTopicCreateAndParse(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// Create root topic
	top, err := topic.CreateTopic(tempDir, "auth-system", "Authentication Overhaul", []string{"security", "backend"}, "")
	if err != nil {
		t.Fatalf("creating topic: %v", err)
	}

	if top.ID != "auth-system" {
		t.Errorf("expected ID 'auth-system', got '%s'", top.ID)
	}
	if top.Status != topic.StatusActive {
		t.Errorf("expected status 'active', got '%s'", top.Status)
	}
	if len(top.Checkpoints) != 1 {
		t.Errorf("expected 1 initial checkpoint, got %d", len(top.Checkpoints))
	}

	// Create subtopic
	sub, err := topic.CreateTopic(tempDir, "oauth-provider", "OAuth2 Provider", []string{"oauth"}, "auth-system")
	if err != nil {
		t.Fatalf("creating subtopic: %v", err)
	}

	if sub.ParentTopic != "auth-system" {
		t.Errorf("expected parent 'auth-system', got '%s'", sub.ParentTopic)
	}

	// List topics
	roots, err := topic.ListTopics(tempDir)
	if err != nil {
		t.Fatalf("listing topics: %v", err)
	}

	if len(roots) != 1 {
		t.Fatalf("expected 1 root topic, got %d", len(roots))
	}
	if len(roots[0].Subtopics) != 1 {
		t.Fatalf("expected 1 subtopic, got %d", len(roots[0].Subtopics))
	}
	if roots[0].Subtopics[0].ID != "oauth-provider" {
		t.Errorf("expected subtopic ID 'oauth-provider', got '%s'", roots[0].Subtopics[0].ID)
	}
}

func TestFindWatcherRoot(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-root-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	watcherDir := filepath.Join(tempDir, ".watcher")
	_ = os.MkdirAll(watcherDir, 0755)

	nested := filepath.Join(tempDir, "deep", "nested", "dir")
	_ = os.MkdirAll(nested, 0755)

	found, err := topic.FindWatcherRoot(nested)
	if err != nil {
		t.Fatalf("FindWatcherRoot failed: %v", err)
	}

	absTemp, _ := filepath.Abs(tempDir)
	absFound, _ := filepath.Abs(found)
	if absTemp != absFound {
		t.Errorf("expected root %s, got %s", absTemp, absFound)
	}
}
