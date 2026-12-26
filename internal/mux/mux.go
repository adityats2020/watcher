package mux

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/adityats2020/watcher/internal/topic"
)

// Kind identifies the active terminal multiplexer.
type Kind string

const (
	KindNone  Kind = "none"
	KindCMUX  Kind = "cmux"  // macOS primary: Ghostty-based AI multiplexer with collapsible sidebar workspace-groups
	KindWMUX  Kind = "wmux"  // Windows primary: native equivalent of cmux (openwong2kim.wmux)
	KindHerdr Kind = "herdr" // Linux primary: Rust/Ratatui AI agent multiplexer (herdrdev/herdr & hc)
	KindTMUX  Kind = "tmux"  // Linux/POSIX fallback: classic tmux multiplexer
)

// CommandRunner abstracts CLI execution for testability across OSes.
type CommandRunner interface {
	Run(name string, args ...string) ([]byte, error)
	LookPath(file string) (string, error)
	Getenv(key string) string
}

type osCommandRunner struct{}

func (osCommandRunner) Run(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	if filepath.Base(name) == "cmux" {
		cmd.Env = append(os.Environ(), "CMUX_QUIET=1")
	}
	return cmd.CombinedOutput()
}

func (osCommandRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func (osCommandRunner) Getenv(key string) string {
	return os.Getenv(key)
}

// DefaultRunner is the default OS command runner.
var DefaultRunner CommandRunner = osCommandRunner{}

// TopicGroupEntry tracks open multiplexer workspaces belonging to a root topic group.
type TopicGroupEntry struct {
	GroupID      string    `json:"group_id"`
	MuxKind      Kind      `json:"mux_kind"`
	MuxGroupName string    `json:"mux_group_name"`
	AnchorID     string    `json:"anchor_id,omitempty"`
	WorkspaceIDs []string  `json:"workspace_ids"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// GroupLedger persists topic-to-sidebar-group mappings in .watcher/mux_groups.json.
type GroupLedger struct {
	Groups map[string]*TopicGroupEntry `json:"groups"`
}

func ledgerPath(rootDir string) string {
	return filepath.Join(rootDir, ".watcher", "mux_groups.json")
}

// LoadLedger reads .watcher/mux_groups.json.
func LoadLedger(rootDir string) *GroupLedger {
	ledger := &GroupLedger{Groups: make(map[string]*TopicGroupEntry)}
	data, err := os.ReadFile(ledgerPath(rootDir))
	if err == nil && len(data) > 0 {
		_ = json.Unmarshal(data, ledger)
		if ledger.Groups == nil {
			ledger.Groups = make(map[string]*TopicGroupEntry)
		}
	}
	return ledger
}

// SaveLedger writes .watcher/mux_groups.json atomically.
func SaveLedger(rootDir string, ledger *GroupLedger) error {
	path := ledgerPath(rootDir)
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	data, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		return err
	}
	payload := append(data, '\n')
	tmpPath := fmt.Sprintf("%s.%d.%d.tmp", path, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(tmpPath, payload, 0644); err != nil {
		return err
	}
	var renameErr error
	for attempt := 0; attempt < 6; attempt++ {
		if renameErr = os.Rename(tmpPath, path); renameErr == nil {
			return nil
		}
		time.Sleep(15 * time.Millisecond)
	}
	_ = os.Remove(tmpPath)
	return renameErr
}

func resolveWatcherCLI(r CommandRunner) string {
	if _, isOS := r.(osCommandRunner); isOS {
		if _, err := exec.LookPath("watcher"); err != nil {
			if exe, exeErr := os.Executable(); exeErr == nil && exe != "" &&
				!strings.Contains(exe, ".test") && !strings.Contains(exe, "go-build") {
				if strings.ContainsAny(exe, " \t") {
					if runtime.GOOS == "windows" {
						return fmt.Sprintf("& '%s'", strings.ReplaceAll(exe, "'", "''"))
					}
					return fmt.Sprintf("%q", exe)
				}
				return exe
			}
		}
	}
	return "watcher"
}

func resolveWMUXBinary(r CommandRunner) (string, bool) {
	if p, err := r.LookPath("wmux"); err == nil && p != "" {
		return p, true
	}
	if runtime.GOOS == "windows" {
		localAppData := r.Getenv("LOCALAPPDATA")
		if localAppData != "" {
			candidate := filepath.Join(localAppData, "wmux", "bin", "wmux.cmd")
			if _, err := os.Stat(candidate); err == nil {
				return candidate, true
			}
		}
	}
	return "wmux", false
}

func resolveHerdrBinary(r CommandRunner) (string, bool, bool) {
	if p := strings.TrimSpace(r.Getenv("HERDR_BIN_PATH")); p != "" {
		return p, true, true
	}
	if p, err := r.LookPath("herdr"); err == nil && p != "" {
		return p, true, true
	}
	if p, err := r.LookPath("hc"); err == nil && p != "" {
		return p, false, true
	}
	return "herdr", false, false
}

// Detect identifies whether the current terminal is running inside an active
// cmux, wmux, herdr, or tmux session (or explicitly opts in via WATCHER_MUX).
// Plain external terminals with no mux env vars return KindNone so Watcher stays
// in the terminal where the user started instead of hijacking into another app.
func Detect(r CommandRunner) Kind {
	if r == nil {
		r = DefaultRunner
	}
	switch strings.ToLower(strings.TrimSpace(r.Getenv("WATCHER_MUX"))) {
	case "cmux":
		return KindCMUX
	case "wmux":
		return KindWMUX
	case "herdr", "hc":
		return KindHerdr
	case "tmux":
		return KindTMUX
	}

	if strings.TrimSpace(r.Getenv("TMUX")) != "" {
		return KindTMUX
	}
	if r.Getenv("CMUX_WORKSPACE_ID") != "" || r.Getenv("CMUX_SOCKET") != "" || r.Getenv("CMUX_TUI_SOCKET") != "" {
		return KindCMUX
	}
	if r.Getenv("WMUX_WORKSPACE_ID") != "" || r.Getenv("WMUX_SURFACE_ID") != "" || r.Getenv("WMUX_PTY_ID") != "" || r.Getenv("WMUX_PANE_ID") != "" || r.Getenv("WMUX_SOCKET") != "" || r.Getenv("WMUX_REMOTE") != "" {
		return KindWMUX
	}
	if r.Getenv("HERDR_ENV") != "" || r.Getenv("HERDR_WORKSPACE_ID") != "" || r.Getenv("HERDR_TAB_ID") != "" || r.Getenv("HERDR_PANE_ID") != "" || r.Getenv("HERDR_SOCKET_PATH") != "" || r.Getenv("HERDR_BIN_PATH") != "" || r.Getenv("HC_TERMINAL_ID") != "" || r.Getenv("HERDR_SESSION") != "" || r.Getenv("HERDR_SOCKET") != "" {
		return KindHerdr
	}
	return KindNone
}

// ShouldRedirectToTopicGroup returns true when a session launched from the current window/pane
// should be redirected into the topic's dedicated sidebar group in wmux or cmux:
//   - If no sidebar workspace named after the topic group exists yet in wmux, it redirects so wmux
//     creates a workspace whose sidebar name reflects the topic.
//   - If a sidebar workspace for the topic group is already open in wmux/cmux and the user starts
//     a session from any other window/workspace, it redirects so the new session opens as a tab/surface
//     inside the already-opened topic group in the sidebar.
func ShouldRedirectToTopicGroup(rootDir string, t *topic.Topic, r CommandRunner, inGroupedTab bool) bool {
	if inGroupedTab || t == nil {
		return false
	}
	if r == nil {
		r = DefaultRunner
	}

	kind := Detect(r)
	groupID := t.GroupID()

	switch kind {
	case KindWMUX:
		wmuxBin, ok := resolveWMUXBinary(r)
		if !ok {
			return false
		}
		out, err := r.Run(wmuxBin, "list-workspaces", "--json")
		if err != nil || len(out) == 0 {
			// wmux app is not currently running
			return false
		}
		var list []wmuxWorkspaceItem
		if json.Unmarshal(out, &list) != nil {
			return false
		}
		var topicWS *wmuxWorkspaceItem
		for i := range list {
			if strings.EqualFold(list[i].Name, groupID) {
				topicWS = &list[i]
				break
			}
		}
		currWS := strings.TrimSpace(r.Getenv("WMUX_WORKSPACE_ID"))
		if topicWS == nil {
			// No workspace named after this topic exists yet in wmux sidebar -> create topic-named workspace!
			return true
		}
		if currWS != topicWS.ID {
			// Session was started from another window/workspace -> route into the already-opened topic workspace!
			return true
		}
		return false

	case KindCMUX:
		rawEnvWS := strings.TrimSpace(r.Getenv("CMUX_WORKSPACE_ID"))
		if rawEnvWS == "" {
			// Launched from an external shell (e.g. ttyd/Terminal.app) outside cmux:
			// redirect into cmux whenever the cmux socket is reachable so every session
			// opens inside its topic's sidebar group.
			return cmuxIsReachable(r)
		}
		currWS := resolveCMUXWorkspaceRef(r, rawEnvWS)
		existingGrp := findCMUXTopicGroup(r, groupID)
		ledger := LoadLedger(rootDir)
		entry := ledger.Groups[groupID]
		if existingGrp != nil || (entry != nil && len(entry.WorkspaceIDs) > 0) {
			inGroup := (entry != nil && (contains(entry.WorkspaceIDs, currWS) || contains(entry.WorkspaceIDs, rawEnvWS))) ||
				(existingGrp != nil && (existingGrp.AnchorWorkspaceRef == currWS || contains(existingGrp.MemberWorkspaceRefs, currWS)))
			return !inGroup
		}
		// Topic group doesn't exist yet: if currWS already belongs to another topic group, redirect.
		if grpOut, err := r.Run("cmux", "workspace-group", "list", "--json"); err == nil && len(grpOut) > 0 {
			for _, g := range parseCMUXGroups(grpOut) {
				if (g.AnchorWorkspaceRef == currWS || contains(g.MemberWorkspaceRefs, currWS)) && !strings.EqualFold(g.Name, groupID) {
					return true
				}
			}
		}
		for gID, e := range ledger.Groups {
			if gID == groupID || e == nil {
				continue
			}
			if contains(e.WorkspaceIDs, currWS) || contains(e.WorkspaceIDs, rawEnvWS) {
				return true
			}
		}
		return false

	case KindHerdr:
		herdrBin, isFullHerdr, ok := resolveHerdrBinary(r)
		if !ok {
			return false
		}
		if isFullHerdr {
			out, err := r.Run(herdrBin, "workspace", "list")
			if err != nil || len(out) == 0 {
				return false
			}
			list := parseHerdrWorkspaces(out)
			var topicWS *herdrWorkspaceItem
			for i := range list {
				if strings.EqualFold(list[i].Label, groupID) {
					topicWS = &list[i]
					break
				}
			}
			currWS := strings.TrimSpace(r.Getenv("HERDR_WORKSPACE_ID"))
			if topicWS != nil {
				return currWS != topicWS.ID
			}
			if currWS == "" {
				return true
			}
			ledger := LoadLedger(rootDir)
			var currItem *herdrWorkspaceItem
			for i := range list {
				if list[i].ID == currWS {
					currItem = &list[i]
					break
				}
			}
			if currItem != nil && currItem.TabCount > 1 {
				return true
			}
			for gID, entry := range ledger.Groups {
				if gID == groupID || entry == nil {
					continue
				}
				if entry.AnchorID == currWS || contains(entry.WorkspaceIDs, currWS) || (currItem != nil && strings.EqualFold(currItem.Label, gID)) {
					return true
				}
			}
			return false
		}
		currTerm := strings.TrimSpace(r.Getenv("HC_TERMINAL_ID"))
		ledger := LoadLedger(rootDir)
		if entry, exists := ledger.Groups[groupID]; exists && len(entry.WorkspaceIDs) > 0 {
			if currTerm != "" && contains(entry.WorkspaceIDs, currTerm) {
				return false
			}
			return true
		}
		return false

	case KindTMUX:
		currSess := currentTMUXSessionName(r)
		if currSess != "" && strings.EqualFold(currSess, groupID) {
			return false
		}
		if _, err := r.Run("tmux", "has-session", "-t", "="+groupID); err == nil {
			// A tmux session for this topic group is already open in another terminal tab!
			// Redirect this new session into that existing tmux topic session (just like wmux/cmux)!
			return true
		}
		return false
	}

	return false
}

// SyncCurrentTabToTopicGroup binds the current multiplexer tab/workspace into the topic's sidebar group.
// Subtopics are automatically grouped under their parent topic's sidebar group.
func SyncCurrentTabToTopicGroup(rootDir string, t *topic.Topic, agent string, r CommandRunner) (*TopicGroupEntry, error) {
	if r == nil {
		r = DefaultRunner
	}
	if t == nil {
		return nil, fmt.Errorf("topic is nil")
	}

	kind := Detect(r)
	groupID := t.GroupID()
	ledger := LoadLedger(rootDir)

	entry, exists := ledger.Groups[groupID]
	if !exists {
		entry = &TopicGroupEntry{
			GroupID:      groupID,
			MuxKind:      kind,
			MuxGroupName: groupID,
			WorkspaceIDs: []string{},
		}
		ledger.Groups[groupID] = entry
	}
	prevKind := entry.MuxKind
	entry.MuxKind = kind
	entry.UpdatedAt = time.Now().UTC()

	switch kind {
	case KindCMUX:
		rawEnvWS := strings.TrimSpace(r.Getenv("CMUX_WORKSPACE_ID"))
		wsID := resolveCMUXWorkspaceRef(r, rawEnvWS)
		tabTitle := t.SidebarTabTitle(agent)
		if wsID != "" {
			_, _ = r.Run("cmux", "rename-workspace", "--workspace", wsID, tabTitle)
			existingGrp := findCMUXTopicGroup(r, groupID)
			if existingGrp == nil && len(entry.WorkspaceIDs) == 0 {
				// 1st session for this topic group: create/initialize the collapsible sidebar workspace-group
				grpOut, _ := r.Run("cmux", "workspace-group", "create", "--name", groupID, "--from", wsID, "--idempotency-key", "watcher:"+groupID, "--json")
				if grpRef := parseCMUXGroupRef(grpOut); grpRef != "" {
					entry.AnchorID = grpRef
				} else {
					entry.AnchorID = wsID
				}
			} else {
				// 2nd+ session for this topic (or subtopic): attach/group under existing topic workspace-group!
				alreadyInGrp := existingGrp != nil && (existingGrp.AnchorWorkspaceRef == wsID || contains(existingGrp.MemberWorkspaceRefs, wsID))
				if !alreadyInGrp {
					targetGrp := groupID
					if existingGrp != nil && existingGrp.EffectiveRef() != "" {
						targetGrp = existingGrp.EffectiveRef()
					}
					if _, err := r.Run("cmux", "workspace-group", "add", "--group", targetGrp, "--workspace", wsID); err != nil {
						fromArg := strings.Join(append(entry.WorkspaceIDs, wsID), ",")
						_, _ = r.Run("cmux", "workspace-group", "create", "--name", groupID, "--from", fromArg, "--idempotency-key", "watcher:"+groupID, "--json")
					}
				}
				if existingGrp != nil && existingGrp.EffectiveRef() != "" {
					entry.AnchorID = existingGrp.EffectiveRef()
				}
			}
			if !contains(entry.WorkspaceIDs, wsID) {
				entry.WorkspaceIDs = append(entry.WorkspaceIDs, wsID)
			}
		}

	case KindWMUX:
		wmuxBin, _ := resolveWMUXBinary(r)
		currWS := strings.TrimSpace(r.Getenv("WMUX_WORKSPACE_ID"))
		ptyID := firstNonEmpty(r.Getenv("WMUX_PTY_ID"), r.Getenv("WMUX_PANE_ID"))
		topicWS, _ := findWMUXWorkspace(r, wmuxBin, groupID, currWS)
		reconcileWMUXEntry(entry, prevKind, topicWS)

		if topicWS != nil && (currWS == "" || currWS == topicWS.ID || (ptyID != "" && contains(topicWS.PtyIDs, ptyID))) {
			if ptyID == "" {
				ptyID = topicWS.ActivePtyID
			}
			recID := firstNonEmpty(ptyID, topicWS.ID)
			if recID != "" && !contains(entry.WorkspaceIDs, recID) {
				entry.WorkspaceIDs = append(entry.WorkspaceIDs, recID)
			}
		}

		statusText := t.SidebarTabTitle(agent)
		if len(entry.WorkspaceIDs) > 1 {
			statusText = fmt.Sprintf("%s (%d sessions)", statusText, len(entry.WorkspaceIDs))
		}
		if ptyID != "" {
			_, _ = r.Run(wmuxBin, "set-status", statusText, "--pane", ptyID)
		} else {
			_, _ = r.Run(wmuxBin, "set-status", statusText)
		}

	case KindTMUX:
		winID := strings.TrimSpace(r.Getenv("TMUX_PANE"))
		tabTitle := t.SidebarTabTitle(agent)
		renameArgs := []string{"rename-window"}
		if winID != "" {
			renameArgs = append(renameArgs, "-t", winID)
		}
		renameArgs = append(renameArgs, tabTitle)
		_, _ = r.Run("tmux", renameArgs...)
		_, _ = r.Run("tmux", "set-window-option", "@watcher_group", groupID)

		syncTMUXTopicSession(r, groupID, winID, entry)

		if winID != "" && !contains(entry.WorkspaceIDs, winID) {
			entry.WorkspaceIDs = append(entry.WorkspaceIDs, winID)
		}

	case KindHerdr:
		herdrBin, isFullHerdr, _ := resolveHerdrBinary(r)
		if isFullHerdr {
			currWS := strings.TrimSpace(r.Getenv("HERDR_WORKSPACE_ID"))
			currTab := strings.TrimSpace(r.Getenv("HERDR_TAB_ID"))
			currPane := strings.TrimSpace(r.Getenv("HERDR_PANE_ID"))
			tabTitle := t.SidebarTabTitle(agent)
			if currWS != "" {
				_, _ = r.Run(herdrBin, "workspace", "rename", currWS, groupID)
				entry.AnchorID = currWS
			}
			if currTab != "" {
				_, _ = r.Run(herdrBin, "tab", "rename", currTab, tabTitle)
			}
			if currPane != "" {
				_, _ = r.Run(herdrBin, "pane", "rename", currPane, tabTitle)
			}
			recID := currPane
			if recID == "" {
				recID = currTab
			}
			if recID == "" {
				recID = currWS
			}
			if recID != "" && !contains(entry.WorkspaceIDs, recID) {
				entry.WorkspaceIDs = append(entry.WorkspaceIDs, recID)
			}
			break
		}
		termID := strings.TrimSpace(r.Getenv("HC_TERMINAL_ID"))
		if termID == "" {
			termID = fmt.Sprintf("%s/%s-%s", groupID, t.ID, agent)
		}
		if len(entry.WorkspaceIDs) == 0 {
			entry.AnchorID = termID
		}
		if !contains(entry.WorkspaceIDs, termID) {
			entry.WorkspaceIDs = append(entry.WorkspaceIDs, termID)
		}
	}

	_ = SaveLedger(rootDir, ledger)
	return entry, nil
}

// SpawnGroupedTab opens a new terminal workspace/tab inside the topic's sidebar group
// (grouping subtopics under their parent topic group) without closing the current TUI or shell.
func SpawnGroupedTab(rootDir string, t *topic.Topic, agent string, r CommandRunner, extraArgs ...string) (Kind, error) {
	if r == nil {
		r = DefaultRunner
	}
	if t == nil {
		return KindNone, fmt.Errorf("topic is nil")
	}

	kind := Detect(r)
	if kind == KindNone {
		return KindNone, fmt.Errorf("no supported multiplexer (cmux, wmux, tmux) detected")
	}

	groupID := t.GroupID()
	ledger := LoadLedger(rootDir)
	entry, exists := ledger.Groups[groupID]
	if !exists {
		entry = &TopicGroupEntry{
			GroupID:      groupID,
			MuxKind:      kind,
			MuxGroupName: groupID,
			WorkspaceIDs: []string{},
		}
		ledger.Groups[groupID] = entry
	}
	prevKind := entry.MuxKind
	entry.MuxKind = kind
	entry.UpdatedAt = time.Now().UTC()

	watcherBin := resolveWatcherCLI(r)
	watcherCmd := fmt.Sprintf("%s launch %s --topic %s --root \"%s\" --in-grouped-tab", watcherBin, agent, t.ID, strings.ReplaceAll(rootDir, "\"", "\\\""))
	if len(extraArgs) > 0 {
		watcherCmd += " " + strings.Join(extraArgs, " ")
	}

	switch kind {
	case KindCMUX:
		tabTitle := t.SidebarTabTitle(agent)
		existingGrp := findCMUXTopicGroup(r, groupID)

		// Create the workspace first with its real title, cwd, and command
		out, err := r.Run("cmux", "new-workspace", "--name", tabTitle, "--cwd", rootDir, "--command", watcherCmd, "--json")
		if err != nil {
			return kind, fmt.Errorf("cmux new-workspace failed: %v (%s)", err, strings.TrimSpace(string(out)))
		}

		newWSID := resolveCMUXWorkspaceRef(r, parseCMUXWorkspaceID(out))
		if newWSID == "" {
			if wsListOut, listErr := r.Run("cmux", "list-workspaces", "--json"); listErr == nil && len(wsListOut) > 0 {
				for _, w := range parseCMUXWorkspaces(wsListOut) {
					ref := w.EffectiveRef()
					if ref != "" && strings.EqualFold(w.EffectiveLabel(), tabTitle) && !contains(entry.WorkspaceIDs, ref) {
						newWSID = ref
						break
					}
				}
			}
		}

		if existingGrp == nil {
			// 1st session for this topic group: create group anchored on the new workspace (no generated empty anchor)
			var grpOut []byte
			if newWSID != "" {
				grpOut, _ = r.Run("cmux", "workspace-group", "create", "--name", groupID, "--from", newWSID, "--idempotency-key", "watcher:"+groupID, "--json")
			} else {
				grpOut, _ = r.Run("cmux", "workspace-group", "create", "--name", groupID, "--cwd", rootDir, "--idempotency-key", "watcher:"+groupID, "--json")
			}
			if grpRef := parseCMUXGroupRef(grpOut); grpRef != "" {
				entry.AnchorID = grpRef
			} else if newWSID != "" {
				entry.AnchorID = newWSID
			}
		} else {
			// 2nd+ session in same topic or subtopic: nest inside existing workspace_group:<id>
			targetGrp := existingGrp.EffectiveRef()
			if targetGrp == "" {
				targetGrp = groupID
			}
			entry.AnchorID = targetGrp
			if newWSID != "" {
				if _, addErr := r.Run("cmux", "workspace-group", "add", "--group", targetGrp, "--workspace", newWSID); addErr != nil {
					fromArg := strings.Join(append(entry.WorkspaceIDs, newWSID), ",")
					_, _ = r.Run("cmux", "workspace-group", "create", "--name", groupID, "--from", fromArg, "--idempotency-key", "watcher:"+groupID, "--json")
				}
			}
		}

		if newWSID != "" {
			_, _ = r.Run("cmux", "select-workspace", "--workspace", newWSID)
			if !contains(entry.WorkspaceIDs, newWSID) {
				entry.WorkspaceIDs = append(entry.WorkspaceIDs, newWSID)
			}
		} else {
			entry.WorkspaceIDs = append(entry.WorkspaceIDs, fmt.Sprintf("%s-%d", t.ID, len(entry.WorkspaceIDs)+1))
		}
		if _, isOS := r.(osCommandRunner); isOS && runtime.GOOS == "darwin" {
			_ = exec.Command("osascript", "-e", "tell application \"cmux\" to activate").Run()
		}

	case KindWMUX:
		wmuxBin, _ := resolveWMUXBinary(r)
		// Reconcile stale ledger entries against live wmux workspaces/PTYs before spawning.
		liveWS, _ := findWMUXWorkspace(r, wmuxBin, groupID, "")
		reconcileWMUXEntry(entry, prevKind, liveWS)

		// In wmux, each sidebar Workspace represents the Topic Group (e.g. "core-architecture").
		// 1st session creates the Topic Workspace named <groupID>;
		// 2nd+ session (from any window, or for any subtopic) opens a new Surface (tab) inside that existing Topic Workspace!
		wsID, targetPty, _, err := spawnInWMUXTopicWorkspace(r, wmuxBin, groupID)
		if err != nil {
			return kind, err
		}
		entry.AnchorID = wsID

		if targetPty != "" && !contains(entry.WorkspaceIDs, targetPty) {
			entry.WorkspaceIDs = append(entry.WorkspaceIDs, targetPty)
		} else if targetPty == "" {
			entry.WorkspaceIDs = append(entry.WorkspaceIDs, fmt.Sprintf("%s-%d", t.ID, len(entry.WorkspaceIDs)+1))
		}

		statusLabel := t.SidebarTabTitle(agent)
		if len(entry.WorkspaceIDs) > 1 {
			statusLabel = fmt.Sprintf("%s (%d sessions)", statusLabel, len(entry.WorkspaceIDs))
		}
		if targetPty != "" {
			if _, isOS := r.(osCommandRunner); isOS {
				// Allow newly spawned ConPTY shell in wmux to initialize before sending input
				time.Sleep(500 * time.Millisecond)
			}
			_, _ = r.Run(wmuxBin, "set-status", statusLabel, "--pane", targetPty)
			shellCmd := fmt.Sprintf("cd '%s'; %s", strings.ReplaceAll(rootDir, "'", "''"), watcherCmd)
			_, _ = r.Run(wmuxBin, "send", shellCmd, "--submit", "--to", targetPty)
		} else {
			_, _ = r.Run(wmuxBin, "set-status", statusLabel)
		}
		if _, isOS := r.(osCommandRunner); isOS && runtime.GOOS == "windows" {
			bringAppWindowToFront(r, "wmux", groupID)
		}

	case KindTMUX:
		currSess := currentTMUXSessionName(r)
		tabTitle := t.SidebarTabTitle(agent)
		args := []string{"new-window", "-P", "-F", "#{pane_id}", "-n", tabTitle, "-c", rootDir}
		if _, err := r.Run("tmux", "has-session", "-t", "="+groupID); err == nil {
			args = append(args, "-t", "="+groupID+":")
		} else if entry.AnchorID != "" {
			args = append(args, "-a", "-t", entry.AnchorID)
		}
		args = append(args, watcherCmd)
		out, err := r.Run("tmux", args...)
		if err != nil {
			// Fallback if anchor pane/session no longer exists in tmux
			fallbackArgs := []string{"new-window", "-P", "-F", "#{pane_id}", "-n", tabTitle, "-c", rootDir, watcherCmd}
			if out2, err2 := r.Run("tmux", fallbackArgs...); err2 != nil {
				return kind, fmt.Errorf("tmux new-window failed: %v (%s)", err, strings.TrimSpace(string(out)))
			} else {
				out = out2
			}
		}
		newPaneID := strings.TrimSpace(string(out))
		if entry.AnchorID == "" && newPaneID != "" {
			entry.AnchorID = newPaneID
		}
		if newPaneID != "" && !contains(entry.WorkspaceIDs, newPaneID) {
			entry.WorkspaceIDs = append(entry.WorkspaceIDs, newPaneID)
		} else if newPaneID == "" {
			entry.WorkspaceIDs = append(entry.WorkspaceIDs, fmt.Sprintf("%s-%d", t.ID, len(entry.WorkspaceIDs)+1))
		}
		_ = SaveLedger(rootDir, ledger)
		focusAndCleanupTMUXSession(r, currSess, groupID, newPaneID)

	case KindHerdr:
		herdrBin, isFullHerdr, _ := resolveHerdrBinary(r)
		if isFullHerdr {
			tabTitle := t.SidebarTabTitle(agent)
			wsListOut, _ := r.Run(herdrBin, "workspace", "list")
			list := parseHerdrWorkspaces(wsListOut)
			var existingWS *herdrWorkspaceItem
			for i := range list {
				if strings.EqualFold(list[i].Label, groupID) {
					existingWS = &list[i]
					break
				}
			}

			if existingWS != nil {
				_, _ = r.Run(herdrBin, "workspace", "focus", existingWS.ID)
				tabOut, tabErr := r.Run(herdrBin, "tab", "create", "--workspace", existingWS.ID, "--cwd", rootDir, "--label", tabTitle, "--focus")
				if tabErr != nil {
					return kind, fmt.Errorf("herdr tab create failed: %v (%s)", tabErr, strings.TrimSpace(string(tabOut)))
				}
				_, newTabID, newPaneID := parseHerdrCreatedTarget(tabOut)
				if newTabID != "" {
					_, _ = r.Run(herdrBin, "tab", "focus", newTabID)
				}
				if newPaneID != "" {
					if _, isOS := r.(osCommandRunner); isOS {
						time.Sleep(150 * time.Millisecond)
					}
					_, _ = r.Run(herdrBin, "pane", "rename", newPaneID, tabTitle)
					_, _ = r.Run(herdrBin, "pane", "run", newPaneID, watcherCmd)
				}
				entry.AnchorID = existingWS.ID
				recID := newPaneID
				if recID == "" {
					recID = newTabID
				}
				if recID == "" {
					recID = fmt.Sprintf("%s-%d", t.ID, len(entry.WorkspaceIDs)+1)
				}
				if !contains(entry.WorkspaceIDs, recID) {
					entry.WorkspaceIDs = append(entry.WorkspaceIDs, recID)
				}
			} else {
				wsOut, wsErr := r.Run(herdrBin, "workspace", "create", "--cwd", rootDir, "--label", groupID, "--focus")
				if wsErr != nil {
					return kind, fmt.Errorf("herdr workspace create failed: %v (%s)", wsErr, strings.TrimSpace(string(wsOut)))
				}
				newWSID, newTabID, newPaneID := parseHerdrCreatedTarget(wsOut)
				if newWSID == "" {
					newWSID = groupID
				}
				entry.AnchorID = newWSID
				if newTabID != "" {
					_, _ = r.Run(herdrBin, "tab", "rename", newTabID, tabTitle)
				}
				if newPaneID != "" {
					if _, isOS := r.(osCommandRunner); isOS {
						time.Sleep(150 * time.Millisecond)
					}
					_, _ = r.Run(herdrBin, "pane", "rename", newPaneID, tabTitle)
					_, _ = r.Run(herdrBin, "pane", "run", newPaneID, watcherCmd)
				}
				recID := newPaneID
				if recID == "" {
					recID = newTabID
				}
				if recID == "" {
					recID = newWSID
				}
				if !contains(entry.WorkspaceIDs, recID) {
					entry.WorkspaceIDs = append(entry.WorkspaceIDs, recID)
				}
				cleanupTransientHerdrWorkspace(r, herdrBin, newWSID, ledger, list)
			}
			if strings.TrimSpace(r.Getenv("HERDR_WORKSPACE_ID")) == "" {
				_ = os.WriteFile("/tmp/watcher-herdr-redirected", []byte(groupID), 0644)
			}
			break
		}

		seq := len(entry.WorkspaceIDs) + 1
		termName := fmt.Sprintf("%s/%s•%s", groupID, t.ID, agent)
		if t.ParentTopic != "" {
			termName = fmt.Sprintf("%s/↳%s•%s", groupID, t.ID, agent)
		}
		if seq > 1 {
			termName = fmt.Sprintf("%s-%d", termName, seq)
		}
		shellCmd := fmt.Sprintf("cd '%s' && %s", strings.ReplaceAll(rootDir, "'", "'\\''"), watcherCmd)
		if out, err := r.Run(herdrBin, "run", "--bg", "--name", termName, "sh", "-c", shellCmd); err != nil {
			return kind, fmt.Errorf("herdr (%s) run failed: %v (%s)", herdrBin, err, strings.TrimSpace(string(out)))
		}
		entry.WorkspaceIDs = append(entry.WorkspaceIDs, termName)
	}

	_ = SaveLedger(rootDir, ledger)
	return kind, nil
}

type wmuxWorkspaceItem struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	ActivePtyID string   `json:"activePtyId"`
	PtyIDs      []string `json:"ptyIds"`
}

func currentTMUXSessionName(r CommandRunner) string {
	winID := strings.TrimSpace(r.Getenv("TMUX_PANE"))
	if winID != "" {
		if out, err := r.Run("tmux", "display-message", "-p", "-t", winID, "#{session_name}"); err == nil {
			if s := strings.TrimSpace(string(out)); s != "" {
				return s
			}
		}
	}
	if out, err := r.Run("tmux", "display-message", "-p", "#{session_name}"); err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

// syncTMUXTopicSession ensures each Topic Group has its own dedicated tmux session named <groupID>.
func syncTMUXTopicSession(r CommandRunner, groupID, winID string, entry *TopicGroupEntry) {
	if groupID == "" {
		return
	}
	currSess := currentTMUXSessionName(r)
	if currSess != "" && !strings.EqualFold(currSess, groupID) {
		if _, err := r.Run("tmux", "has-session", "-t", "="+groupID); err != nil {
			// Only rename currSess if it is a single-window session (so pressing Ctrl+b c inside an
			// existing multi-window session never renames the other topic's session).
			winCount := 1
			if out, err := r.Run("tmux", "list-windows", "-t", currSess); err == nil {
				lines := strings.Split(strings.TrimSpace(string(out)), "\n")
				if len(lines) > 0 && lines[0] != "" {
					winCount = len(lines)
				}
			}
			if winCount <= 1 {
				_, _ = r.Run("tmux", "rename-session", "-t", currSess, groupID)
			}
		}
	}
	_, _ = r.Run("tmux", "set-option", "-t", groupID, "@watcher_group", groupID)
	if entry.AnchorID == "" && winID != "" {
		entry.AnchorID = winID
	}
}

func isDefaultNumericSessionName(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func focusAndCleanupTMUXSession(r CommandRunner, currSess, targetGroupID, newPaneID string) {
	// 1. Focus the newly spawned window inside the existing target topic session (Tab 1)
	if newPaneID != "" {
		_, _ = r.Run("tmux", "select-window", "-t", newPaneID)
	}
	if currSess == "" || strings.EqualFold(currSess, targetGroupID) {
		return
	}
	// 2. Record the redirected target group so the outer terminal wrapper can shift focus
	//    to the tab running <targetGroupID>, then close this temporary launchpad tmux session
	//    so this tab quits watcher cleanly back to the shell!
	_ = os.WriteFile("/tmp/watcher-tmux-redirected", []byte(targetGroupID), 0644)

	if _, isOS := r.(osCommandRunner); isOS && runtime.GOOS == "linux" {
		if _, err := r.LookPath("wmctrl"); err == nil {
			_, _ = r.Run("wmctrl", "-a", targetGroupID)
		}
	}
}

func findWMUXWorkspace(r CommandRunner, wmuxBin, groupID, currWS string) (topicWS *wmuxWorkspaceItem, currWSItem *wmuxWorkspaceItem) {
	out, err := r.Run(wmuxBin, "list-workspaces", "--json")
	if err != nil || len(out) == 0 {
		return nil, nil
	}
	var list []wmuxWorkspaceItem
	if json.Unmarshal(out, &list) != nil {
		return nil, nil
	}
	for i := range list {
		if topicWS == nil && groupID != "" && strings.EqualFold(list[i].Name, groupID) {
			item := list[i]
			topicWS = &item
		}
		if currWSItem == nil && currWS != "" && list[i].ID == currWS {
			item := list[i]
			currWSItem = &item
		}
	}
	return topicWS, currWSItem
}

func reconcileWMUXEntry(entry *TopicGroupEntry, prevKind Kind, liveWS *wmuxWorkspaceItem) {
	if entry == nil {
		return
	}
	if prevKind != "" && prevKind != KindWMUX {
		entry.AnchorID = ""
		entry.WorkspaceIDs = nil
	}
	if liveWS == nil {
		entry.AnchorID = ""
		entry.WorkspaceIDs = nil
		return
	}
	if entry.AnchorID != "" && entry.AnchorID != liveWS.ID {
		entry.WorkspaceIDs = nil
	}
	entry.AnchorID = liveWS.ID
	if len(liveWS.PtyIDs) > 0 {
		live := make([]string, 0, len(entry.WorkspaceIDs))
		for _, id := range entry.WorkspaceIDs {
			if contains(liveWS.PtyIDs, id) {
				live = append(live, id)
			}
		}
		entry.WorkspaceIDs = live
	}
}

func findOrCreateWMUXTopicWorkspace(r CommandRunner, wmuxBin, groupID string, createIfMissing bool) (wsID, activePty string) {
	out, err := r.Run(wmuxBin, "list-workspaces", "--json")
	if err == nil && len(out) > 0 {
		var list []wmuxWorkspaceItem
		if json.Unmarshal(out, &list) == nil {
			for _, item := range list {
				if strings.EqualFold(item.Name, groupID) {
					return item.ID, item.ActivePtyID
				}
			}
		}
	}
	if !createIfMissing {
		return "", ""
	}
	createOut, err := r.Run(wmuxBin, "new-workspace", "--name", groupID, "--json")
	if err == nil && len(createOut) > 0 {
		var created struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(createOut, &created) == nil && created.ID != "" {
			wsID = created.ID
		}
	}
	// Re-fetch workspace to get its initial activePtyId
	if out2, err2 := r.Run(wmuxBin, "list-workspaces", "--json"); err2 == nil && len(out2) > 0 {
		var list []wmuxWorkspaceItem
		if json.Unmarshal(out2, &list) == nil {
			for _, item := range list {
				if item.ID == wsID || strings.EqualFold(item.Name, groupID) {
					return item.ID, item.ActivePtyID
				}
			}
		}
	}
	return wsID, ""
}

func spawnInWMUXTopicWorkspace(r CommandRunner, wmuxBin, groupID string) (wsID, ptyID string, existed bool, err error) {
	existingWS, _ := findOrCreateWMUXTopicWorkspace(r, wmuxBin, groupID, false)
	if existingWS != "" {
		// Topic group workspace already exists in wmux sidebar!
		// Focus it and open a new surface (tab) inside that topic group workspace.
		_, _ = r.Run(wmuxBin, "focus-workspace", existingWS)
		surfOut, surfErr := r.Run(wmuxBin, "new-surface", "--json")
		if surfErr != nil {
			return existingWS, "", true, fmt.Errorf("wmux new-surface failed: %v (%s)", surfErr, strings.TrimSpace(string(surfOut)))
		}
		var surf struct {
			ID    string `json:"id"`
			PtyID string `json:"ptyId"`
		}
		_ = json.Unmarshal(surfOut, &surf)
		if surf.ID != "" {
			_, _ = r.Run(wmuxBin, "focus-surface", surf.ID)
		}
		return existingWS, surf.PtyID, true, nil
	}

	// First session for this topic group: create the sidebar workspace named after the root topic
	newWS, initialPty := findOrCreateWMUXTopicWorkspace(r, wmuxBin, groupID, true)
	if newWS == "" {
		return "", "", false, fmt.Errorf("wmux could not create workspace '%s' (ensure wmux app is running)", groupID)
	}
	_, _ = r.Run(wmuxBin, "focus-workspace", newWS)
	return newWS, initialPty, false, nil
}

// bringAppWindowToFront brings the target Windows GUI application window (e.g. wmux)
// to the OS foreground across separate windows using Win32 AttachThreadInput + SetForegroundWindow.
func bringAppWindowToFront(r CommandRunner, procPattern, titleHint string) {
	safeProc := strings.ReplaceAll(procPattern, "'", "''")
	safeTitle := strings.ReplaceAll(titleHint, "'", "''")
	psScript := fmt.Sprintf(`
if (-not ([System.Management.Automation.PSTypeName]'WatcherWin32').Type) {
  Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public class WatcherWin32 {
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);
  [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr hWnd);
  [DllImport("user32.dll")] public static extern bool BringWindowToTop(IntPtr hWnd);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hWnd);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr hWnd, out uint lpdwProcessId);
  [DllImport("user32.dll")] public static extern bool AttachThreadInput(uint idAttach, uint idAttachTo, bool fAttach);
  [DllImport("user32.dll")] public static extern void keybd_event(byte bVk, byte bScan, uint dwFlags, UIntPtr dwExtraInfo);
  public static void ForceForeground(IntPtr h) {
    if (h == IntPtr.Zero) return;
    if (IsIconic(h)) ShowWindow(h, 9);
    IntPtr fg = GetForegroundWindow();
    uint d; uint t1 = fg != IntPtr.Zero ? GetWindowThreadProcessId(fg, out d) : 0;
    uint t2 = GetWindowThreadProcessId(h, out d);
    bool att = (t1 != 0 && t2 != 0 && t1 != t2) && AttachThreadInput(t1, t2, true);
    try { keybd_event(0x12,0,0,UIntPtr.Zero); keybd_event(0x12,0,2,UIntPtr.Zero); BringWindowToTop(h); SetForegroundWindow(h); }
    finally { if (att) AttachThreadInput(t1, t2, false); }
  }
}
'@
}
$procs = Get-Process -Name '%s*' -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 }
$target = $procs | Where-Object { '%s' -ne '' -and $_.MainWindowTitle -match [regex]::Escape('%s') } | Select-Object -First 1
if (-not $target) { $target = $procs | Select-Object -First 1 }
if ($target) { [WatcherWin32]::ForceForeground($target.MainWindowHandle) }
`, safeProc, safeTitle, safeTitle)
	_, _ = r.Run("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", psScript)
}

// cleanupTransientWMUXWorkspace closes a temporary default "Workspace N" launchpad workspace
// if the user opened a new blank workspace in wmux just to launch a topic session.
func cleanupTransientWMUXWorkspace(r CommandRunner, wmuxBin, targetWSID string) {
	currWS := strings.TrimSpace(r.Getenv("WMUX_WORKSPACE_ID"))
	if currWS == "" || currWS == targetWSID {
		return
	}
	out, err := r.Run(wmuxBin, "list-workspaces", "--json")
	if err != nil || len(out) == 0 {
		return
	}
	var list []wmuxWorkspaceItem
	if json.Unmarshal(out, &list) != nil {
		return
	}
	for _, item := range list {
		if item.ID == currWS && strings.HasPrefix(item.Name, "Workspace ") && len(item.PtyIDs) <= 1 {
			_, _ = r.Run(wmuxBin, "close-workspace", currWS, "--force")
			return
		}
	}
}

var (
	reCMUXWorkspaceRef = regexp.MustCompile(`workspace:[A-Za-z0-9_-]+`)
	reCMUXGroupRef     = regexp.MustCompile(`workspace_group:[A-Za-z0-9_-]+`)
)

func extractJSONBytes(raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	if (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(trimmed) {
		return trimmed
	}
	for i := 0; i < len(trimmed); i++ {
		if (trimmed[i] == '{' || trimmed[i] == '[') && (i == 0 || trimmed[i-1] == '\n' || trimmed[i-1] == '\r') {
			cand := bytes.TrimSpace(trimmed[i:])
			if json.Valid(cand) {
				return cand
			}
		}
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] == '{' || trimmed[i] == '[' {
			cand := bytes.TrimSpace(trimmed[i:])
			if json.Valid(cand) {
				return cand
			}
		}
	}
	return nil
}

type cmuxWorkspaceItem struct {
	ID          string `json:"id"`
	Ref         string `json:"ref"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	CustomTitle string `json:"custom_title"`
	Selected    bool   `json:"selected"`
}

