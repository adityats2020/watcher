package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// LiveSessionLock tracks a currently running AI agent session inside .watcher/locks/.
type LiveSessionLock struct {
	SessionID      string    `json:"session_id,omitempty"`
	TopicID        string    `json:"topic_id"`
	Agent          string    `json:"agent"`
	PID            int       `json:"pid"`
	AgentPID       int       `json:"agent_pid,omitempty"`
	GOOS           string    `json:"goos"`
	Cwd            string    `json:"cwd,omitempty"`
	TermProgram    string    `json:"term_program,omitempty"`
	WTSession      string    `json:"wt_session,omitempty"`
	MuxKind        string    `json:"mux_kind,omitempty"`
	MuxWorkspaceID string    `json:"mux_workspace_id,omitempty"`
	MuxTabID       string    `json:"mux_tab_id,omitempty"`
	MuxPaneID      string    `json:"mux_pane_id,omitempty"`
	StartedAt      time.Time `json:"started_at"`
	HeartbeatAt    time.Time `json:"heartbeat_at"`
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func captureCurrentMuxMeta() (kind, wsID, tabID, paneID string) {
	switch {
	case strings.TrimSpace(os.Getenv("TMUX")) != "":
		return "tmux", "", "", strings.TrimSpace(os.Getenv("TMUX_PANE"))
	case firstNonEmptyEnv("CMUX_WORKSPACE_ID", "CMUX_SOCKET", "CMUX_TUI_SOCKET") != "":
		return "cmux", strings.TrimSpace(os.Getenv("CMUX_WORKSPACE_ID")), "", ""
	case firstNonEmptyEnv("WMUX_WORKSPACE_ID", "WMUX_SURFACE_ID", "WMUX_PTY_ID", "WMUX_PANE_ID", "WMUX_SOCKET", "WMUX_REMOTE") != "":
		return "wmux",
			strings.TrimSpace(os.Getenv("WMUX_WORKSPACE_ID")),
			strings.TrimSpace(os.Getenv("WMUX_SURFACE_ID")),
			firstNonEmptyEnv("WMUX_PTY_ID", "WMUX_PANE_ID")
	case firstNonEmptyEnv("HERDR_ENV", "HERDR_WORKSPACE_ID", "HERDR_TAB_ID", "HERDR_PANE_ID", "HERDR_SOCKET_PATH", "HERDR_BIN_PATH", "HC_TERMINAL_ID", "HERDR_SESSION", "HERDR_SOCKET") != "":
		return "herdr",
			strings.TrimSpace(os.Getenv("HERDR_WORKSPACE_ID")),
			strings.TrimSpace(os.Getenv("HERDR_TAB_ID")),
			firstNonEmptyEnv("HERDR_PANE_ID", "HC_TERMINAL_ID")
	default:
		return "", "", "", ""
	}
}

func locksDir(rootDir string) string {
	return filepath.Join(rootDir, ".watcher", "locks")
}

func writeLiveLock(lockPath string, lock LiveSessionLock) {
	data, err := json.Marshal(lock)
	if err != nil {
		return
	}
	_ = atomicWriteFile(lockPath, data, 0644)
}

// StartLiveSession registers a running agent session lock file under .watcher/locks/
// and returns an idempotent cleanup function that removes the lock when the session exits.
func StartLiveSession(rootDir, topicID, agent string) func() {
	return StartLiveSessionWithID(rootDir, topicID, agent, "")
}

// StartLiveSessionWithID registers a running agent session lock associated with a watcher session ID.
func StartLiveSessionWithID(rootDir, topicID, agent, sessionID string) func() {
	if rootDir == "" || topicID == "" {
		return func() {}
	}
	dir := locksDir(rootDir)
	_ = os.MkdirAll(dir, 0755)

	pid := os.Getpid()
	now := time.Now().UTC()
	safeTopic := safeIDToken(topicID)
	lockPath := filepath.Join(dir, fmt.Sprintf("live-%s-%d-%d.json", safeTopic, pid, now.UnixNano()))

	muxKind, muxWS, muxTab, muxPane := captureCurrentMuxMeta()
	cwd, _ := os.Getwd()
	termProg := firstNonEmptyEnv("TERM_PROGRAM", "LC_TERMINAL", "TERMINAL_EMULATOR")
	if termProg == "" && strings.TrimSpace(os.Getenv("WT_SESSION")) != "" {
		termProg = "Windows Terminal"
	}
	lock := LiveSessionLock{
		SessionID:      sessionID,
		TopicID:        topicID,
		Agent:          agent,
		PID:            pid,
		GOOS:           runtime.GOOS,
		Cwd:            cwd,
		TermProgram:    termProg,
		WTSession:      strings.TrimSpace(os.Getenv("WT_SESSION")),
		MuxKind:        muxKind,
		MuxWorkspaceID: muxWS,
		MuxTabID:       muxTab,
		MuxPaneID:      muxPane,
		StartedAt:      now,
		HeartbeatAt:    now,
	}
	writeLiveLock(lockPath, lock)

	done := make(chan struct{})
	var mu sync.Mutex
	var once sync.Once
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case t := <-ticker.C:
				mu.Lock()
				lock.HeartbeatAt = t.UTC()
				writeLiveLock(lockPath, lock)
				mu.Unlock()
			}
		}
	}()

	return func() {
		once.Do(func() {
			close(done)
			wg.Wait()
			mu.Lock()
			_ = os.Remove(lockPath)
			_ = os.Remove(lockPath + ".tmp")
			mu.Unlock()
		})
	}
}

