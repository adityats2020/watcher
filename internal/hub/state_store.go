package hub

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/adityats2020/watcher/internal/session"
)

func hubStatesDir(rootDir string) string {
	return filepath.Join(rootDir, ".watcher", "hub_states")
}

func safeStateKey(key string) string {
	var sb strings.Builder
	for _, r := range key {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('_')
		}
	}
	res := strings.Trim(sb.String(), "_")
	if res == "" {
		return "session"
	}
	if len(res) > 80 {
		res = res[:80]
	}
	return res
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// CaptureCurrentEnvMeta captures multiplexer and terminal window metadata from the current environment.
func CaptureCurrentEnvMeta() (muxKind, muxWS, muxTab, muxPane, termProg, wtSess string) {
	switch {
	case strings.TrimSpace(os.Getenv("TMUX")) != "":
		muxKind = "tmux"
		muxPane = strings.TrimSpace(os.Getenv("TMUX_PANE"))
	case firstNonEmptyEnv("CMUX_WORKSPACE_ID", "CMUX_SOCKET", "CMUX_TUI_SOCKET") != "":
		muxKind = "cmux"
		muxWS = strings.TrimSpace(os.Getenv("CMUX_WORKSPACE_ID"))
	case firstNonEmptyEnv("WMUX_WORKSPACE_ID", "WMUX_SURFACE_ID", "WMUX_PTY_ID", "WMUX_PANE_ID", "WMUX_SOCKET", "WMUX_REMOTE") != "":
		muxKind = "wmux"
		muxWS = strings.TrimSpace(os.Getenv("WMUX_WORKSPACE_ID"))
		muxTab = strings.TrimSpace(os.Getenv("WMUX_SURFACE_ID"))
		muxPane = firstNonEmptyEnv("WMUX_PTY_ID", "WMUX_PANE_ID")
	case firstNonEmptyEnv("HERDR_ENV", "HERDR_WORKSPACE_ID", "HERDR_TAB_ID", "HERDR_PANE_ID", "HERDR_SOCKET_PATH", "HERDR_BIN_PATH", "HC_TERMINAL_ID", "HERDR_SESSION", "HERDR_SOCKET") != "":
		muxKind = "herdr"
		muxWS = strings.TrimSpace(os.Getenv("HERDR_WORKSPACE_ID"))
		muxTab = strings.TrimSpace(os.Getenv("HERDR_TAB_ID"))
		muxPane = firstNonEmptyEnv("HERDR_PANE_ID", "HC_TERMINAL_ID")
	}

	termProg = firstNonEmptyEnv("TERM_PROGRAM", "LC_TERMINAL", "TERMINAL_EMULATOR")
	wtSess = strings.TrimSpace(os.Getenv("WT_SESSION"))
	if termProg == "" && wtSess != "" {
		termProg = "Windows Terminal"
	}
	if termProg == "" && strings.TrimSpace(os.Getenv("VSCODE_PID")) != "" {
		termProg = "VS Code"
	}
	return
}

// WriteHookState atomically writes or updates a live hook state record under <rootDir>/.watcher/hub_states/.
func WriteHookState(rootDir string, rec HookStateRecord) error {
	if rootDir == "" || strings.TrimSpace(rec.SessionKey) == "" {
		return nil
	}
	dir := hubStatesDir(rootDir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = time.Now().UTC()
	}
	if rec.GOOS == "" {
		rec.GOOS = runtime.GOOS
	}
	if rec.MuxKind == "" && rec.TermProgram == "" && rec.WTSession == "" {
		mk, mw, mt, mp, tp, wt := CaptureCurrentEnvMeta()
		rec.MuxKind = mk
		rec.MuxWorkspaceID = mw
		rec.MuxTabID = mt
		rec.MuxPaneID = mp
		rec.TermProgram = tp
		rec.WTSession = wt
	}

	target := filepath.Join(dir, "state-"+safeStateKey(rec.SessionKey)+".json")

	// Preserve prior metadata (e.g. TranscriptPath, TopicID, PID, Mux) if not provided in this hook event
	if prevData, err := os.ReadFile(target); err == nil && len(prevData) > 0 {
		var prev HookStateRecord
		if json.Unmarshal(prevData, &prev) == nil {
			if rec.WatcherSessionID == "" {
				rec.WatcherSessionID = prev.WatcherSessionID
			}
			if rec.NativeSessionID == "" {
				rec.NativeSessionID = prev.NativeSessionID
			}
			if rec.TopicID == "" {
				rec.TopicID = prev.TopicID
			}
			if rec.Agent == "" {
				rec.Agent = prev.Agent
			}
			if rec.PID == 0 {
				rec.PID = prev.PID
			}
			if rec.Cwd == "" {
				rec.Cwd = prev.Cwd
			}
			if rec.TranscriptPath == "" {
				rec.TranscriptPath = prev.TranscriptPath
			}
			if rec.MuxKind == "" {
				rec.MuxKind = prev.MuxKind
				rec.MuxWorkspaceID = prev.MuxWorkspaceID
				rec.MuxTabID = prev.MuxTabID
				rec.MuxPaneID = prev.MuxPaneID
			}
			if rec.TermProgram == "" {
				rec.TermProgram = prev.TermProgram
			}
			if rec.WTSession == "" {
				rec.WTSession = prev.WTSession
			}
			if rec.HostAppPID == 0 {
				rec.HostAppPID = prev.HostAppPID
			}
		}
	}

	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.%d.tmp", target, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	for i := 0; i < 6; i++ {
		if err := os.Rename(tmp, target); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = os.Remove(tmp)
	return os.WriteFile(target, data, 0644)
}

// RemoveHookState removes a session's hub state file (called on session-end).
func RemoveHookState(rootDir, sessionKey string) {
	if rootDir == "" || strings.TrimSpace(sessionKey) == "" {
		return
	}
	target := filepath.Join(hubStatesDir(rootDir), "state-"+safeStateKey(sessionKey)+".json")
	_ = os.Remove(target)
}

func isHookStateAlive(rec HookStateRecord, now time.Time) bool {
	if rec.PID > 0 && (rec.GOOS == "" || rec.GOOS == runtime.GOOS) {
		return session.IsProcessAlive(rec.PID)
	}
	// Fallback when PID is unknown or cross-OS: expire after 2 hours of silence
	if rec.UpdatedAt.IsZero() {
		return false
	}
	return now.Sub(rec.UpdatedAt) < 2*time.Hour
}

// ReadActiveHookStates reads all live HookStateRecords under rootDir and prunes dead ones.
func ReadActiveHookStates(rootDir string) []HookStateRecord {
	if rootDir == "" {
		return nil
	}
	dir := hubStatesDir(rootDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	now := time.Now().UTC()
	var out []HookStateRecord
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "state-") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(full)
		if err != nil || len(data) == 0 {
			continue
		}
		var rec HookStateRecord
		if json.Unmarshal(data, &rec) != nil || rec.SessionKey == "" {
			continue
		}
		if !isHookStateAlive(rec, now) {
			_ = os.Remove(full)
			continue
		}
		out = append(out, rec)
	}
	return out
}