func (w cmuxWorkspaceItem) EffectiveRef() string {
	if w.Ref != "" {
		return w.Ref
	}
	return w.ID
}

func (w cmuxWorkspaceItem) EffectiveLabel() string {
	if w.CustomTitle != "" {
		return w.CustomTitle
	}
	if w.Name != "" {
		return w.Name
	}
	return w.Title
}

func parseCMUXWorkspaces(raw []byte) []cmuxWorkspaceItem {
	data := extractJSONBytes(raw)
	if len(data) == 0 {
		return nil
	}
	if data[0] == '[' {
		var list []cmuxWorkspaceItem
		if json.Unmarshal(data, &list) == nil {
			return list
		}
		return nil
	}
	var wrapped struct {
		Workspaces []cmuxWorkspaceItem `json:"workspaces"`
	}
	if json.Unmarshal(data, &wrapped) == nil {
		return wrapped.Workspaces
	}
	return nil
}

type cmuxGroupItem struct {
	ID                  string   `json:"id"`
	Ref                 string   `json:"ref"`
	Name                string   `json:"name"`
	AnchorWorkspaceRef  string   `json:"anchor_workspace_ref"`
	MemberCount         int      `json:"member_count"`
	MemberWorkspaceRefs []string `json:"member_workspace_refs"`
}

