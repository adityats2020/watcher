package hub

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/topic"
)

// CollectOptions configures how active sessions are discovered and enriched.
type CollectOptions struct {
	Now                     time.Time
	ProcSnapshot            *ProcessSnapshot // Optional injected snapshot for testing
	SkipProcessDiscovery    bool             // Skip OS process table scan when true
	IncludeGlobalHomeStates bool             // Also check ~/.watcher/locks and ~/.watcher/hub_states
}

// CollectActiveSessions discovers all live AI sessions across Watcher locks, hook states,
// and standalone OS agent processes, classifies each session's live status (including child
// shell processes triggered by the AI), and returns them sorted by urgency:
//  1. Pending Permission
//  2. Pending Response / Question / Next Step
//  3. Currently Working (incl. child shell processes)
//  4. Idle
func CollectActiveSessions(rootDir string, opts CollectOptions) []ActiveSession {
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var snap *ProcessSnapshot
	if opts.ProcSnapshot != nil {
		snap = opts.ProcSnapshot
	} else if !opts.SkipProcessDiscovery {
		snap = SnapshotProcesses()
	}

	// Build topic title lookup map
	topicTitles := make(map[string]string)
	if rootDir != "" {
		if topics, err := topic.ListTopics(rootDir); err == nil {
			for _, t := range topics {
				topicTitles[t.ID] = t.DisplayTitle()
				for _, sub := range t.Subtopics {
					topicTitles[sub.ID] = sub.DisplayTitle()
				}
			}
		}
	}

	roots := collectSearchRoots(rootDir, opts.IncludeGlobalHomeStates)

	// 1. Gather all active Watcher live locks
	bySessionID := make(map[string]*ActiveSession)
	byPID := make(map[int]*ActiveSession)
	var all []*ActiveSession

	for _, r := range roots {
		for _, lock := range session.ActiveLiveLocks(r) {
			topicID := lock.TopicID
			sessID := lock.SessionID
			transcriptPath := ""
			if sessID != "" {
				if b, err := session.LoadSessionBinding(r, sessID); err == nil && b != nil {
					if b.TopicID != "" {
						topicID = b.TopicID
					}
					if b.TranscriptPath != "" {
						transcriptPath = b.TranscriptPath
					}
				}
			}
			if transcriptPath == "" && topicID != "" && sessID != "" {
				transcriptPath = findTranscriptForSession(r, topicID, sessID)
			}

			key := sessID
			if key == "" {
				key = fmt.Sprintf("lock-%s-%d", lock.TopicID, lock.PID)
			}
			if _, exists := bySessionID[key]; exists {
				continue
			}

			agentPID := 0
			if snap != nil && lock.PID > 0 {
				agentPID = snap.FindAgentChildPID(lock.PID, lock.Agent)
			}

			s := &ActiveSession{
				ID:             key,
				SessionID:      sessID,
				TopicID:        topicID,
				TopicTitle:     topicTitles[topicID],
				Agent:          lock.Agent,
				PID:            lock.PID,
				AgentPID:       agentPID,
				Cwd:            lock.Cwd,
				TranscriptPath: transcriptPath,
				State:          StateIdle,
				MuxKind:        lock.MuxKind,
				MuxWorkspaceID: lock.MuxWorkspaceID,
				MuxTabID:       lock.MuxTabID,
				MuxPaneID:      lock.MuxPaneID,
				TermProgram:    lock.TermProgram,
				WTSession:      lock.WTSession,
				StartedAt:      lock.StartedAt,
				UpdatedAt:      lock.HeartbeatAt,
				Source:         "watcher",
			}
			if s.UpdatedAt.IsZero() {
				s.UpdatedAt = s.StartedAt
			}
			all = append(all, s)
			bySessionID[key] = s
			if lock.PID > 0 {
				byPID[lock.PID] = s
			}
			if agentPID > 0 {
				byPID[agentPID] = s
			}
		}
	}

	// 2. Merge live HookStateRecords (covering both Watcher-launched and standalone hook-enabled sessions)
	hookStateBySession := make(map[*ActiveSession]HookStateRecord)
	for _, r := range roots {
		for _, hs := range ReadActiveHookStates(r) {
			var target *ActiveSession
			if hs.WatcherSessionID != "" {
				target = bySessionID[hs.WatcherSessionID]
			}
			if target == nil && hs.SessionKey != "" {
				target = bySessionID[hs.SessionKey]
			}
			if target == nil && hs.PID > 0 {
				target = byPID[hs.PID]
			}
			if target == nil && snap != nil && hs.PID > 0 {
				// Hook may report child or parent PID of a known session
				for _, anc := range snap.AncestorChain(hs.PID) {
					if existing, ok := byPID[anc.PID]; ok {
						target = existing
						break
					}
				}
			}

			if target == nil {
				target = &ActiveSession{
					ID:             hs.SessionKey,
					SessionID:      hs.WatcherSessionID,
					NativeID:       hs.NativeSessionID,
					TopicID:        hs.TopicID,
					TopicTitle:     topicTitles[hs.TopicID],
					Agent:          hs.Agent,
					PID:            hs.PID,
					Cwd:            hs.Cwd,
					TranscriptPath: hs.TranscriptPath,
					State:          hs.State,
					ToolName:       hs.ToolName,
					Detail:         hs.Detail,
					FullDetail:     hs.FullDetail,
					MuxKind:        hs.MuxKind,
					MuxWorkspaceID: hs.MuxWorkspaceID,
					MuxTabID:       hs.MuxTabID,
					MuxPaneID:      hs.MuxPaneID,
					TermProgram:    hs.TermProgram,
					WTSession:      hs.WTSession,
					HostAppPID:     hs.HostAppPID,
					UpdatedAt:      hs.UpdatedAt,
					Source:         "hook",
				}
				all = append(all, target)
				bySessionID[hs.SessionKey] = target
				if hs.WatcherSessionID != "" {
					bySessionID[hs.WatcherSessionID] = target
				}
				if hs.PID > 0 {
					byPID[hs.PID] = target
				}
				hookStateBySession[target] = hs
			} else {
				// Merge richer hook telemetry into existing session
				if prevHS, ok := hookStateBySession[target]; !ok || hs.UpdatedAt.After(prevHS.UpdatedAt) {
					hookStateBySession[target] = hs
					if hs.State != "" {
						target.State = hs.State
					}
					if hs.ToolName != "" {
						target.ToolName = hs.ToolName
					}
					if hs.Detail != "" {
						target.Detail = hs.Detail
					}
					if hs.FullDetail != "" {
						target.FullDetail = hs.FullDetail
					}
					if !hs.UpdatedAt.IsZero() {
						target.UpdatedAt = hs.UpdatedAt
					}
				}
				if target.NativeID == "" && hs.NativeSessionID != "" {
					target.NativeID = hs.NativeSessionID
				}
				if target.TopicID == "" && hs.TopicID != "" {
					target.TopicID = hs.TopicID
					target.TopicTitle = topicTitles[hs.TopicID]
				}
				if target.TranscriptPath == "" && hs.TranscriptPath != "" {
					target.TranscriptPath = hs.TranscriptPath
				}
				if target.Cwd == "" && hs.Cwd != "" {
					target.Cwd = hs.Cwd
				}
				if target.MuxKind == "" && hs.MuxKind != "" {
					target.MuxKind = hs.MuxKind
					target.MuxWorkspaceID = hs.MuxWorkspaceID
					target.MuxTabID = hs.MuxTabID
					target.MuxPaneID = hs.MuxPaneID
				}
				if target.TermProgram == "" && hs.TermProgram != "" {
					target.TermProgram = hs.TermProgram
				}
				if target.HostAppPID == 0 && hs.HostAppPID > 0 {
					target.HostAppPID = hs.HostAppPID
				}
			}
		}
	}

	// 3. Discover standalone AI agent processes not already tracked by locks or hooks
	if snap != nil {
		for _, proc := range snap.FindStandaloneAgentProcesses() {
			if _, ok := byPID[proc.PID]; ok {
				continue
			}
			// Also skip if an ancestor is already tracked (e.g. watcher -> claude)
			alreadyTracked := false
			for _, anc := range snap.AncestorChain(proc.PID) {
				if _, ok := byPID[anc.PID]; ok {
					alreadyTracked = true
					break
				}
			}
			if alreadyTracked {
				continue
			}

			agent := detectAgentFromProcess(proc)
			if agent == "" {
				continue
			}
			s := &ActiveSession{
				ID:        fmt.Sprintf("pid-%d", proc.PID),
				Agent:     agent,
				PID:       proc.PID,
				Cwd:       proc.Cwd,
				State:     StateIdle,
				UpdatedAt: now,
				Source:    "process",
			}
			all = append(all, s)
			byPID[proc.PID] = s
		}
	}

	// 4. Enrich every session with transcript tail, child shell processes, and host window metadata
	out := make([]ActiveSession, 0, len(all))
	for _, s := range all {
		hs, hasHook := hookStateBySession[s]
		enrichSessionLiveState(s, hs, hasHook, snap, now)
		out = append(out, *s)
	}

	SortActiveSessions(out)
	return out
}

