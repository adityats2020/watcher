package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// SessionMessage captures a conversational turn.
type SessionMessage struct {
	Role      string `json:"role"` // "user", "assistant", "system", "tool"
	Content   string `json:"content"`
	Timestamp string `json:"timestamp,omitempty"`
}

// SessionRecord captures metadata and lineage for an AI CLI session.
type SessionRecord struct {
	SessionID string           `json:"session_id"`
	ParentID  string           `json:"parent_id,omitempty"`
	TopicID   string           `json:"topic_id"`
	Agent     string           `json:"agent"`
	Trigger   string           `json:"trigger"` // "launch", "clear", "resume"
	StartedAt time.Time        `json:"started_at"`
	EndedAt   time.Time        `json:"ended_at,omitempty"`
	Turns     int              `json:"turns,omitempty"`
	Summary   string           `json:"summary,omitempty"`
	Messages  []SessionMessage `json:"messages,omitempty"`
}

// RecordSession appends a session entry to .watcher/topics/<topic-id>/sessions.jsonl.
func RecordSession(rootDir, topicID string, rec SessionRecord) error {
	sessFile := filepath.Join(rootDir, ".watcher", "topics", topicID, "sessions.jsonl")
	f, err := os.OpenFile(sessFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("opening session log: %w", err)
	}
	defer f.Close()

	data, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("marshaling session record: %w", err)
	}

	_, err = f.Write(append(data, '\n'))
	return err
}

// ListSessions reads all session records for a topic.
func ListSessions(rootDir, topicID string) ([]SessionRecord, error) {
	sessFile := filepath.Join(rootDir, ".watcher", "topics", topicID, "sessions.jsonl")
	f, err := os.Open(sessFile)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var records []SessionRecord
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var r SessionRecord
		if err := json.Unmarshal(line, &r); err == nil {
			records = append(records, r)
		}
	}
	return records, scanner.Err()
}