func (g cmuxGroupItem) EffectiveRef() string {
	if g.Ref != "" {
		return g.Ref
	}
	if g.ID != "" {
		return g.ID
	}
	return g.Name
}

func parseCMUXGroups(raw []byte) []cmuxGroupItem {
	data := extractJSONBytes(raw)
	if len(data) == 0 {
		return nil
	}
	if data[0] == '[' {
		var list []cmuxGroupItem
		if json.Unmarshal(data, &list) == nil {
			return list
		}
		return nil
	}
	var wrapped struct {
		Groups []cmuxGroupItem `json:"groups"`
	}
	if json.Unmarshal(data, &wrapped) == nil {
		return wrapped.Groups
	}
	return nil
}

func findCMUXTopicGroup(r CommandRunner, groupID string) *cmuxGroupItem {
	if groupID == "" {
		return nil
	}
	out, err := r.Run("cmux", "workspace-group", "list", "--json")
	if err != nil || len(out) == 0 {
		return nil
	}
	groups := parseCMUXGroups(out)
	for i := range groups {
		if strings.EqualFold(groups[i].Name, groupID) || strings.EqualFold(groups[i].Ref, groupID) || strings.EqualFold(groups[i].ID, groupID) {
			return &groups[i]
		}
	}
	return nil
}

