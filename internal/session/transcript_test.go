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
