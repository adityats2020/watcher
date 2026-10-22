package session_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/watcher-org/watcher/internal/session"
)

func TestParseTranscriptAndGetRecentMessages(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-transcript-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	topicDir := filepath.Join(tempDir, ".watcher", "topics", "auth-system")
	_ = os.MkdirAll(topicDir, 0755)

	// Create a mock transcript JSONL file in the topic dir
	transcriptPath := filepath.Join(topicDir, "sess-01.jsonl")
	transcriptContent := strings.Join([]string{
		`{"role": "user", "content": "How do we store refresh tokens?"}`,
		`{"role": "assistant", "content": "We should store them in HttpOnly cookies with SameSite=Strict."}`,
		`{"type": "user", "message": {"content": "Can we also add Ed25519 signing?"}}`,
		`{"type": "assistant", "message": {"content": [{"type": "text", "text": "Yes, Ed25519 provides fast and compact signatures for JWT tokens."}]}}`,
	}, "\n")
	_ = os.WriteFile(transcriptPath, []byte(transcriptContent), 0644)

	// Fetch last 3 messages
	msgs, err := session.GetRecentMessages(tempDir, "auth-system", "sess-01", 3)
	if err != nil {
		t.Fatalf("GetRecentMessages failed: %v", err)
	}

	if len(msgs) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(msgs))
	}

	// First of the 3 should be the assistant reply about cookies
	if msgs[0].Role != "assistant" || !strings.Contains(msgs[0].Content, "HttpOnly") {
		t.Errorf("expected assistant HttpOnly message, got %v", msgs[0])
	}

	// Last of the 3 should be the Ed25519 assistant reply
	if msgs[2].Role != "assistant" || !strings.Contains(msgs[2].Content, "Ed25519") {
		t.Errorf("expected assistant Ed25519 message, got %v", msgs[2])
	}
}

func TestFormatSessionMarkdown(t *testing.T) {
	rec := &session.SessionRecord{
		SessionID: "sess-02",
		TopicID:   "auth-system",
		Agent:     "claude-code",
		StartedAt: time.Date(2026, 10, 21, 14, 0, 0, 0, time.UTC),
		Turns:     8,
		Summary:   "Implemented token family rotation",
	}

	messages := []session.SessionMessage{
		{
			Role:      "user",
			Content:   "Implement refresh token rotation",
			Timestamp: "14:02",
		},
		{
			Role:      "assistant",
			Content:   "Created token family model with automatic invalidation on reuse.",
			Timestamp: "14:15",
		},
	}

	md := session.FormatSessionMarkdown("Authentication System", rec, messages)

	if !strings.Contains(md, "Session: `sess-02`") {
		t.Errorf("missing session ID in header")
	}
	if !strings.Contains(md, "Authentication System") {
		t.Errorf("missing topic title")
	}
	if !strings.Contains(md, "### 👤 User `[14:02]`") {
		t.Errorf("missing user message section")
	}
	if !strings.Contains(md, "### 🤖 Assistant (claude-code) `[14:15]`") {
		t.Errorf("missing assistant message section")
	}
	if !strings.Contains(md, "automatic invalidation on reuse") {
		t.Errorf("missing assistant message content")
	}
}

func TestAntigravityTranscriptEnrichmentAndUserRequestClean(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-agy-transcript-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	topicDir := filepath.Join(tempDir, ".watcher", "topics", "watcher")
	_ = os.MkdirAll(topicDir, 0755)

	transcriptPath := filepath.Join(topicDir, "agy-transcript.jsonl")
	agyJSONL := strings.Join([]string{
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-10-22T01:36:05Z","content":"<USER_REQUEST>\nhow would you improve the ux for watcher?\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nThe current local time is: 2026-10-21T18:36:05-07:00.\n</ADDITIONAL_METADATA>"}`,
		`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-10-22T01:36:10Z","tool_calls":[{"name":"read_file"}]}`,
		`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-10-22T01:43:37Z","content":"Here are the highest-impact UX improvements for Watcher..."}`,
		`{"step_index":3,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-10-22T01:45:08Z","content":"<USER_REQUEST>\ntopic checkpoint\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\n...\n</ADDITIONAL_METADATA>"}`,
		`{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-10-22T01:50:11Z","content":"Checkpointed active topic watcher to chk-02."}`,
	}, "\n")
	_ = os.WriteFile(transcriptPath, []byte(agyJSONL), 0644)

	// Record a stub session with 0 turns
	_ = session.RecordSession(tempDir, "watcher", session.SessionRecord{
		SessionID:      "session-1792634281",
		TopicID:        "watcher",
		Agent:          "agy",
		Trigger:        "tui-launch",
		TranscriptPath: transcriptPath,
	})

	records, err := session.ListSessions(tempDir, "watcher")
	if err != nil || len(records) != 1 {
		t.Fatalf("expected 1 enriched session record, got %v (err=%v)", len(records), err)
	}

	if records[0].Turns != 4 {
		t.Errorf("expected 4 conversational turns, got %d", records[0].Turns)
	}
	if len(records[0].Messages) != 4 {
		t.Fatalf("expected 4 extracted messages, got %d", len(records[0].Messages))
	}
	if records[0].Messages[0].Content != "how would you improve the ux for watcher?" {
		t.Errorf("expected clean user request without XML tags, got %q", records[0].Messages[0].Content)
	}

	// Test BuildResumeCommandArgs with UUID extracted from brain transcript path
	recWithBrain := &session.SessionRecord{
		SessionID:      "session-1792634281",
		Agent:          "agy",
		TranscriptPath: `C:\Users\adity\.gemini\antigravity-cli\brain\9903fa08-cd8d-45f9-80bd-d8e8683ca232\.system_generated\logs\transcript.jsonl`,
	}
	cmdName, args := session.BuildResumeCommandArgs(recWithBrain)
	if cmdName != "agy" || len(args) != 2 || args[0] != "--conversation" || args[1] != "9903fa08-cd8d-45f9-80bd-d8e8683ca232" {
		t.Errorf("expected agy --conversation 9903fa08-..., got %s %v", cmdName, args)
	}
}