func resolveCMUXWorkspaceRef(r CommandRunner, idOrRef string) string {
	if idOrRef == "" || strings.HasPrefix(idOrRef, "workspace:") {
		return idOrRef
	}
	out, err := r.Run("cmux", "list-workspaces", "--json")
	if err != nil || len(out) == 0 {
		return idOrRef
	}
	for _, w := range parseCMUXWorkspaces(out) {
		if strings.EqualFold(w.ID, idOrRef) && w.Ref != "" {
			return w.Ref
		}
	}
	return idOrRef
}

func parseCMUXJSONMap(out []byte) map[string]any {
	data := extractJSONBytes(out)
	if len(data) == 0 || data[0] != '{' {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	if res, ok := m["result"].(map[string]any); ok {
		return res
	}
	return m
}

func parseCMUXWorkspaceID(out []byte) string {
	if m := parseCMUXJSONMap(out); m != nil {
		if s := firstNonEmptyString(m, "workspace_ref"); s != "" {
			return s
		}
		if wsVal, ok := m["workspace"]; ok {
			switch v := wsVal.(type) {
			case string:
				if v != "" {
					return v
				}
			case map[string]any:
				if s := firstNonEmptyString(v, "ref", "workspace_ref", "id"); s != "" {
					return s
				}
			}
		}
		if ref, ok := m["ref"].(string); ok && ref != "" &&
			!strings.HasPrefix(ref, "workspace_group:") && !strings.HasPrefix(ref, "window:") {
			return ref
		}
		if id, ok := m["id"].(string); ok && id != "" {
			return id
		}
	}
	return reCMUXWorkspaceRef.FindString(string(out))
}

func parseCMUXGroupRef(out []byte) string {
	if m := parseCMUXJSONMap(out); m != nil {
		if s := firstNonEmptyString(m, "group_ref", "workspace_group_ref"); s != "" {
			return s
		}
		for _, k := range []string{"group", "workspace_group"} {
			if sub, ok := m[k].(map[string]any); ok {
				if s := firstNonEmptyString(sub, "ref", "group_ref", "workspace_group_ref", "id"); s != "" {
					return s
				}
			}
		}
		if ref, ok := m["ref"].(string); ok && strings.HasPrefix(ref, "workspace_group:") {
			return ref
		}
		if id, ok := m["id"].(string); ok && id != "" {
			return id
		}
	}
	return reCMUXGroupRef.FindString(string(out))
}

func cmuxIsReachable(r CommandRunner) bool {
	if _, isOS := r.(osCommandRunner); isOS {
		out, err := r.Run("cmux", "list-workspaces", "--json")
		return err == nil && len(extractJSONBytes(out)) > 0
	}
	return true
}

func cmuxTopicGroupExists(r CommandRunner, rootDir, groupID string) bool {
	if findCMUXTopicGroup(r, groupID) != nil {
		return true
	}
	ledger := LoadLedger(rootDir)
	if entry, exists := ledger.Groups[groupID]; exists && len(entry.WorkspaceIDs) > 0 {
		return true
	}
	return false
}

func cleanupTransientCMUXWorkspace(r CommandRunner, targetWSID string) {
	rawEnvWS := strings.TrimSpace(r.Getenv("CMUX_WORKSPACE_ID"))
	if rawEnvWS == "" {
		return
	}
	currWS := resolveCMUXWorkspaceRef(r, rawEnvWS)
	if currWS == "" || currWS == targetWSID {
		return
	}
	out, err := r.Run("cmux", "list-workspaces", "--json")
	if err != nil || len(out) == 0 {
		return
	}
	for _, item := range parseCMUXWorkspaces(out) {
		ref := item.EffectiveRef()
		label := item.EffectiveLabel()
		if (ref == currWS || item.ID == rawEnvWS) && (strings.HasPrefix(label, "Workspace ") || strings.EqualFold(label, "Terminal") || strings.EqualFold(label, "zsh") || strings.EqualFold(label, "bash")) {
			closeTarget := ref
			if closeTarget == "" {
				closeTarget = currWS
			}
			_, _ = r.Run("cmux", "close-workspace", "--workspace", closeTarget)
			return
		}
	}
}

func contains(list []string, item string) bool {
	for _, v := range list {
		if v == item {
			return true
		}
	}
	return false
}

type herdrWorkspaceItem struct {
	ID         string
	Label      string
	TabCount   int
	RootPaneID string
}

func firstNonEmptyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func parseHerdrWorkspaces(out []byte) []herdrWorkspaceItem {
	if len(out) == 0 {
		return nil
	}
	var raw any
	if json.Unmarshal(out, &raw) != nil {
		return nil
	}

	var arr []any
	switch val := raw.(type) {
	case []any:
		arr = val
	case map[string]any:
		if res, ok := val["result"]; ok {
			switch resVal := res.(type) {
			case []any:
				arr = resVal
			case map[string]any:
				if ws, ok := resVal["workspaces"].([]any); ok {
					arr = ws
				}
			}
		}
		if arr == nil {
			if ws, ok := val["workspaces"].([]any); ok {
				arr = ws
			}
		}
	}

	var items []herdrWorkspaceItem
	for _, el := range arr {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		item := herdrWorkspaceItem{
			ID:         firstNonEmptyString(m, "workspace_id", "id"),
			Label:      firstNonEmptyString(m, "label", "name", "title"),
			RootPaneID: firstNonEmptyString(m, "active_pane_id", "pane_id"),
		}
		if rp, ok := m["root_pane"].(map[string]any); ok {
			if pid := firstNonEmptyString(rp, "pane_id", "id"); pid != "" {
				item.RootPaneID = pid
			}
		}
		if tabs, ok := m["tabs"].([]any); ok {
			item.TabCount = len(tabs)
		} else if tc, ok := m["tab_count"].(float64); ok {
			item.TabCount = int(tc)
		}
		if item.ID != "" {
			items = append(items, item)
		}
	}
	return items
}

func parseHerdrCreatedTarget(out []byte) (wsID, tabID, paneID string) {
	if len(out) == 0 {
		return "", "", ""
	}
	var raw map[string]any
	if json.Unmarshal(out, &raw) != nil {
		return "", "", ""
	}
	if res, ok := raw["result"].(map[string]any); ok {
		raw = res
	}
	wsID = firstNonEmptyString(raw, "workspace_id", "id")
	tabID = firstNonEmptyString(raw, "tab_id", "active_tab_id")
	paneID = firstNonEmptyString(raw, "active_pane_id", "pane_id")
	if rp, ok := raw["root_pane"].(map[string]any); ok {
		if pid := firstNonEmptyString(rp, "pane_id", "id"); pid != "" {
			paneID = pid
		}
	}
	if pane, ok := raw["pane"].(map[string]any); ok {
		if pid := firstNonEmptyString(pane, "pane_id", "id"); pid != "" {
			paneID = pid
		}
	}
	return wsID, tabID, paneID
}

func cleanupTransientHerdrWorkspace(r CommandRunner, herdrBin, targetWSID string, ledger *GroupLedger, list []herdrWorkspaceItem) {
	currWS := strings.TrimSpace(r.Getenv("HERDR_WORKSPACE_ID"))
	if currWS == "" || currWS == targetWSID {
		return
	}
	if ledger != nil {
		for _, entry := range ledger.Groups {
			if entry != nil && (entry.AnchorID == currWS || contains(entry.WorkspaceIDs, currWS)) {
				return
			}
		}
	}
	for _, item := range list {
		if item.ID == currWS && item.TabCount <= 1 {
			low := strings.ToLower(strings.TrimSpace(item.Label))
			if low == "" || low == "default" || low == "bash" || low == "zsh" || low == "sh" || strings.HasPrefix(low, "workspace") || strings.HasPrefix(low, "launchpad") {
				_, _ = r.Run(herdrBin, "workspace", "close", currWS)
				return
			}
		}
	}
}

// FocusSession focuses an already-running session inside its host multiplexer
// so resuming a live session switches to it rather than opening a duplicate.
func FocusSession(kind Kind, workspaceID, tabID, paneID, topicGroupID string, r CommandRunner) (bool, string) {
	if r == nil {
		r = DefaultRunner
	}

	switch kind {
	case KindWMUX:
		wmuxBin, _ := resolveWMUXBinary(r)
		focused := false
		if workspaceID != "" {
			if _, err := r.Run(wmuxBin, "focus-workspace", workspaceID); err == nil {
				focused = true
			}
		}
		if tabID != "" {
			if _, err := r.Run(wmuxBin, "focus-surface", tabID); err == nil {
				focused = true
			}
		}
		if focused {
			if _, isOS := r.(osCommandRunner); isOS && runtime.GOOS == "windows" {
				bringAppWindowToFront(r, "wmux", topicGroupID)
			}
			return true, "Focused running session in wmux"
		}

	case KindCMUX:
		if workspaceID != "" {
			ref := resolveCMUXWorkspaceRef(r, workspaceID)
			if _, err := r.Run("cmux", "select-workspace", "--workspace", ref); err == nil {
				if _, isOS := r.(osCommandRunner); isOS && runtime.GOOS == "darwin" {
					_ = exec.Command("osascript", "-e", "tell application \"cmux\" to activate").Run()
				}
				return true, "Focused running session in cmux"
			}
		}

	case KindHerdr:
		herdrBin, isFullHerdr, _ := resolveHerdrBinary(r)
		if isFullHerdr {
			focused := false
			if workspaceID != "" {
				if _, err := r.Run(herdrBin, "workspace", "focus", workspaceID); err == nil {
					focused = true
				}
			}
			if tabID != "" {
				if _, err := r.Run(herdrBin, "tab", "focus", tabID); err == nil {
					focused = true
				}
			}
			if focused {
				return true, "Focused running session in Herdr"
			}
		}

	case KindTMUX:
		if paneID != "" {
			focused := false
			if _, err := r.Run("tmux", "select-window", "-t", paneID); err == nil {
				focused = true
			}
			if _, err := r.Run("tmux", "select-pane", "-t", paneID); err == nil {
				focused = true
			}
			if r.Getenv("TMUX") != "" {
				if _, err := r.Run("tmux", "switch-client", "-t", paneID); err == nil {
					focused = true
				}
			}
			if focused {
				return true, "Focused running session in tmux"
			}
		}
	}

	return false, ""
}

// UpdateCurrentTabLabel updates the active tab/pane title or status badge inside the host multiplexer
// after an in-session topic switch, without moving the live PTY across existing sidebar groups.
func UpdateCurrentTabLabel(t *topic.Topic, agent string, r CommandRunner) Kind {
	if r == nil {
		r = DefaultRunner
	}
	if t == nil {
		return KindNone
	}
	kind := Detect(r)
	if kind == KindNone {
		return KindNone
	}

	tabTitle := t.SidebarTabTitle(agent)
	switch kind {
	case KindTMUX:
		winID := strings.TrimSpace(r.Getenv("TMUX_PANE"))
		args := []string{"rename-window"}
		if winID != "" {
			args = append(args, "-t", winID)
		}
		args = append(args, tabTitle)
		_, _ = r.Run("tmux", args...)

	case KindWMUX:
		wmuxBin, _ := resolveWMUXBinary(r)
		ptyID := firstNonEmpty(r.Getenv("WMUX_PTY_ID"), r.Getenv("WMUX_PANE_ID"))
		if ptyID != "" {
			_, _ = r.Run(wmuxBin, "set-status", tabTitle, "--pane", ptyID)
		} else {
			_, _ = r.Run(wmuxBin, "set-status", tabTitle)
		}

	case KindCMUX:
		rawEnvWS := strings.TrimSpace(r.Getenv("CMUX_WORKSPACE_ID"))
		wsID := resolveCMUXWorkspaceRef(r, rawEnvWS)
		if wsID != "" {
			_, _ = r.Run("cmux", "rename-workspace", "--workspace", wsID, tabTitle)
		}

	case KindHerdr:
		herdrBin, isFullHerdr, _ := resolveHerdrBinary(r)
		if isFullHerdr {
			if currTab := strings.TrimSpace(r.Getenv("HERDR_TAB_ID")); currTab != "" {
				_, _ = r.Run(herdrBin, "tab", "rename", currTab, tabTitle)
			}
			if currPane := strings.TrimSpace(r.Getenv("HERDR_PANE_ID")); currPane != "" {
				_, _ = r.Run(herdrBin, "pane", "rename", currPane, tabTitle)
			}
		}
	}

	return kind
}

// ClearCurrentTabStatus clears any transient status badge set on the current multiplexer pane
// when an agent session exits so closed sessions do not leave stale topic badges in the sidebar.
func ClearCurrentTabStatus(r CommandRunner) Kind {
	if r == nil {
		r = DefaultRunner
	}
	kind := Detect(r)
	if kind == KindWMUX {
		wmuxBin, ok := resolveWMUXBinary(r)
		if !ok {
			return kind
		}
		ptyID := firstNonEmpty(r.Getenv("WMUX_PTY_ID"), r.Getenv("WMUX_PANE_ID"))
		if ptyID != "" {
			_, _ = r.Run(wmuxBin, "set-status", "", "--pane", ptyID)
		} else {
			_, _ = r.Run(wmuxBin, "set-status", "")
		}
	}
	return kind
}

// MoveCurrentTabToTopicGroup updates the tab label and moves the current tab/workspace into
// target's sidebar group where the multiplexer supports live reparenting (tmux, cmux).
// For multiplexers that cannot reparent a live PTY across workspaces (wmux, Herdr), it updates
// the tab/pane label and returns moved=false with an explanatory message.
func MoveCurrentTabToTopicGroup(rootDir string, target *topic.Topic, agent string, r CommandRunner) (Kind, bool, string) {
	if r == nil {
		r = DefaultRunner
	}
	if target == nil {
		return KindNone, false, ""
	}
	kind := Detect(r)
	if kind == KindNone {
		return KindNone, false, ""
	}

	groupID := target.GroupID()
	tabTitle := target.SidebarTabTitle(agent)
	ledger := LoadLedger(rootDir)

	removeFromOtherLedgers := func(id string) {
		if id == "" {
			return
		}
		for gID, e := range ledger.Groups {
			if gID == groupID || e == nil {
				continue
			}
			filtered := e.WorkspaceIDs[:0]
			for _, existing := range e.WorkspaceIDs {
				if existing != id {
					filtered = append(filtered, existing)
				}
			}
			e.WorkspaceIDs = filtered
		}
	}

	ensureLedgerEntry := func(anchorID, memberID string) {
		entry, exists := ledger.Groups[groupID]
		if !exists || entry == nil {
			entry = &TopicGroupEntry{
				GroupID:      groupID,
				MuxKind:      kind,
				MuxGroupName: groupID,
				WorkspaceIDs: []string{},
			}
			ledger.Groups[groupID] = entry
		}
		entry.MuxKind = kind
		entry.UpdatedAt = time.Now().UTC()
		if anchorID != "" {
			entry.AnchorID = anchorID
		}
		if memberID != "" && !contains(entry.WorkspaceIDs, memberID) {
			entry.WorkspaceIDs = append(entry.WorkspaceIDs, memberID)
		}
		_ = SaveLedger(rootDir, ledger)
	}

	switch kind {
	case KindTMUX:
		winID := strings.TrimSpace(r.Getenv("TMUX_PANE"))
		renameArgs := []string{"rename-window"}
		if winID != "" {
			renameArgs = append(renameArgs, "-t", winID)
		}
		renameArgs = append(renameArgs, tabTitle)
		_, _ = r.Run("tmux", renameArgs...)
		_, _ = r.Run("tmux", "set-window-option", "@watcher_group", groupID)

		currSess := currentTMUXSessionName(r)
		if currSess != "" && strings.EqualFold(currSess, groupID) {
			removeFromOtherLedgers(winID)
			ensureLedgerEntry("", winID)
			return KindTMUX, true, fmt.Sprintf("Updated window label in tmux group '%s'.", groupID)
		}

		if _, err := r.Run("tmux", "has-session", "-t", "="+groupID); err == nil {
			moveArgs := []string{"move-window"}
			if winID != "" {
				moveArgs = append(moveArgs, "-s", winID)
			}
			moveArgs = append(moveArgs, "-t", "="+groupID+":")
			if _, moveErr := r.Run("tmux", moveArgs...); moveErr == nil {
				_, _ = r.Run("tmux", "switch-client", "-t", "="+groupID)
				removeFromOtherLedgers(winID)
				ensureLedgerEntry("", winID)
				return KindTMUX, true, fmt.Sprintf("Moved this tmux window into session group '%s'.", groupID)
			}
		} else if currSess != "" {
			winListOut, _ := r.Run("tmux", "list-windows", "-t", currSess)
			nonEmpty := 0
			for _, line := range strings.Split(strings.TrimSpace(string(winListOut)), "\n") {
				if strings.TrimSpace(line) != "" {
					nonEmpty++
				}
			}
			if nonEmpty <= 1 {
				if _, renErr := r.Run("tmux", "rename-session", "-t", currSess, groupID); renErr == nil {
					removeFromOtherLedgers(winID)
					ensureLedgerEntry("", winID)
					return KindTMUX, true, fmt.Sprintf("Moved this tmux window into session group '%s'.", groupID)
				}
			} else if _, newErr := r.Run("tmux", "new-session", "-d", "-s", groupID); newErr == nil {
				moveArgs := []string{"move-window"}
				if winID != "" {
					moveArgs = append(moveArgs, "-s", winID)
				}
				moveArgs = append(moveArgs, "-t", "="+groupID+":")
				if _, moveErr := r.Run("tmux", moveArgs...); moveErr == nil {
					_, _ = r.Run("tmux", "switch-client", "-t", "="+groupID)
					removeFromOtherLedgers(winID)
					ensureLedgerEntry("", winID)
					return KindTMUX, true, fmt.Sprintf("Moved this tmux window into session group '%s'.", groupID)
				}
			}
		}
		return KindTMUX, false, fmt.Sprintf("Updated tmux window label; run 'watcher launch --topic %s' to open inside '%s'.", target.ID, groupID)

	case KindCMUX:
		rawEnvWS := strings.TrimSpace(r.Getenv("CMUX_WORKSPACE_ID"))
		wsID := resolveCMUXWorkspaceRef(r, rawEnvWS)
		if wsID == "" {
			return KindCMUX, false, fmt.Sprintf("Run 'watcher launch --topic %s' to open inside cmux sidebar group '%s'.", target.ID, groupID)
		}
		_, _ = r.Run("cmux", "rename-workspace", "--workspace", wsID, tabTitle)
		existingGrp := findCMUXTopicGroup(r, groupID)
		if existingGrp != nil {
			targetGrp := existingGrp.EffectiveRef()
			if targetGrp == "" {
				targetGrp = groupID
			}
			if _, err := r.Run("cmux", "workspace-group", "add", "--group", targetGrp, "--workspace", wsID); err == nil {
				removeFromOtherLedgers(wsID)
				ensureLedgerEntry(targetGrp, wsID)
				return KindCMUX, true, fmt.Sprintf("Moved this workspace into cmux sidebar group '%s'.", groupID)
			}
		} else {
			grpOut, grpErr := r.Run("cmux", "workspace-group", "create", "--name", groupID, "--from", wsID, "--idempotency-key", "watcher:"+groupID, "--json")
			if grpErr == nil {
				anchor := parseCMUXGroupRef(grpOut)
				if anchor == "" {
					anchor = wsID
				}
				removeFromOtherLedgers(wsID)
				ensureLedgerEntry(anchor, wsID)
				return KindCMUX, true, fmt.Sprintf("Moved this workspace into cmux sidebar group '%s'.", groupID)
			}
		}
		return KindCMUX, false, fmt.Sprintf("Updated cmux workspace label; run 'watcher launch --topic %s' to open inside '%s'.", target.ID, groupID)

	case KindWMUX, KindHerdr:
		_ = UpdateCurrentTabLabel(target, agent, r)
		return kind, false, fmt.Sprintf("%s cannot move a live tab between sidebar groups; tab stays in its current group. Run 'watcher launch --topic %s' to open inside '%s's group.", kind, target.ID, groupID)
	}

	return kind, false, ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