func enrichSessionLiveState(s *ActiveSession, hs HookStateRecord, hasHook bool, snap *ProcessSnapshot, now time.Time) {
	// A. Inspect child shell / tool processes triggered by the AI
	if snap != nil && s.PID > 0 {
		rootPID := s.PID
		if s.AgentPID > 0 {
			rootPID = s.AgentPID
		}
		children := snap.FindChildShellProcesses(rootPID, s.Agent)
		if len(children) == 0 && s.AgentPID > 0 && s.PID != s.AgentPID {
			children = snap.FindChildShellProcesses(s.PID, s.Agent)
		}
		s.ChildProcs = children

		if appName, appPID := snap.InferHostAppFromAncestors(s.EffectivePID()); appName != "" {
			if s.TermProgram == "" {
				s.TermProgram = appName
			}
			if s.HostAppPID == 0 {
				s.HostAppPID = appPID
			}
		}
	}

	// B. Inspect transcript tail for richer status when hook state is missing or stale
	var ts TranscriptStatus
	if s.TranscriptPath != "" {
		ts = InspectTranscriptTail(s.TranscriptPath, now)
	}

	if hasHook && hs.State != "" {
		// Trust explicit hook state unless transcript has a newer decisive event (>2s newer)
		if ts.Valid && !hs.UpdatedAt.IsZero() && ts.UpdatedAt.After(hs.UpdatedAt.Add(2*time.Second)) {
			s.State = ts.State
			if ts.ToolName != "" {
				s.ToolName = ts.ToolName
			}
			if ts.Detail != "" {
				s.Detail = ts.Detail
			}
			if ts.FullDetail != "" {
				s.FullDetail = ts.FullDetail
			}
			s.UpdatedAt = ts.UpdatedAt
		} else if s.Detail == "" && ts.Valid {
			s.Detail = ts.Detail
			if s.FullDetail == "" {
				s.FullDetail = ts.FullDetail
			}
		}
	} else if ts.Valid {
		s.State = ts.State
		if ts.ToolName != "" {
			s.ToolName = ts.ToolName
		}
		s.Detail = ts.Detail
		s.FullDetail = ts.FullDetail
		if !ts.UpdatedAt.IsZero() {
			s.UpdatedAt = ts.UpdatedAt
		}
	}

	// C. Active child shell processes promoted to Working (unless explicitly waiting for permission or question)
	if len(s.ChildProcs) > 0 {
		shellSummary := s.ChildProcs[0].Summary()
		if s.State != StatePermission && s.State != StateQuestion {
			s.State = StateWorking
			if s.Detail == "" || strings.HasPrefix(s.Detail, "Idle") || s.Detail == "Thinking..." || s.Detail == "Processing prompt..." {
				s.Detail = fmt.Sprintf("Running: %s", shellSummary)
			} else if !strings.Contains(s.Detail, shellSummary) {
				s.Detail = fmt.Sprintf("%s · %s", truncateOneLine(s.Detail, 42), truncateOneLine(shellSummary, 40))
			}
		}
	}

	// D. Ensure every session has a meaningful default detail string
	if strings.TrimSpace(s.Detail) == "" {
		age := FormatAge(s.UpdatedAt, now)
		switch s.State {
		case StatePermission:
			s.Detail = "Waiting for permission approval"
		case StateQuestion:
			s.Detail = "Waiting for your answer / next step"
		case StateWorking:
			s.Detail = "Working..."
		default:
			s.State = StateIdle
			if age != "" {
				s.Detail = fmt.Sprintf("Idle %s • Ready for prompt", age)
			} else {
				s.Detail = "Idle • Ready for prompt"
			}
		}
	}

	s.WindowHint = BuildWindowHint(*s)
}

