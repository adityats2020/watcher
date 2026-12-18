package hub

import (
	"fmt"
	"strings"
	"time"
)

// SessionState classifies an active AI session's urgency in the Session Hub.
type SessionState string

const (
	StatePermission SessionState = "permission" // Pending user permission / tool approval
	StateQuestion   SessionState = "question"   // Pending user response for a question / next step
	StateWorking    SessionState = "working"    // Currently working (including child shell processes)
	StateIdle       SessionState = "idle"       // Idle, waiting for next prompt
)

// Priority returns the sort rank for a SessionState (lower = higher urgency).
func (s SessionState) Priority() int {
	switch s {
	case StatePermission:
		return 0
	case StateQuestion:
		return 1
	case StateWorking:
		return 2
	case StateIdle:
		return 3
	default:
		return 4
	}
}

// Label returns a concise human-readable badge label for the state.
func (s SessionState) Label() string {
	switch s {
	case StatePermission:
		return "PERM"
	case StateQuestion:
		return "ASK"
	case StateWorking:
		return "WORK"
	case StateIdle:
		return "IDLE"
	default:
		return "LIVE"
	}
}

// LongLabel returns a descriptive status heading for preview panels and CLI output.
func (s SessionState) LongLabel() string {
	switch s {
	case StatePermission:
		return "Pending Permission"
	case StateQuestion:
		return "Pending Response / Next Step"
	case StateWorking:
		return "Currently Working"
	case StateIdle:
		return "Idle"
	default:
		return "Active"
	}
}

// Icon returns a compact status glyph for the state.
func (s SessionState) Icon() string {
	switch s {
	case StatePermission:
		return "🔐"
	case StateQuestion:
		return "❓"
	case StateWorking:
		return "⚙"
	case StateIdle:
		return "💤"
	default:
		return "●"
	}
}

// ChildProcess represents an active shell or tool subprocess spawned by an AI session.
type ChildProcess struct {
	PID         int    `json:"pid"`
	PPID        int    `json:"ppid,omitempty"`
	Name        string `json:"name"`
	CommandLine string `json:"command_line,omitempty"`
}

// Summary returns a concise display string for a child process.
func (c ChildProcess) Summary() string {
	cmd := strings.TrimSpace(c.CommandLine)
	if cmd == "" {
		cmd = strings.TrimSpace(c.Name)
	}
	if len(cmd) > 96 {
		cmd = cmd[:93] + "..."
	}
	return cmd
}

// ActiveSession is a unified, priority-sortable view of a live AI session across
// Watcher-launched sessions, hook-reported sessions, and standalone terminal sessions.
type ActiveSession struct {
	ID             string         `json:"id"`
	SessionID      string         `json:"session_id,omitempty"`
	NativeID       string         `json:"native_id,omitempty"`
	TopicID        string         `json:"topic_id,omitempty"`
	TopicTitle     string         `json:"topic_title,omitempty"`
	Agent          string         `json:"agent"`
	PID            int            `json:"pid,omitempty"`
	AgentPID       int            `json:"agent_pid,omitempty"`
	Cwd            string         `json:"cwd,omitempty"`
	TranscriptPath string         `json:"transcript_path,omitempty"`
	State          SessionState   `json:"state"`
	ToolName       string         `json:"tool_name,omitempty"`
	Detail         string         `json:"detail"`
	FullDetail     string         `json:"full_detail,omitempty"`
	ChildProcs     []ChildProcess `json:"child_procs,omitempty"`
	MuxKind        string         `json:"mux_kind,omitempty"`
	MuxWorkspaceID string         `json:"mux_workspace_id,omitempty"`
	MuxTabID       string         `json:"mux_tab_id,omitempty"`
	MuxPaneID      string         `json:"mux_pane_id,omitempty"`
	TermProgram    string         `json:"term_program,omitempty"`
	WTSession      string         `json:"wt_session,omitempty"`
	HostAppPID     int            `json:"host_app_pid,omitempty"`
	WindowHint     string         `json:"window_hint,omitempty"`
	StartedAt      time.Time      `json:"started_at,omitempty"`
	UpdatedAt      time.Time      `json:"updated_at,omitempty"`
	Source         string         `json:"source,omitempty"` // "watcher", "hook", "process"
}

