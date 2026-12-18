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
	MuxKind        string           `json:"mux_kind,omitempty"`
	Trigger        string           `json:"trigger"` // "launch", "clear", "resume", "switch", "auto-sync"
	TranscriptPath string           `json:"transcript_path,omitempty"`
	StartedAt        time.Time        `json:"started_at"`
	EndedAt          time.Time        `json:"ended_at,omitempty"`
	Turns            int              `json:"turns,omitempty"`
	InputTokens      int64            `json:"input_tokens,omitempty"`
	CacheReadTokens  int64            `json:"cache_read_tokens,omitempty"`
	OutputTokens     int64            `json:"output_tokens,omitempty"`
	EstimatedCostUSD float64          `json:"estimated_cost_usd,omitempty"`
	Summary          string           `json:"summary,omitempty"`
	Messages         []SessionMessage `json:"messages,omitempty"`
}

// SyncOptions controls how a conversation transcript is synchronized to a topic's lineage ledger.
type SyncOptions struct {
	RootDir           string
	TopicID           string
	Agent             string
	TranscriptPath    string
	WatcherSessionID  string
	AllowHeuristic    bool
	AllowSharedSwitch bool
}

type topicSessionRef struct {
	TopicID  string
	FilePath string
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

func allTopicSessionRefs(rootDir string) []topicSessionRef {
	if rootDir == "" {
		return nil
	}
	topicsDir := filepath.Join(rootDir, ".watcher", "topics")
	entries, err := os.ReadDir(topicsDir)
	if err != nil {
		return nil
	}

	var refs []topicSessionRef
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sess := filepath.Join(topicsDir, e.Name(), "sessions.jsonl")
		if _, err := os.Stat(sess); err == nil {
			refs = append(refs, topicSessionRef{TopicID: e.Name(), FilePath: sess})
		}
		subDir := filepath.Join(topicsDir, e.Name(), "subtopics")
		if subEntries, err := os.ReadDir(subDir); err == nil {
			for _, se := range subEntries {
				if !se.IsDir() {
					continue
				}
				subSess := filepath.Join(subDir, se.Name(), "sessions.jsonl")
				if _, err := os.Stat(subSess); err == nil {
					refs = append(refs, topicSessionRef{TopicID: se.Name(), FilePath: subSess})
				}
			}
		}
	}
	return refs
}

func readSessionsFromFile(sessFile string) ([]SessionRecord, error) {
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
	return records, scanner.Err()
}

func readSessionsRaw(rootDir, topicID string) ([]SessionRecord, error) {
	return readSessionsFromFile(resolveSessionsFilePath(rootDir, topicID))
}

func saveSessionsUnlocked(rootDir, topicID string, records []SessionRecord) error {
	sessFile := resolveSessionsFilePath(rootDir, topicID)
	_ = os.MkdirAll(filepath.Dir(sessFile), 0755)

	var sb strings.Builder
	for _, r := range records {
		if data, err := json.Marshal(r); err == nil {
			sb.Write(data)
			sb.WriteByte('\n')
		}
	}
	return atomicWriteFile(sessFile, []byte(sb.String()), 0644)
}

// topicDirExists reports whether rootDir's hub has a directory for topicID (root topic or subtopic).
func topicDirExists(rootDir, topicID string) bool {
	if rootDir == "" || topicID == "" {
		return false
	}
	topicsDir := filepath.Join(rootDir, ".watcher", "topics")
	if fi, err := os.Stat(filepath.Join(topicsDir, topicID)); err == nil && fi.IsDir() {
		return true
	}
	entries, err := os.ReadDir(topicsDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if fi, err := os.Stat(filepath.Join(topicsDir, e.Name(), "subtopics", topicID)); err == nil && fi.IsDir() {
			return true
		}
	}
	return false
}