// TopicGroup clusters sessions belonging to the same topic (or standalone workspace) inside a state bucket.
type TopicGroup struct {
	Key      string          `json:"key"`
	Label    string          `json:"label"`
	TopicID  string          `json:"topic_id,omitempty"`
	Sessions []ActiveSession `json:"sessions"`
}

// StateGroup clusters topic groups under a single SessionState priority bucket.
type StateGroup struct {
	State  SessionState `json:"state"`
	Topics []TopicGroup `json:"topics"`
}

// SortActiveSessions sorts sessions deterministically by urgency:
// Permission -> Question -> Working -> Idle.
// Within each state bucket, sessions are grouped contiguously by topic (ordered by the most
// recently active topic first, with untagged sessions last), then most recently updated first.
func SortActiveSessions(sessions []ActiveSession) {
	type stateTopicKey struct {
		state    SessionState
		topicKey string
	}
	groupLatest := make(map[stateTopicKey]time.Time, len(sessions))
	for _, s := range sessions {
		k := stateTopicKey{state: s.State, topicKey: s.TopicGroupKey()}
		if prev, ok := groupLatest[k]; !ok || s.UpdatedAt.After(prev) {
			groupLatest[k] = s.UpdatedAt
		}
	}

	sort.SliceStable(sessions, func(i, j int) bool {
		pi, pj := sessions[i].State.Priority(), sessions[j].State.Priority()
		if pi != pj {
			return pi < pj
		}

		ki, kj := sessions[i].TopicGroupKey(), sessions[j].TopicGroupKey()
		if ki != kj {
			// Keep untagged sessions at the bottom of each state bucket
			if ki == "~untagged" {
				return false
			}
			if kj == "~untagged" {
				return true
			}
			ti := groupLatest[stateTopicKey{state: sessions[i].State, topicKey: ki}]
			tj := groupLatest[stateTopicKey{state: sessions[j].State, topicKey: kj}]
			if !ti.Equal(tj) {
				return ti.After(tj)
			}
			return ki < kj
		}

		if !sessions[i].UpdatedAt.Equal(sessions[j].UpdatedAt) {
			return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
		}
		if sessions[i].Agent != sessions[j].Agent {
			return sessions[i].Agent < sessions[j].Agent
		}
		if sessions[i].TopicID != sessions[j].TopicID {
			return sessions[i].TopicID < sessions[j].TopicID
		}
		return sessions[i].PID < sessions[j].PID
	})
}

