package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	SessionID      string           `json:"session_id"`
	ParentID       string           `json:"parent_id,omitempty"`
	TopicID        string           `json:"topic_id"`
	Agent          string           `json:"agent"`
	Trigger        string           `json:"trigger"` // "launch", "clear", "resume"
	TranscriptPath string           `json:"transcript_path,omitempty"`
	StartedAt      time.Time        `json:"started_at"`
	EndedAt        time.Time        `json:"ended_at,omitempty"`
	Turns          int              `json:"turns,omitempty"`
	Summary        string           `json:"summary,omitempty"`
	Messages       []SessionMessage `json:"messages,omitempty"`
}

func resolveSessionsFilePath(rootDir, topicID string) string {
	direct := filepath.Join(rootDir, ".watcher", "topics", topicID, "sessions.jsonl")
	if _, err := os.Stat(filepath.Dir(direct)); err == nil {
		return direct
	}
	// Check if topicID is a subtopic under any root topic
	topicsDir := filepath.Join(rootDir, ".watcher", "topics")
	if entries, err := os.ReadDir(topicsDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				subDir := filepath.Join(topicsDir, e.Name(), "subtopics", topicID)
				if info, err := os.Stat(subDir); err == nil && info.IsDir() {
					return filepath.Join(subDir, "sessions.jsonl")
				}
			}
		}
	}
	return direct
}