// OwnerHubRoot returns the hub root whose .watcher/topics holds topicID, so session records are
// written next to the topic's own topic.md. If rootDir's hub lacks the topic (for example a repo
// with its own .watcher hub while the topic lives in the global ~/.watcher hub), it tries the hub
// that owns $WATCHER_TOPIC_PATH, then the home hub. Otherwise rootDir is returned unchanged.
func OwnerHubRoot(rootDir, topicID string) string {
	if topicID == "" || topicDirExists(rootDir, topicID) {
		return rootDir
	}
	var candidates []string
	if tp := strings.TrimSpace(os.Getenv("WATCHER_TOPIC_PATH")); tp != "" {
		for dir := filepath.Dir(tp); ; dir = filepath.Dir(dir) {
			if filepath.Base(dir) == ".watcher" {
				candidates = append(candidates, filepath.Dir(dir))
				break
			}
			if parent := filepath.Dir(dir); parent == dir {
				break
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, home)
	}
	for _, c := range candidates {
		if c != rootDir && topicDirExists(c, topicID) {
			return c
		}
	}
	return rootDir
}

// RecordSession appends a session entry to .watcher/topics/<topic-id>/sessions.jsonl under lock.
func RecordSession(rootDir, topicID string, rec SessionRecord) error {
	if rec.StartedAt.IsZero() {
		rec.StartedAt = inferStartTime(rec.SessionID)
	}

	rootDir = OwnerHubRoot(rootDir, topicID)
	return withFileLock(sessionsLockPath(rootDir, topicID), func() error {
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
	})
}

// SaveSessions atomically rewrites the sessions.jsonl file for a topic under lock.
func SaveSessions(rootDir, topicID string, records []SessionRecord) error {
	return withFileLock(sessionsLockPath(rootDir, topicID), func() error {
		return saveSessionsUnlocked(rootDir, topicID, records)
	})
}

func inferStartTime(sessionID string) time.Time {
	if strings.HasPrefix(sessionID, "session-") {
		tsStr := strings.TrimPrefix(sessionID, "session-")
		if idx := strings.IndexByte(tsStr, '-'); idx > 0 {
			tsStr = tsStr[:idx]
		}
		if unixSec, err := strconv.ParseInt(tsStr, 10, 64); err == nil && unixSec > 1000000000 {
			return time.Unix(unixSec, 0).UTC()
		}
	}
	return time.Now().UTC()
}

// FindTopicOwningTranscript returns the topic ID and session ID that already own transcriptPath, if any.
func FindTopicOwningTranscript(rootDir, transcriptPath string) (string, string) {
	wantNorm := normalizeTranscriptPath(transcriptPath)
	wantUUID := extractUUIDFromPath(transcriptPath)
	if wantNorm == "" && wantUUID == "" {
		return "", ""
	}

	var bestTopic, bestSess string
	var bestTime time.Time

	for _, ref := range allTopicSessionRefs(rootDir) {
		records, err := readSessionsFromFile(ref.FilePath)
		if err != nil {
			continue
		}
		for _, r := range records {
			matched := false
			if wantNorm != "" && normalizeTranscriptPath(r.TranscriptPath) == wantNorm {
				matched = true
			}
			if !matched && wantUUID != "" {
				if r.NativeConversationID() == wantUUID || extractUUIDFromPath(r.TranscriptPath) == wantUUID {
					matched = true
				}
			}
			if !matched {
				continue
			}

			ts := r.EndedAt
			if ts.IsZero() {
				ts = r.StartedAt
			}
			if bestTopic == "" || ts.After(bestTime) {
				bestTopic = ref.TopicID
				bestSess = r.SessionID
				bestTime = ts
			}
		}
	}
	return bestTopic, bestSess
}

// ClaimedTranscripts returns a set of normalized transcript paths and native UUIDs owned by
// any topic or session other than the excluded (excludeTopicID, excludeSessionID) pair.
func ClaimedTranscripts(rootDir, excludeTopicID, excludeSessionID string) map[string]bool {
	claimed := make(map[string]bool)
	for _, ref := range allTopicSessionRefs(rootDir) {
		records, err := readSessionsFromFile(ref.FilePath)
		if err != nil {
			continue
		}
		for _, r := range records {
			if ref.TopicID == excludeTopicID && r.SessionID == excludeSessionID {
				continue
			}
			if norm := normalizeTranscriptPath(r.TranscriptPath); norm != "" {
				claimed[norm] = true
			}
			if uuid := r.NativeConversationID(); uuid != "" {
				claimed[uuid] = true
			}
			if uuid := extractUUIDFromPath(r.TranscriptPath); uuid != "" {
				claimed[uuid] = true
			}
		}
	}
	return claimed
}

func prepareListSessions(rootDir, topicID string, records []SessionRecord, activeIDs map[string]bool) ([]SessionRecord, bool) {
	dirty := false
	for i := range records {
		if records[i].StartedAt.IsZero() {
			records[i].StartedAt = inferStartTime(records[i].SessionID)
			dirty = true
		}
		if records[i].Turns == 0 || len(records[i].Messages) == 0 {
			// Passive listing must NEVER guess from global agent caches; only use explicit/direct paths.
			if enrichSessionFromTranscript(rootDir, topicID, &records[i], false, nil) {
				dirty = true
			}
		}
		if records[i].Turns == 0 && len(records[i].Messages) > 0 {
			records[i].Turns = len(records[i].Messages)
			dirty = true
		}
	}

	// Deduplicate stale empty stub launches or multiple launches attached to the same underlying transcript
	if len(records) > 1 {
		seenTranscript := make(map[string]int)
		var filtered []SessionRecord
		for i, r := range records {
			isStub := r.Turns == 0 && len(r.Messages) == 0 && r.Summary == "" && r.TranscriptPath == ""
			recentlyStarted := !r.StartedAt.IsZero() && time.Since(r.StartedAt) < 5*time.Minute
			if isStub && i < len(records)-1 && !activeIDs[r.SessionID] && !recentlyStarted {
				dirty = true
				continue
			}
			normPath := normalizeTranscriptPath(r.TranscriptPath)
			if normPath != "" {
				if prevIdx, exists := seenTranscript[normPath]; exists {
					if r.ParentID == "" && filtered[prevIdx].ParentID != "" {
						r.ParentID = filtered[prevIdx].ParentID
					}
					filtered[prevIdx] = r
					dirty = true
					continue
				}
				seenTranscript[normPath] = len(filtered)
			}
			filtered = append(filtered, r)
		}
		if len(filtered) > 0 {
			records = filtered
		}
	}

	return records, dirty
}

// ListSessions reads all session records for a topic and auto-enriches records that have explicit transcript paths.
func ListSessions(rootDir, topicID string) ([]SessionRecord, error) {
	records, scanErr := readSessionsRaw(rootDir, topicID)
	if scanErr != nil || len(records) == 0 {
		return records, scanErr
	}

	activeIDs := ActiveSessionBindingIDs(rootDir)
	processed, dirty := prepareListSessions(rootDir, topicID, records, activeIDs)
	if !dirty {
		return processed, nil
	}

	_ = withFileLock(sessionsLockPath(rootDir, topicID), func() error {
		latest, err := readSessionsRaw(rootDir, topicID)
		if err != nil {
			return err
		}
		if len(latest) == 0 {
			return nil
		}
		reprocessed, stillDirty := prepareListSessions(rootDir, topicID, latest, ActiveSessionBindingIDs(rootDir))
		processed = reprocessed
		if stillDirty {
			return saveSessionsUnlocked(rootDir, topicID, reprocessed)
		}
		return nil
	})

	return processed, nil
}

func agentsCompatible(a, b string) bool {
	if a == "" || b == "" {
		return true
	}
	return normalizeAgentFamily(a) == normalizeAgentFamily(b)
}

func inferAgentFromTranscriptPath(transcriptPath string) string {
	lower := strings.ToLower(strings.ReplaceAll(transcriptPath, "\\", "/"))
	switch {
	case strings.Contains(lower, "/.claude/"):
		return "claude"
	case strings.Contains(lower, "/.gemini/antigravity"):
		return "agy"
	case strings.Contains(lower, "/.gemini/"):
		return "gemini"
	case strings.Contains(lower, "/.codex/"):
		return "codex"
	default:
		return ""
	}
}

func matchesTranscriptRecord(r SessionRecord, wantNorm, wantUUID string) bool {
	if wantNorm != "" && normalizeTranscriptPath(r.TranscriptPath) == wantNorm {
		return true
	}
	if wantUUID != "" && (r.NativeConversationID() == wantUUID || extractUUIDFromPath(r.TranscriptPath) == wantUUID) {
		return true
	}
	return false
}

// TopicOwnsTranscript reports whether topicID already has any session record referencing transcriptPath.
func TopicOwnsTranscript(rootDir, topicID, transcriptPath string) bool {
	wantNorm := normalizeTranscriptPath(transcriptPath)
	wantUUID := extractUUIDFromPath(transcriptPath)
	if wantNorm == "" && wantUUID == "" {
		return false
	}
	records, err := readSessionsRaw(rootDir, topicID)
	if err != nil {
		return false
	}
	for _, r := range records {
		if matchesTranscriptRecord(r, wantNorm, wantUUID) {
			return true
		}
	}
	return false
}

// ShouldAllowSharedSwitchTranscript returns true when an intentional in-session switch
// moved watcherSessionID onto topicID from the same pre-switch conversation.
func ShouldAllowSharedSwitchTranscript(rootDir, topicID, watcherSessionID, transcriptPath string) bool {
	if rootDir == "" || topicID == "" || strings.TrimSpace(watcherSessionID) == "" || strings.TrimSpace(transcriptPath) == "" {
		return false
	}
	b, err := LoadSessionBinding(rootDir, watcherSessionID)
	if err != nil || b == nil || b.TopicID != topicID || b.ParentSessionID == "" {
		return false
	}

	wantNorm := normalizeTranscriptPath(transcriptPath)
	if b.PrevTranscriptPath != "" && normalizeTranscriptPath(b.PrevTranscriptPath) == wantNorm {
		return true
	}
	_, ownerSess := FindTopicOwningTranscript(rootDir, transcriptPath)
	return ownerSess != "" && ownerSess == b.ParentSessionID
}

// SyncSessionFromTranscript reconciles an AI session transcript with a topic's sessions.jsonl ledger.
func SyncSessionFromTranscript(opts SyncOptions) error {
	if opts.RootDir == "" || opts.TopicID == "" {
		return fmt.Errorf("RootDir and TopicID are required")
	}
	opts.RootDir = OwnerHubRoot(opts.RootDir, opts.TopicID)

	return withFileLock(sessionsLockPath(opts.RootDir, opts.TopicID), func() error {
		now := time.Now().UTC()

		var binding *SessionBinding
		activeRecID := opts.WatcherSessionID
		parentRecID := ""
		agent := opts.Agent

		if opts.WatcherSessionID != "" {
			if b, err := LoadSessionBinding(opts.RootDir, opts.WatcherSessionID); err == nil && b != nil {
				binding = b
				if b.TopicID != "" && b.TopicID != opts.TopicID {
					// Explicit --topic targeted another topic while this session is bound elsewhere:
					// avoid inheriting the other topic's session ID or overwriting its binding.
					binding = nil
					activeRecID = ""
				} else {
					if b.SessionID != "" {
						activeRecID = b.SessionID
					}
					parentRecID = b.ParentSessionID
					if agent == "" {
						agent = b.Agent
					}
				}
			}
		}

		// If exiting or checkpointing after an intentional in-session switch without /clear,
		// tag the continued pre-switch transcript on the new topic once new turns exist.
		if opts.TranscriptPath == "" && binding != nil && binding.TranscriptPath == "" && binding.PrevTranscriptPath != "" {
			if ShouldAllowSharedSwitchTranscript(opts.RootDir, opts.TopicID, opts.WatcherSessionID, binding.PrevTranscriptPath) {
				opts.TranscriptPath = binding.PrevTranscriptPath
				opts.AllowSharedSwitch = true
			}
		}
		if agent == "" && opts.TranscriptPath != "" {
			agent = inferAgentFromTranscriptPath(opts.TranscriptPath)
		}

		records, err := readSessionsRaw(opts.RootDir, opts.TopicID)
		if err != nil {
			return err
		}

		wantNorm := normalizeTranscriptPath(opts.TranscriptPath)
		wantUUID := extractUUIDFromPath(opts.TranscriptPath)

		alreadyInTopic := false
		if wantNorm != "" || wantUUID != "" {
			for _, r := range records {
				if matchesTranscriptRecord(r, wantNorm, wantUUID) {
					alreadyInTopic = true
					break
				}
			}
		}

		// Cross-topic theft guard: block pulling another topic's transcript into opts.TopicID
		// unless this exact session intentionally switched and continued in the same chat without /clear.
		if opts.TranscriptPath != "" && !alreadyInTopic {
			if ownerTopic, _ := FindTopicOwningTranscript(opts.RootDir, opts.TranscriptPath); ownerTopic != "" && ownerTopic != opts.TopicID {
				if !opts.AllowSharedSwitch && !ShouldAllowSharedSwitchTranscript(opts.RootDir, opts.TopicID, opts.WatcherSessionID, opts.TranscriptPath) {
					return nil
				}
			}
		}

		matchIdx := -1
		// 1. Match by explicit TranscriptPath / native UUID first
		if wantNorm != "" || wantUUID != "" {
			for i := len(records) - 1; i >= 0; i-- {
				if matchesTranscriptRecord(records[i], wantNorm, wantUUID) {
					matchIdx = i
					break
				}
			}
		}
		// 2. Match by Watcher session ID
		if matchIdx == -1 && activeRecID != "" {
			for i := len(records) - 1; i >= 0; i-- {
				if records[i].SessionID == activeRecID {
					matchIdx = i
					break
				}
			}
		}
		// 3. Fallback matching ONLY for unpinned/legacy callers without WatcherSessionID
		if matchIdx == -1 && opts.WatcherSessionID == "" {
			if opts.TranscriptPath == "" {
				for i := len(records) - 1; i >= 0; i-- {
					if agentsCompatible(records[i].Agent, agent) {
						matchIdx = i
						break
					}
				}
				if matchIdx == -1 && len(records) > 0 && agent == "" {
					matchIdx = len(records) - 1
				}
			} else {
				for i := len(records) - 1; i >= 0; i-- {
					if records[i].TranscriptPath == "" && agentsCompatible(records[i].Agent, agent) {
						matchIdx = i
						break
					}
				}
			}
		}

		// True /clear lineage branching: same watcher session now reports a DIFFERENT transcript_path
		// (skip branching when the previous path was just an empty placeholder with no UUID yet).
		isPlaceholderPrev := matchIdx >= 0 && records[matchIdx].Turns == 0 && len(records[matchIdx].Messages) == 0 && extractUUIDFromPath(records[matchIdx].TranscriptPath) == ""
		if matchIdx >= 0 && wantNorm != "" && records[matchIdx].TranscriptPath != "" &&
			normalizeTranscriptPath(records[matchIdx].TranscriptPath) != wantNorm && !isPlaceholderPrev {
			records[matchIdx].EndedAt = now
			if agent == "" {
				agent = records[matchIdx].Agent
			}
			childID := NewSessionID()
			child := SessionRecord{
				SessionID:      childID,
				ParentID:       records[matchIdx].SessionID,
				TopicID:        opts.TopicID,
				Agent:          agent,
				Trigger:        "clear",
				TranscriptPath: opts.TranscriptPath,
				StartedAt:      now,
				EndedAt:        now,
			}
			_ = enrichSessionFromTranscript(opts.RootDir, opts.TopicID, &child, false, nil)
			records = append(records, child)

			if opts.WatcherSessionID != "" {
				if binding == nil {
					binding = &SessionBinding{
						RootSessionID: opts.WatcherSessionID,
						TopicID:       opts.TopicID,
						Agent:         agent,
					}
				}
				binding.SessionID = child.SessionID
				binding.ParentSessionID = child.ParentID
				binding.TranscriptPath = opts.TranscriptPath
				binding.PrevTranscriptPath = ""
				binding.PrevTranscriptTurns = 0
				binding.PrevTranscriptSize = 0
				_ = SaveSessionBinding(opts.RootDir, *binding)
			}

			return saveSessionsUnlocked(opts.RootDir, opts.TopicID, records)
		}

		// No matching existing record -> append a new SessionRecord
		if matchIdx == -1 {
			recID := activeRecID
			if recID == "" {
				recID = NewSessionID()
			}
			trigger := "auto-sync"
			if parentRecID != "" {
				trigger = "switch"
			}
			rec := SessionRecord{
				SessionID:      recID,
				ParentID:       parentRecID,
				TopicID:        opts.TopicID,
				Agent:          agent,
				Trigger:        trigger,
				TranscriptPath: opts.TranscriptPath,
				StartedAt:      now,
				EndedAt:        now,
			}

			if rec.TranscriptPath == "" && opts.AllowHeuristic {
				canGuess := OtherLiveSameAgentCount(opts.RootDir, agent, opts.WatcherSessionID) == 0
				if canGuess {
					claimed := ClaimedTranscripts(opts.RootDir, opts.TopicID, recID)
					enrichSessionFromTranscript(opts.RootDir, opts.TopicID, &rec, true, claimed)
				}
				// Do not create an empty ghost record when switching topics without a fresh transcript yet
				if rec.TranscriptPath == "" && parentRecID != "" {
					return nil
				}
			} else if rec.TranscriptPath != "" {
				enrichSessionFromTranscript(opts.RootDir, opts.TopicID, &rec, false, nil)
			}

			records = append(records, rec)
			if binding != nil && rec.TranscriptPath != "" {
				binding.TranscriptPath = rec.TranscriptPath
				binding.PrevTranscriptPath = ""
				binding.PrevTranscriptTurns = 0
				binding.PrevTranscriptSize = 0
				_ = SaveSessionBinding(opts.RootDir, *binding)
			}
			return saveSessionsUnlocked(opts.RootDir, opts.TopicID, records)
		}

		// Existing record matched -> update metadata and enrich safely
		if opts.TranscriptPath != "" {
			records[matchIdx].TranscriptPath = opts.TranscriptPath
		}
		if agent != "" && records[matchIdx].Agent == "" {
			records[matchIdx].Agent = agent
		}
		records[matchIdx].EndedAt = now

		canGuess := opts.AllowHeuristic &&
			records[matchIdx].TranscriptPath == "" &&
			OtherLiveSameAgentCount(opts.RootDir, records[matchIdx].Agent, opts.WatcherSessionID) == 0

		var claimed map[string]bool
		if canGuess {
			claimed = ClaimedTranscripts(opts.RootDir, opts.TopicID, records[matchIdx].SessionID)
		}
		_ = enrichSessionFromTranscript(opts.RootDir, opts.TopicID, &records[matchIdx], canGuess, claimed)

		if binding != nil && records[matchIdx].TranscriptPath != "" {
			binding.TranscriptPath = records[matchIdx].TranscriptPath
			binding.PrevTranscriptPath = ""
			binding.PrevTranscriptTurns = 0
			binding.PrevTranscriptSize = 0
			_ = SaveSessionBinding(opts.RootDir, *binding)
		}

		return saveSessionsUnlocked(opts.RootDir, opts.TopicID, records)
	})
}

// SyncLatestSessionFromTranscript updates the matching or most recent session record for a topic.
func SyncLatestSessionFromTranscript(rootDir, topicID, agent, transcriptPath string) error {
	return SyncSessionFromTranscript(SyncOptions{
		RootDir:          rootDir,
		TopicID:          topicID,
		Agent:            agent,
		TranscriptPath:   transcriptPath,
		WatcherSessionID: os.Getenv("WATCHER_SESSION_ID"),
		AllowHeuristic:   transcriptPath == "",
	})
}

func isUUIDLike(s string) bool {
	return len(s) == 36 && strings.Count(s, "-") == 4
}

// NativeConversationID extracts the underlying agent UUID (for agy --conversation <uuid> or claude --resume <uuid>).
func (r *SessionRecord) NativeConversationID() string {
	if isUUIDLike(r.SessionID) {
		return r.SessionID
	}
	return extractUUIDFromPath(r.TranscriptPath)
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
			return "codex", []string{"resume", uuidIfValid(nativeID)}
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

func uuidIfValid(id string) string {
	return id
}