// GroupSessionsByStateAndTopic organizes a sorted slice of ActiveSessions into
// State -> Topic -> Sessions groups for hierarchical rendering.
func GroupSessionsByStateAndTopic(sessions []ActiveSession) []StateGroup {
	if len(sessions) == 0 {
		return nil
	}
	var groups []StateGroup
	for _, s := range sessions {
		if len(groups) == 0 || groups[len(groups)-1].State != s.State {
			groups = append(groups, StateGroup{State: s.State})
		}
		sg := &groups[len(groups)-1]
		tKey := s.TopicGroupKey()
		if len(sg.Topics) == 0 || sg.Topics[len(sg.Topics)-1].Key != tKey {
			sg.Topics = append(sg.Topics, TopicGroup{
				Key:     tKey,
				Label:   s.TopicGroupLabel(),
				TopicID: s.TopicID,
			})
		}
		tg := &sg.Topics[len(sg.Topics)-1]
		tg.Sessions = append(tg.Sessions, s)
	}
	return groups
}

func collectSearchRoots(rootDir string, includeHome bool) []string {
	var roots []string
	seen := make(map[string]bool)
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if !seen[key] {
			seen[key] = true
			roots = append(roots, clean)
		}
	}
	add(rootDir)
	if includeHome {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if info, err := os.Stat(filepath.Join(home, ".watcher")); err == nil && info.IsDir() {
				add(home)
			}
		}
	}
	return roots
}

func findTranscriptForSession(rootDir, topicID, sessionID string) string {
	records, err := session.ListSessions(rootDir, topicID)
	if err != nil {
		return ""
	}
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].SessionID == sessionID && records[i].TranscriptPath != "" {
			return records[i].TranscriptPath
		}
	}
	return ""
}

