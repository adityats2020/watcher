package ui_test

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/adityats2020/watcher/internal/hub"
	"github.com/adityats2020/watcher/internal/ui"
)

func TestTUIViewSwitcherAndHubNavigationAndJump(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	now := time.Now().UTC()
	myPID := os.Getpid()
	_ = hub.WriteHookState(tempDir, hub.HookStateRecord{
		SessionKey: "hub-perm",
		TopicID:    "auth-system",
		Agent:      "claude",
		PID:        myPID,
		State:      hub.StatePermission,
		ToolName:   "Bash",
		Detail:     "Bash: terraform apply",
		MuxKind:    "wmux",
		UpdatedAt:  now,
	})
	_ = hub.WriteHookState(tempDir, hub.HookStateRecord{
		SessionKey: "hub-idle",
		TopicID:    "ui-redesign",
		Agent:      "agy",
		PID:        myPID,
		State:      hub.StateIdle,
		Detail:     "Idle 2m • Built theme switcher",
		UpdatedAt:  now.Add(-2 * time.Minute),
	})

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	newM, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = newM.(ui.Model)

	// Default mode is Topics with sub-menu visible
	if m.ViewMode != ui.ViewModeTopics {
		t.Fatalf("expected initial ViewModeTopics, got %v", m.ViewMode)
	}
	topicsView := m.View()
	if !strings.Contains(topicsView, "[1]") || !strings.Contains(topicsView, "[2]") {
		t.Errorf("expected sub-menu [1]/[2] switcher in Topics view")
	}

	// Press '2' to switch to Active Sessions Hub
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	m = newM.(ui.Model)
	if m.ViewMode != ui.ViewModeHub {
		t.Fatalf("expected ViewModeHub after pressing '2'")
	}

	// Ensure deterministic test sessions are present and sorted (perm first, idle second)
	m.HubSessions = []hub.ActiveSession{
		{ID: "hub-perm", TopicID: "auth-system", Agent: "claude", State: hub.StatePermission, Detail: "Bash: terraform apply", WindowHint: "wmux"},
		{ID: "hub-idle", TopicID: "ui-redesign", Agent: "agy", State: hub.StateIdle, Detail: "Idle 2m • Built theme switcher", WindowHint: "Windows Terminal"},
	}
	m.HubSelectedIdx = 0

	hubView := m.View()
	if !strings.Contains(hubView, "ACTIVE SESSIONS HUB") {
		t.Errorf("expected ACTIVE SESSIONS HUB title in Hub view")
	}
	if !strings.Contains(hubView, "PERM") || !strings.Contains(hubView, "terraform apply") {
		t.Errorf("expected permission badge and detail in Hub view")
	}

	// Traverse down to second session with 'j'
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = newM.(ui.Model)
	if m.HubSelectedIdx != 1 {
		t.Fatalf("expected HubSelectedIdx=1 after 'j', got %d", m.HubSelectedIdx)
	}

	// Press Enter -> invokes JumpFunc for the selected session
	var jumped hub.ActiveSession
	m.JumpFunc = func(s hub.ActiveSession) (bool, string) {
		jumped = s
		return true, "Focused " + s.WindowHint
	}
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)
	if jumped.ID != "hub-idle" {
		t.Fatalf("expected Enter to jump to 'hub-idle', got %q", jumped.ID)
	}
	if !strings.Contains(m.ToastMsg, "Focused Windows Terminal") {
		t.Errorf("expected jump confirmation toast, got %q", m.ToastMsg)
	}

	// Press '1' to return to Topics view
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = newM.(ui.Model)
	if m.ViewMode != ui.ViewModeTopics {
		t.Fatalf("expected ViewModeTopics after pressing '1'")
	}

	// Navigate to "⚡ Open Active Sessions Hub..." tree action and press Enter -> opens Hub without shortcuts
	openHubIdx := -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeActionOpenHub {
			openHubIdx = i
			break
		}
	}
	if openHubIdx == -1 {
		t.Fatalf("expected ItemTypeActionOpenHub in unified tree")
	}
	m.SelectedIdx = openHubIdx
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)
	if m.ViewMode != ui.ViewModeHub {
		t.Fatalf("expected ViewModeHub after pressing Enter on ItemTypeActionOpenHub")
	}
}