// TopicGroupKey returns a normalized grouping key for clustering sessions by topic within a state.
func (a ActiveSession) TopicGroupKey() string {
	if strings.TrimSpace(a.TopicID) != "" {
		return "topic:" + strings.ToLower(strings.TrimSpace(a.TopicID))
	}
	if base := lastPathSegment(a.Cwd); base != "" {
		return "cwd:" + strings.ToLower(base)
	}
	return "~untagged"
}

// TopicGroupLabel returns a human-readable topic (or workspace) heading for grouping inside each state.
func (a ActiveSession) TopicGroupLabel() string {
	if strings.TrimSpace(a.TopicID) != "" {
		if a.TopicTitle != "" && !strings.EqualFold(a.TopicTitle, a.TopicID) {
			return fmt.Sprintf("%s (%s)", a.TopicTitle, a.TopicID)
		}
		return a.TopicID
	}
	if base := lastPathSegment(a.Cwd); base != "" {
		return "Standalone · " + base
	}
	return "Untagged"
}

// DisplayName returns a concise identifier combining agent and topic or folder.
func (a ActiveSession) DisplayName() string {
	agent := a.Agent
	if agent == "" {
		agent = "agent"
	}
	if a.TopicID != "" {
		return fmt.Sprintf("%s · %s", agent, a.TopicID)
	}
	if a.Cwd != "" {
		base := lastPathSegment(a.Cwd)
		if base != "" {
			return fmt.Sprintf("%s · %s", agent, base)
		}
	}
	if a.PID > 0 {
		return fmt.Sprintf("%s · pid %d", agent, a.PID)
	}
	return agent
}

// EffectivePID returns the best PID for process tree / window focusing.
func (a ActiveSession) EffectivePID() int {
	if a.AgentPID > 0 {
		return a.AgentPID
	}
	return a.PID
}

// FormatAge returns a compact human-readable duration since UpdatedAt (e.g. "12s", "4m", "2h").
func FormatAge(t time.Time, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func lastPathSegment(p string) string {
	p = strings.TrimRight(p, `/\`)
	if p == "" {
		return ""
	}
	idx := strings.LastIndexAny(p, `/\`)
	if idx == -1 {
		return p
	}
	return p[idx+1:]
}

// HookStateRecord is persisted atomically under .watcher/hub_states/ by agent lifecycle hooks.
type HookStateRecord struct {
	SessionKey       string       `json:"session_key"`
	WatcherSessionID string       `json:"watcher_session_id,omitempty"`
	NativeSessionID  string       `json:"native_session_id,omitempty"`
	TopicID          string       `json:"topic_id,omitempty"`
	Agent            string       `json:"agent"`
	PID              int          `json:"pid,omitempty"`
	GOOS             string       `json:"goos,omitempty"`
	Cwd              string       `json:"cwd,omitempty"`
	TranscriptPath   string       `json:"transcript_path,omitempty"`
	State            SessionState `json:"state"`
	ToolName         string       `json:"tool_name,omitempty"`
	Detail           string       `json:"detail,omitempty"`
	FullDetail       string       `json:"full_detail,omitempty"`
	MuxKind          string       `json:"mux_kind,omitempty"`
	MuxWorkspaceID   string       `json:"mux_workspace_id,omitempty"`
	MuxTabID         string       `json:"mux_tab_id,omitempty"`
	MuxPaneID        string       `json:"mux_pane_id,omitempty"`
	TermProgram      string       `json:"term_program,omitempty"`
	WTSession        string       `json:"wt_session,omitempty"`
	HostAppPID       int          `json:"host_app_pid,omitempty"`
	UpdatedAt        time.Time    `json:"updated_at"`
}