// FormatSessionPreviewMarkdown builds a rich Markdown detail view for the Hub's right-hand preview pane.
func FormatSessionPreviewMarkdown(sess ActiveSession, rootDir string) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("## %s %s — `%s`\n\n", sess.State.Icon(), sess.State.LongLabel(), sess.DisplayName()))

	sb.WriteString("| Field | Value |\n")
	sb.WriteString("| :--- | :--- |\n")
	sb.WriteString(fmt.Sprintf("| **State** | **%s** (`%s`) |\n", sess.State.LongLabel(), sess.State.Label()))
	sb.WriteString(fmt.Sprintf("| **Agent** | `%s` |\n", sess.Agent))
	if sess.TopicID != "" {
		tLabel := sess.TopicID
		if sess.TopicTitle != "" && sess.TopicTitle != sess.TopicID {
			tLabel = fmt.Sprintf("%s (%s)", sess.TopicTitle, sess.TopicID)
		}
		sb.WriteString(fmt.Sprintf("| **Topic** | %s |\n", tLabel))
	}
	if sess.WindowHint != "" {
		sb.WriteString(fmt.Sprintf("| **Tool / Window** | `%s` |\n", sess.WindowHint))
	}
	if sess.EffectivePID() > 0 {
		sb.WriteString(fmt.Sprintf("| **PID** | `%d` |\n", sess.EffectivePID()))
	}
	if sess.Cwd != "" {
		sb.WriteString(fmt.Sprintf("| **Working Dir** | `%s` |\n", sess.Cwd))
	}
	if !sess.UpdatedAt.IsZero() {
		sb.WriteString(fmt.Sprintf("| **Last Activity** | %s (%s ago) |\n",
			sess.UpdatedAt.Local().Format("15:04:05"),
			FormatAge(sess.UpdatedAt, time.Now().UTC()),
		))
	}
	sb.WriteString("| **Action** | Press **`Enter`** to jump directly to this session window |\n\n")

	// State-specific highlighted detail section
	switch sess.State {
	case StatePermission:
		sb.WriteString("### 🔐 Permission Needed\n\n")
	case StateQuestion:
		sb.WriteString("### ❓ Response / Next Step Needed\n\n")
	case StateWorking:
		sb.WriteString("### ⚙ Currently Running\n\n")
	default:
		sb.WriteString("### 💤 Last Idle Status\n\n")
	}
	if sess.ToolName != "" {
		sb.WriteString(fmt.Sprintf("**Tool:** `%s`\n\n", sess.ToolName))
	}
	detailBody := strings.TrimSpace(sess.FullDetail)
	if detailBody == "" {
		detailBody = strings.TrimSpace(sess.Detail)
	}
	if detailBody != "" {
		if len([]rune(detailBody)) > 800 {
			detailBody = string([]rune(detailBody)[:797]) + "..."
		}
		sb.WriteString(detailBody + "\n\n")
	}

	// Active child shell / tool processes triggered by the AI
	if len(sess.ChildProcs) > 0 {
		sb.WriteString("### 🖥️ Running Child Processes\n\n")
		for _, cp := range sess.ChildProcs {
			sb.WriteString(fmt.Sprintf("- **PID `%d`** (`%s`): `%s`\n", cp.PID, cp.Name, cp.Summary()))
		}
		sb.WriteString("\n")
	}

	// Recent transcript messages if available
	if rootDir != "" && sess.TopicID != "" && sess.SessionID != "" {
		if msgs, err := session.GetRecentMessages(rootDir, sess.TopicID, sess.SessionID, 6); err == nil && len(msgs) > 0 {
			sb.WriteString("### 💬 Recent Messages\n\n")
			for _, m := range msgs {
				role := "**👤 User**"
				if strings.EqualFold(m.Role, "assistant") {
					role = fmt.Sprintf("**🤖 %s**", sess.Agent)
				}
				if m.Timestamp != "" {
					role += fmt.Sprintf(" `[%s]`", m.Timestamp)
				}
				sb.WriteString(role + "\n")
				content := strings.TrimSpace(m.Content)
				if len([]rune(content)) > 360 {
					content = string([]rune(content)[:357]) + "..."
				}
				sb.WriteString(content + "\n\n")
			}
		}
	}

	return sb.String()
}