func isLiveLockAlive(lock LiveSessionLock) bool {
	if lock.GOOS == "" || lock.GOOS == runtime.GOOS {
		return isProcessAlive(lock.PID)
	}
	// Cross-OS lock (e.g., WSL Linux session viewed from Windows TUI): use fresh heartbeat window
	refTime := lock.HeartbeatAt
	if refTime.IsZero() {
		refTime = lock.StartedAt
	}
	return !refTime.IsZero() && time.Since(refTime) < 45*time.Second
}

func readActiveLiveLocks(rootDir string) []LiveSessionLock {
	if rootDir == "" {
		return nil
	}
	dir := locksDir(rootDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var active []LiveSessionLock
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "live-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		fullPath := filepath.Join(dir, name)
		data, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		var lock LiveSessionLock
		if err := json.Unmarshal(data, &lock); err != nil || lock.TopicID == "" {
			continue
		}

		if !isLiveLockAlive(lock) {
			_ = os.Remove(fullPath)
			if lock.SessionID != "" {
				_ = RemoveSessionBinding(rootDir, lock.SessionID)
			}
			continue
		}
		active = append(active, lock)
	}
	return active
}

// IsProcessAlive reports whether the OS process with the given PID is still running.
func IsProcessAlive(pid int) bool {
	return isProcessAlive(pid)
}

// ActiveLiveLocks returns all currently alive LiveSessionLock records under rootDir,
// automatically pruning stale locks for exited processes.
func ActiveLiveLocks(rootDir string) []LiveSessionLock {
	return readActiveLiveLocks(rootDir)
}

// LiveSessionMap returns active live session locks keyed by session ID
// (including post-/clear or post-switch active session IDs from SessionBinding).
func LiveSessionMap(rootDir string) map[string]LiveSessionLock {
	out := make(map[string]LiveSessionLock)
	for _, lock := range readActiveLiveLocks(rootDir) {
		if lock.SessionID == "" {
			continue
		}
		out[lock.SessionID] = lock
		if b, err := LoadSessionBinding(rootDir, lock.SessionID); err == nil && b != nil && b.SessionID != "" && b.SessionID != lock.SessionID {
			out[b.SessionID] = lock
		}
	}
	return out
}

// FindLiveSession returns the active live lock for sessionID if that session is currently running.
func FindLiveSession(rootDir, sessionID string) *LiveSessionLock {
	if rootDir == "" || strings.TrimSpace(sessionID) == "" {
		return nil
	}
	if lock, ok := LiveSessionMap(rootDir)[sessionID]; ok {
		copyLock := lock
		return &copyLock
	}
	return nil
}

// LiveSessionCounts returns the number of currently active AI sessions per topic ID,
// automatically pruning stale or dead lock files.
func LiveSessionCounts(rootDir string) map[string]int {
	counts := make(map[string]int)
	for _, lock := range readActiveLiveLocks(rootDir) {
		topicID := lock.TopicID
		if lock.SessionID != "" {
			if b, err := LoadSessionBinding(rootDir, lock.SessionID); err == nil && b.TopicID != "" {
				topicID = b.TopicID
			}
		}
		counts[topicID]++
	}
	return counts
}

func normalizeAgentFamily(agent string) string {
	a := strings.ToLower(strings.TrimSpace(agent))
	switch {
	case strings.Contains(a, "agy") || strings.Contains(a, "antigravity"):
		return "agy"
	case strings.Contains(a, "claude"):
		return "claude"
	case strings.Contains(a, "codex"):
		return "codex"
	case strings.Contains(a, "gemini"):
		return "gemini"
	case strings.Contains(a, "copilot"):
		return "copilot"
	default:
		return a
	}
}

// OtherLiveSameAgentCount counts currently running sessions of the same agent family
// excluding the caller's own watcher session ID (if provided).
func OtherLiveSameAgentCount(rootDir, agent, excludeSessionID string) int {
	wantFamily := normalizeAgentFamily(agent)
	count := 0
	for _, lock := range readActiveLiveLocks(rootDir) {
		if excludeSessionID != "" && lock.SessionID == excludeSessionID {
			continue
		}
		if wantFamily != "" {
			gotFamily := normalizeAgentFamily(lock.Agent)
			if gotFamily != "" && gotFamily != wantFamily {
				continue
			}
		}
		count++
	}
	return count
}