func TestRenderHubSessionCardWidthSafety(t *testing.T) {
	sess := hub.ActiveSession{
		ID:         "long-1",
		TopicID:    "very-long-topic-identifier-for-width-testing",
		Agent:      "claude",
		State:      hub.StatePermission,
		Detail:     "Bash: go test -v -race ./internal/hub/... ./internal/ui/... --count=1",
		WindowHint: "Windows Terminal",
	}
	for _, w := range []int{24, 34, 48, 80} {
		for _, sel := range []bool{false, true} {
			card := ui.RenderHubSessionCard(sess, sel, w)
			for _, line := range strings.Split(card, "\n") {
				if lw := lipgloss.Width(line); lw > w+2 {
					t.Errorf("width=%d selected=%v: rendered line width %d exceeds budget: %q", w, sel, lw, line)
				}
			}
		}
	}
}

func TestHubGroupsByTopicAndUpdatesLiveOnStateTransition(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	now := time.Now().UTC()
	_ = hub.WriteHookState(tempDir, hub.HookStateRecord{
		SessionKey: "live-mover",
		TopicID:    "auth-system",
		Agent:      "claude",
		State:      hub.StateWorking,
		Detail:     "Running: go test ./...",
		UpdatedAt:  now,
	})
	_ = hub.WriteHookState(tempDir, hub.HookStateRecord{
		SessionKey: "live-idle",
		TopicID:    "ui-redesign",
		Agent:      "agy",
		State:      hub.StateIdle,
		Detail:     "Idle 3m • Ready",
		UpdatedAt:  now.Add(-3 * time.Minute),
	})

	m, err := ui.NewHubModel(tempDir)
	if err != nil {
		t.Fatalf("NewHubModel failed: %v", err)
	}
	newM, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = newM.(ui.Model)

	view1 := m.View()
	if !strings.Contains(view1, "CURRENTLY WORKING") || !strings.Contains(view1, "IDLE") {
		t.Errorf("expected state group headers in Hub view:\n%s", view1)
	}
	if !strings.Contains(view1, "auth-system") || !strings.Contains(view1, "ui-redesign") {
		t.Errorf("expected topic sub-group headers inside state groups:\n%s", view1)
	}
	if !strings.Contains(view1, "LIVE") {
		t.Errorf("expected LIVE indicator in Hub header")
	}

	// Simulate live state transition on disk: live-mover moves from Working -> Pending Permission
	_ = hub.WriteHookState(tempDir, hub.HookStateRecord{
		SessionKey: "live-mover",
		TopicID:    "auth-system",
		Agent:      "claude",
		State:      hub.StatePermission,
		ToolName:   "Bash",
		Detail:     "Bash: rm -rf tmp/",
		UpdatedAt:  now.Add(2 * time.Second),
	})

	// Refresh live hub ('r') and verify session moved to top Pending Permission group
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	m = newM.(ui.Model)

	view2 := m.View()
	if !strings.Contains(view2, "PENDING PERMISSION") || !strings.Contains(view2, "rm -rf tmp/") {
		t.Errorf("expected live update to move session into PENDING PERMISSION group:\n%s", view2)
	}
	if len(m.HubSessions) == 0 || m.HubSessions[m.HubSelectedIdx].ID != "live-mover" || m.HubSessions[m.HubSelectedIdx].State != hub.StatePermission {
		t.Errorf("expected selection to remain anchored on live-mover in StatePermission, got idx=%d sessions=%+v", m.HubSelectedIdx, m.HubSessions)
	}
}