// RecordSession appends a session entry to .watcher/topics/<topic-id>/sessions.jsonl.
func RecordSession(rootDir, topicID string, rec SessionRecord) error {
	if rec.StartedAt.IsZero() {
		rec.StartedAt = inferStartTime(rec.SessionID)
	}

	sessFile := resolveSessionsFilePath(rootDir, topicID)
	_ = os.MkdirAll(filepath.Dir(sessFile), 0755)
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

// SaveSessions atomically rewrites the sessions.jsonl file for a topic.
func SaveSessions(rootDir, topicID string, records []SessionRecord) error {
	sessFile := resolveSessionsFilePath(rootDir, topicID)
	_ = os.MkdirAll(filepath.Dir(sessFile), 0755)

	var sb strings.Builder
	for _, r := range records {
		if data, err := json.Marshal(r); err == nil {
			sb.Write(data)
			sb.WriteByte('\n')
		}
	}
	return os.WriteFile(sessFile, []byte(sb.String()), 0644)
}

func inferStartTime(sessionID string) time.Time {
	if strings.HasPrefix(sessionID, "session-") {
		tsStr := strings.TrimPrefix(sessionID, "session-")
		if unixSec, err := strconv.ParseInt(tsStr, 10, 64); err == nil && unixSec > 1000000000 {
			return time.Unix(unixSec, 0).UTC()
		}
	}
	return time.Now().UTC()
}

// ListSessions reads all session records for a topic and auto-enriches any unsynced sessions from disk transcripts.
func ListSessions(rootDir, topicID string) ([]SessionRecord, error) {
	sessFile := resolveSessionsFilePath(rootDir, topicID)
	f, err := os.Open(sessFile)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var records []SessionRecord
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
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
	scanErr := scanner.Err()
	_ = f.Close()

	dirty := false
	for i := range records {
		if records[i].StartedAt.IsZero() {
			records[i].StartedAt = inferStartTime(records[i].SessionID)
			dirty = true
		}
		if records[i].Turns == 0 || len(records[i].Messages) == 0 {
			if enrichSessionFromTranscript(rootDir, topicID, &records[i]) {
				dirty = true
			}
		}
		if records[i].Turns == 0 && len(records[i].Messages) > 0 {
			records[i].Turns = len(records[i].Messages)
			dirty = true
		}
	}

	// Deduplicate empty stub launches or multiple launches attached to the same underlying transcript
	if len(records) > 1 {
		seenTranscript := make(map[string]int)
		var filtered []SessionRecord
		for i, r := range records {
			isStub := r.Turns == 0 && len(r.Messages) == 0 && r.Summary == ""
			if isStub && i < len(records)-1 {
				dirty = true
				continue
			}
			if r.TranscriptPath != "" {
				if prevIdx, exists := seenTranscript[r.TranscriptPath]; exists {
					// Merge into existing entry and keep the newest session record
					filtered[prevIdx] = r
					dirty = true
					continue
				}
				seenTranscript[r.TranscriptPath] = len(filtered)
			}
			filtered = append(filtered, r)
		}
		if len(filtered) > 0 {
			records = filtered
		}
	}

	if dirty {
		_ = SaveSessions(rootDir, topicID, records)
	}

	return records, scanErr
}

// SyncLatestSessionFromTranscript updates the most recent session record for a topic with transcript messages and turn counts.
func SyncLatestSessionFromTranscript(rootDir, topicID, agent, transcriptPath string) error {
	records, err := ListSessions(rootDir, topicID)
	if err != nil {
		return err
	}

	if len(records) == 0 {
		rec := SessionRecord{
			SessionID:      fmt.Sprintf("session-%d", time.Now().Unix()),
			TopicID:        topicID,
			Agent:          agent,
			Trigger:        "auto-sync",
			TranscriptPath: transcriptPath,
			StartedAt:      time.Now().UTC(),
		}
		enrichSessionFromTranscript(rootDir, topicID, &rec)
		return RecordSession(rootDir, topicID, rec)
	}

	lastIdx := len(records) - 1
	if transcriptPath != "" {
		records[lastIdx].TranscriptPath = transcriptPath
	}
	if agent != "" && records[lastIdx].Agent == "" {
		records[lastIdx].Agent = agent
	}
	records[lastIdx].EndedAt = time.Now().UTC()
	enrichSessionFromTranscript(rootDir, topicID, &records[lastIdx])

	return SaveSessions(rootDir, topicID, records)
}

func isUUIDLike(s string) bool {
	return len(s) == 36 && strings.Count(s, "-") == 4
}

// NativeConversationID extracts the underlying agent UUID (for agy --conversation <uuid> or claude --resume <uuid>).
func (r *SessionRecord) NativeConversationID() string {
	if isUUIDLike(r.SessionID) {
		return r.SessionID
	}

	if r.TranscriptPath != "" {
		slashPath := strings.ReplaceAll(r.TranscriptPath, "\\", "/")
		parts := strings.Split(slashPath, "/")
		for i, p := range parts {
			if p == "brain" && i+1 < len(parts) && isUUIDLike(parts[i+1]) {
				return parts[i+1]
			}
		}
		base := strings.TrimSuffix(filepath.Base(r.TranscriptPath), ".jsonl")
		if isUUIDLike(base) {
			return base
		}
	}

	return ""
}

// BuildResumeCommandArgs returns the executable command name and CLI flags to resume a recorded session.
func BuildResumeCommandArgs(rec *SessionRecord) (string, []string) {
	if rec == nil {
		return "claude", []string{"--continue"}
	}

	agentLower := strings.ToLower(rec.Agent)
	nativeID := rec.NativeConversationID()

	switch {
	case strings.Contains(agentLower, "agy") || strings.Contains(agentLower, "antigravity"):
		if nativeID != "" {
			return "agy", []string{"--conversation", nativeID}
		}
		return "agy", []string{"--continue"}

	case strings.Contains(agentLower, "claude"):
		if nativeID != "" {
			return "claude", []string{"--resume", nativeID}
		}
		return "claude", []string{"--continue"}

	case strings.Contains(agentLower, "codex"):
		if nativeID != "" {
			return "codex", []string{"resume", nativeID}
		}
		return "codex", []string{"resume", "--last"}

	case strings.Contains(agentLower, "copilot"):
		if nativeID != "" {
			return "copilot", []string{"--resume", nativeID}
		}
		return "copilot", []string{"--continue"}

	case strings.Contains(agentLower, "gemini"):
		if nativeID != "" {
			return "gemini", []string{"--resume", nativeID}
		}
		return "gemini", []string{"--resume"}

	default:
		if nativeID != "" {
			return "claude", []string{"--resume", nativeID}
		}
		return "claude", []string{"--continue"}
	}
}
