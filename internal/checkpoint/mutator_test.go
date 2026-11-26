package checkpoint_test

import (
	"os"
	"strings"
	"testing"

	"github.com/adityats2020/watcher/internal/checkpoint"
	"github.com/adityats2020/watcher/internal/topic"
)

func TestMutatorAppendCheckpoint(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mutator-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	top, err := topic.CreateTopic(tempDir, "query-optimizer", "Database Query Optimizer", []string{"perf"}, "")
	if err != nil {
		t.Fatalf("creating topic: %v", err)
	}

	mut := checkpoint.NewMutator()

	// Append first new checkpoint
	chkID, err := mut.AppendCheckpoint(top, "claude-code", "Added B-Tree index on user_id")
	if err != nil {
		t.Fatalf("appending checkpoint: %v", err)
	}

	if chkID != "chk-02" {
		t.Errorf("expected checkpoint ID 'chk-02', got '%s'", chkID)
	}

	// Verify persistence in topic.md
	reparsed, err := topic.ParseTopicFile(top.FilePath)
	if err != nil {
		t.Fatalf("reparsing topic: %v", err)
	}

	if len(reparsed.Checkpoints) != 2 {
		t.Fatalf("expected 2 checkpoints, got %d", len(reparsed.Checkpoints))
	}
	if reparsed.Checkpoints[1].ID != "chk-02" {
		t.Errorf("expected chk-02 in parsed checkpoints, got %s", reparsed.Checkpoints[1].ID)
	}
	if !strings.Contains(reparsed.BodyMarkdown, "Added B-Tree index on user_id") {
		t.Errorf("expected summary in markdown body")
	}
}

func TestMutatorCompleteTasks(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "task-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	top, err := topic.CreateTopic(tempDir, "task-topic", "Task Topic", nil, "")
	if err != nil {
		t.Fatalf("creating topic: %v", err)
	}

	mut := checkpoint.NewMutator()
	count := mut.CompleteTasks(top, []string{"Initial scoping"})
	if count != 1 {
		t.Errorf("expected 1 task marked complete, got %d", count)
	}

	if !strings.Contains(top.BodyMarkdown, "- [x] Initial scoping") {
		t.Errorf("expected task to be marked '- [x]' in markdown")
	}
}

func TestMutatorAppendCheckpointSanitizesPipesAndNewlines(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mutator-sanitize-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	top, err := topic.CreateTopic(tempDir, "status-sync", "Status Sync", nil, "")
	if err != nil {
		t.Fatalf("creating topic: %v", err)
	}

	mut := checkpoint.NewMutator()
	chkID1, err := mut.AppendCheckpoint(top, "claude | cli", "Statusline [topic | ⚡ 3]\nline 2")
	if err != nil {
		t.Fatalf("appending checkpoint 1: %v", err)
	}
	if chkID1 != "chk-02" {
		t.Fatalf("expected chk-02, got %s", chkID1)
	}

	reparsed, err := topic.ParseTopicFile(top.FilePath)
	if err != nil {
		t.Fatalf("reparsing topic: %v", err)
	}
	if len(reparsed.Checkpoints) != 2 {
		t.Fatalf("expected 2 parsed checkpoints after pipe/newline sanitization, got %d", len(reparsed.Checkpoints))
	}
	if strings.Contains(reparsed.Checkpoints[1].Summary, "|") || strings.Contains(reparsed.Checkpoints[1].Summary, "\n") {
		t.Errorf("expected sanitized summary without pipes or newlines, got %q", reparsed.Checkpoints[1].Summary)
	}

	chkID2, err := mut.AppendCheckpoint(reparsed, "agy", "Follow-up checkpoint")
	if err != nil {
		t.Fatalf("appending checkpoint 2: %v", err)
	}
	if chkID2 != "chk-03" {
		t.Errorf("expected sequential chk-03 after sanitized checkpoint, got %s", chkID2)
	}
}
