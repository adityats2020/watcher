package session_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adityats2020/watcher/internal/session"
)

func TestRecordAndListSessions(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-session-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	topicDir := filepath.Join(tempDir, ".watcher", "topics", "auth-system")
	if err := os.MkdirAll(topicDir, 0755); err != nil {
		t.Fatalf("creating topic dir: %v", err)
	}

	now := time.Now().UTC()

	// 1. Record parent session
	parentRec := session.SessionRecord{
		SessionID: "sess-001",
		TopicID:   "auth-system",
		Agent:     "claude-code",
		Trigger:   "launch",
		StartedAt: now,
		Turns:     12,
		Summary:   "Initial architecture and token model",
	}

	if err := session.RecordSession(tempDir, "auth-system", parentRec); err != nil {
		t.Fatalf("recording parent session: %v", err)
	}

	// 2. Record child session (simulating /clear)
	childRec := session.SessionRecord{
		SessionID: "sess-002",
		ParentID:  "sess-001",
		TopicID:   "auth-system",
		Agent:     "claude-code",
		Trigger:   "clear",
		StartedAt: now.Add(20 * time.Minute),
		Turns:     8,
		Summary:   "Middleware error handler tests",
	}

	if err := session.RecordSession(tempDir, "auth-system", childRec); err != nil {
		t.Fatalf("recording child session: %v", err)
	}

	// 3. List and verify lineage
	records, err := session.ListSessions(tempDir, "auth-system")
	if err != nil {
		t.Fatalf("listing sessions: %v", err)
	}

	if len(records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(records))
	}

	if records[0].SessionID != "sess-001" {
		t.Errorf("expected first session sess-001, got %s", records[0].SessionID)
	}
	if records[1].SessionID != "sess-002" {
		t.Errorf("expected second session sess-002, got %s", records[1].SessionID)
	}
	if records[1].ParentID != "sess-001" {
		t.Errorf("expected parent ID sess-001, got %s", records[1].ParentID)
	}
	if records[1].Trigger != "clear" {
		t.Errorf("expected trigger 'clear', got %s", records[1].Trigger)
	}
}

func TestListSessionsNonExistent(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-session-empty-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	records, err := session.ListSessions(tempDir, "non-existent")
	if err != nil {
		t.Fatalf("expected no error for missing session file, got %v", err)
	}
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

func TestBuildResumeCommandArgsAcrossAllAgents(t *testing.T) {
	uuid := "9903fa08-cd8d-45f9-80bd-d8e8683ca232"
	cases := []struct {
		agent    string
		sessID   string
		wantCmd  string
		wantArgs []string
	}{
		{agent: "claude", sessID: uuid, wantCmd: "claude", wantArgs: []string{"--resume", uuid}},
		{agent: "claude", sessID: "session-1", wantCmd: "claude", wantArgs: []string{"--continue"}},
		{agent: "agy", sessID: uuid, wantCmd: "agy", wantArgs: []string{"--conversation", uuid}},
		{agent: "agy", sessID: "session-1", wantCmd: "agy", wantArgs: []string{"--continue"}},
		{agent: "codex", sessID: uuid, wantCmd: "codex", wantArgs: []string{"resume", uuid}},
		{agent: "codex", sessID: "session-1", wantCmd: "codex", wantArgs: []string{"resume", "--last"}},
		{agent: "gemini", sessID: uuid, wantCmd: "gemini", wantArgs: []string{"--resume", uuid}},
		{agent: "gemini", sessID: "session-1", wantCmd: "gemini", wantArgs: []string{"--resume"}},
		{agent: "copilot", sessID: uuid, wantCmd: "copilot", wantArgs: []string{"--resume", uuid}},
		{agent: "copilot", sessID: "session-1", wantCmd: "copilot", wantArgs: []string{"--continue"}},
	}

	for _, tc := range cases {
		cmd, args := session.BuildResumeCommandArgs(&session.SessionRecord{
			SessionID: tc.sessID,
			Agent:     tc.agent,
		})
		if cmd != tc.wantCmd {
			t.Errorf("agent=%s sessID=%s: expected cmd %q, got %q", tc.agent, tc.sessID, tc.wantCmd, cmd)
			continue
		}
		if len(args) != len(tc.wantArgs) {
			t.Errorf("agent=%s sessID=%s: expected args %v, got %v", tc.agent, tc.sessID, tc.wantArgs, args)
			continue
		}
		for i := range args {
			if args[i] != tc.wantArgs[i] {
				t.Errorf("agent=%s sessID=%s: expected args %v, got %v", tc.agent, tc.sessID, tc.wantArgs, args)
				break
			}
		}
	}
}

// A repo with its own .watcher hub must not collect session records for a topic that lives in
// the home hub; they go next to the topic's own topic.md.
func TestRecordSessionRoutesToOwnerHub(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("WATCHER_TOPIC_PATH", "")
	globalTopic := filepath.Join(home, ".watcher", "topics", "proj", "subtopics", "bench")
	if err := os.MkdirAll(globalTopic, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".watcher", "topics", "demo"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := session.RecordSession(repo, "bench", session.SessionRecord{SessionID: "s1", TopicID: "bench", Agent: "claude"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(globalTopic, "sessions.jsonl")); err != nil {
		t.Fatalf("expected the record in the owning hub: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".watcher", "topics", "bench")); err == nil {
		t.Fatalf("a ghost topic dir was created in the repo hub")
	}
	// A topic the repo hub does own stays there.
	if err := session.RecordSession(repo, "demo", session.SessionRecord{SessionID: "s2", TopicID: "demo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".watcher", "topics", "demo", "sessions.jsonl")); err != nil {
		t.Fatalf("repo-owned topic should keep its records: %v", err)
	}
}
