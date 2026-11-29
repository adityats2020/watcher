package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// SessionBinding stores per-session active topic state inside .watcher/locks/
// so concurrent sessions can run or switch topics independently without affecting other sessions.
type SessionBinding struct {
	RootSessionID       string    `json:"root_session_id"`
	SessionID           string    `json:"session_id"`
	ParentSessionID     string    `json:"parent_session_id,omitempty"`
	PrevTranscriptPath  string    `json:"prev_transcript_path,omitempty"`
	PrevTranscriptTurns int       `json:"prev_transcript_turns,omitempty"`
	PrevTranscriptSize  int64     `json:"prev_transcript_size,omitempty"`
	TopicID             string    `json:"topic_id"`
	TopicPath           string    `json:"topic_path"`
	Agent               string    `json:"agent,omitempty"`
	TranscriptPath      string    `json:"transcript_path,omitempty"`
	PID                 int       `json:"pid,omitempty"`
	GOOS                string    `json:"goos,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// NewSessionID generates a unique session identifier that never collides across concurrent launches in the same second.
func NewSessionID() string {
	var buf [2]byte
	_, _ = rand.Read(buf[:])
	return fmt.Sprintf("session-%d-%d-%s", time.Now().Unix(), os.Getpid(), hex.EncodeToString(buf[:]))
}

func bindingPath(rootDir, rootSessionID string) string {
	return filepath.Join(rootDir, ".watcher", "locks", "session-"+safeIDToken(rootSessionID)+".json")
}

func tempBindingPath(rootSessionID string) string {
	return filepath.Join(os.TempDir(), "watcher-sessions", "session-"+safeIDToken(rootSessionID)+".json")
}

// SaveSessionBinding persists a session's topic binding atomically under .watcher/locks/,
// falling back to the OS temp directory if an agent sandbox restricts writes to .watcher/locks/.
func SaveSessionBinding(rootDir string, b SessionBinding) error {
	if rootDir == "" || strings.TrimSpace(b.RootSessionID) == "" {
		return fmt.Errorf("rootDir and root_session_id are required")
	}
	if b.SessionID == "" {
		b.SessionID = b.RootSessionID
	}
	if b.GOOS == "" {
		b.GOOS = runtime.GOOS
	}
	b.UpdatedAt = time.Now().UTC()

	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	payload := append(data, '\n')
	primaryErr := atomicWriteFile(bindingPath(rootDir, b.RootSessionID), payload, 0644)
	if primaryErr == nil {
		_ = os.Remove(tempBindingPath(b.RootSessionID))
		return nil
	}
	if tempErr := atomicWriteFile(tempBindingPath(b.RootSessionID), payload, 0644); tempErr == nil {
		return nil
	}
	return primaryErr
}

// LoadSessionBinding reads a session's topic binding file if present (preferring whichever copy is newer).
func LoadSessionBinding(rootDir, rootSessionID string) (*SessionBinding, error) {
	if rootDir == "" || strings.TrimSpace(rootSessionID) == "" {
		return nil, os.ErrNotExist
	}

	var best *SessionBinding
	var firstErr error
	for _, p := range []string{bindingPath(rootDir, rootSessionID), tempBindingPath(rootSessionID)} {
		data, err := os.ReadFile(p)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		var b SessionBinding
		if err := json.Unmarshal(data, &b); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if best == nil || b.UpdatedAt.After(best.UpdatedAt) {
			copyB := b
			best = &copyB
		}
	}
	if best != nil {
		return best, nil
	}
	return nil, firstErr
}

// RemoveSessionBinding deletes a session's binding file when the session ends.
func RemoveSessionBinding(rootDir, rootSessionID string) error {
	if rootDir == "" || strings.TrimSpace(rootSessionID) == "" {
		return nil
	}
	_ = os.Remove(tempBindingPath(rootSessionID))
	err := os.Remove(bindingPath(rootDir, rootSessionID))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// SwitchSessionBinding retargets an individual session to a new topic without changing global .watcher/active.
// Switching topics advances the active SessionID and clears TranscriptPath while remembering the prior topic's
// transcript path & turn baseline so continuing without /clear can still tag the new topic once new turns arrive.
func SwitchSessionBinding(rootDir, rootSessionID, targetTopicID, targetTopicPath string) (*SessionBinding, error) {
	if rootDir == "" || strings.TrimSpace(rootSessionID) == "" {
		return nil, fmt.Errorf("rootDir and root_session_id are required")
	}

	b, err := LoadSessionBinding(rootDir, rootSessionID)
	if err != nil {
		b = &SessionBinding{
			RootSessionID: rootSessionID,
			SessionID:     rootSessionID,
		}
	}

	if b.TopicID != targetTopicID {
		prevID := b.SessionID
		if prevID == "" {
			prevID = rootSessionID
		}
		prevTranscript := b.TranscriptPath
		prevTurns := 0
		if prevTranscript == "" && b.TopicID != "" {
			if prevRecs, recErr := readSessionsRaw(rootDir, b.TopicID); recErr == nil {
				for i := len(prevRecs) - 1; i >= 0; i-- {
					if prevRecs[i].SessionID == prevID && prevRecs[i].TranscriptPath != "" {
						prevTranscript = prevRecs[i].TranscriptPath
						prevTurns = prevRecs[i].Turns
						if prevTurns == 0 {
							prevTurns = len(prevRecs[i].Messages)
						}
						break
					}
				}
			}
		}
		var prevSize int64
		if prevTranscript == "" && b.PrevTranscriptPath != "" {
			prevTranscript = b.PrevTranscriptPath
			prevTurns = b.PrevTranscriptTurns
			prevSize = b.PrevTranscriptSize
		}
		if prevTranscript != "" {
			if msgs, parseErr := parseTranscriptFile(prevTranscript); parseErr == nil && len(msgs) > prevTurns {
				prevTurns = len(msgs)
			}
			if info, statErr := os.Stat(prevTranscript); statErr == nil && info.Size() > prevSize {
				prevSize = info.Size()
			}
		}

		b.ParentSessionID = prevID
		b.PrevTranscriptPath = prevTranscript
		b.PrevTranscriptTurns = prevTurns
		b.PrevTranscriptSize = prevSize
		b.SessionID = NewSessionID()
		b.TranscriptPath = ""
	}
	b.TopicID = targetTopicID
	b.TopicPath = targetTopicPath

	if err := SaveSessionBinding(rootDir, *b); err != nil {
		return nil, err
	}
	return b, nil
}

// ActiveSessionBindingIDs collects session IDs from currently live session binding files.
func ActiveSessionBindingIDs(rootDir string) map[string]bool {
	ids := make(map[string]bool)
	if rootDir == "" {
		return ids
	}

	dir := locksDir(rootDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ids
	}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "session-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var b SessionBinding
		if err := json.Unmarshal(data, &b); err != nil {
			continue
		}
		if b.PID > 0 && (b.GOOS == "" || b.GOOS == runtime.GOOS) && !isProcessAlive(b.PID) {
			continue
		}
		if b.RootSessionID != "" {
			ids[b.RootSessionID] = true
		}
		if b.SessionID != "" {
			ids[b.SessionID] = true
		}
	}

	return ids
}
