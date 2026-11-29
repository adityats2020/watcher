package topic_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/adityats2020/watcher/internal/topic"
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

func TestTopicCreateSingleString(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-single-string-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// User passes only "OAuth 2.0 PKCE Flow" as a single string
	top, err := topic.CreateTopic(tempDir, "OAuth 2.0 PKCE Flow", "", nil, "")
	if err != nil {
		t.Fatalf("creating topic with single string: %v", err)
	}

	if top.ID != "oauth-2-0-pkce-flow" {
		t.Errorf("expected auto-generated slug 'oauth-2-0-pkce-flow', got '%s'", top.ID)
	}
	if top.Title != "OAuth 2.0 PKCE Flow" {
		t.Errorf("expected Title 'OAuth 2.0 PKCE Flow', got '%s'", top.Title)
	}

	// Attempting to create a duplicate sibling with identical title or ID should fail
	if _, dupErr := topic.CreateTopic(tempDir, "oauth-duplicate-slug", "OAuth 2.0 PKCE Flow", nil, ""); dupErr == nil {
		t.Errorf("expected error when creating duplicate topic with identical title")
	}
	if _, dupErr := topic.CreateTopic(tempDir, "OAuth 2.0 PKCE Flow", "Different Title", nil, ""); dupErr == nil {
		t.Errorf("expected error when creating duplicate topic with identical slug ID")
	}
}

func TestSlugify(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"OAuth 2.0 PKCE Flow", "oauth-2-0-pkce-flow"},
		{"fix-redis-crash", "fix-redis-crash"},
		{"  Refactor Payment Gateways!  ", "refactor-payment-gateways"},
		{"Feature/User-Profile_V2", "feature-user-profile_v2"},
		{"---multiple---dashes---", "multiple-dashes"},
	}

	for _, c := range cases {
		actual := topic.Slugify(c.input)
		if actual != c.expected {
			t.Errorf("Slugify(%q) = %q; expected %q", c.input, actual, c.expected)
		}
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

func TestFindWatcherRootStopsAtGitBoundary(t *testing.T) {
	parentDir, err := os.MkdirTemp("", "watcher-home-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(parentDir)

	// Simulate ~/.watcher in parent directory
	if err := os.MkdirAll(filepath.Join(parentDir, ".watcher"), 0755); err != nil {
		t.Fatalf("creating parent .watcher: %v", err)
	}

	// Simulate an uninitialized child git repository under parent
	childRepo := filepath.Join(parentDir, "Projects", "uninitialized-repo")
	subDir := filepath.Join(childRepo, "pkg", "auth")
	if err := os.MkdirAll(filepath.Join(childRepo, ".git"), 0755); err != nil {
		t.Fatalf("creating child .git: %v", err)
	}
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("creating nested subDir: %v", err)
	}

	if found, err := topic.FindWatcherRoot(subDir); err == nil {
		t.Fatalf("expected FindWatcherRoot to stop at .git boundary instead of escaping to %s", found)
	}
}

func TestFindWatcherRootDoesNotEscapeToHomeDir(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)

	if err := os.MkdirAll(filepath.Join(fakeHome, ".watcher"), 0755); err != nil {
		t.Fatalf("creating fakeHome .watcher: %v", err)
	}

	// Directly in fakeHome resolves fakeHome
	gotHome, err := topic.FindWatcherRoot(fakeHome)
	if err != nil {
		t.Fatalf("expected FindWatcherRoot(fakeHome) to succeed, got: %v", err)
	}
	absHome, _ := filepath.Abs(fakeHome)
	absGot, _ := filepath.Abs(gotHome)
	if absGot != absHome {
		t.Errorf("expected %s, got %s", absHome, absGot)
	}

	// Scratch subdir inside fakeHome (even without .git) must NOT climb into ~/.watcher
	scratchDir := filepath.Join(fakeHome, "Desktop", "uninitialized-scratch")
	if err := os.MkdirAll(scratchDir, 0755); err != nil {
		t.Fatalf("creating scratch dir: %v", err)
	}
	if escaped, err := topic.FindWatcherRoot(scratchDir); err == nil {
		t.Fatalf("expected FindWatcherRoot(scratchDir) to fail instead of escaping into $HOME/.watcher (%s)", escaped)
	}
}
