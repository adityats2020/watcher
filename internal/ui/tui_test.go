package ui_test

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui"
)

func TestMain(m *testing.M) {
	tmpHome, err := os.MkdirTemp("", "watcher-ui-test-home-*")
	if err == nil {
		defer os.RemoveAll(tmpHome)
		_ = os.Setenv("HOME", tmpHome)
		_ = os.Setenv("USERPROFILE", tmpHome)
	}
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, "WATCHER_") {
			_ = os.Unsetenv(k)
		}
	}
	os.Exit(m.Run())
}

func setupTestWorkspace(t *testing.T) string {
	tempDir, err := os.MkdirTemp("", "watcher-ui-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}

	// Create sample topics
	_, err = topic.CreateTopic(tempDir, "auth-system", "Authentication Overhaul", []string{"security"}, "")
	if err != nil {
		t.Fatalf("creating topic: %v", err)
	}
	_, err = topic.CreateTopic(tempDir, "ui-redesign", "UI Redesign", []string{"tui"}, "")
	if err != nil {
		t.Fatalf("creating topic: %v", err)
	}

	return tempDir
}

func TestTUIModelInitAndResize(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}

	// First topic is expanded by default, so tree has topic + children + second topic + new topic action
	if len(m.TreeItems) < 3 {
		t.Fatalf("expected at least 3 tree items, got %d", len(m.TreeItems))
	}
	if m.TreeItems[0].Type != ui.ItemTypeTopic || m.TreeItems[0].Topic.ID != "auth-system" {
		t.Errorf("expected first item to be topic auth-system")
	}

	// 1. Simulate Window Resize (120x40)
	newModel, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = newModel.(ui.Model)

	if m.Width != 120 || m.Height != 40 {
		t.Errorf("expected dimensions 120x40, got %dx%d", m.Width, m.Height)
	}

	// 2. Verify View rendering contains header, tree, and footer
	view := m.View()
	if !strings.Contains(view, "WATCHER") {
		t.Errorf("view missing WATCHER brand header")
	}
	if !strings.Contains(view, "▀██▄▄▄▄▄▄▄") {
		t.Errorf("view missing Butterfly-W logo banner in sidebar")
	}
	if !strings.Contains(view, "WORKSPACE TOPICS & TREE") {
		t.Errorf("view missing WORKSPACE TOPICS & TREE header")
	}
	if !strings.Contains(view, "[Enter] Select/Expand") {
		t.Errorf("view missing command footer with [Enter]")
	}

	// 3. Verify 't' key cycles the theme and updates logo/UI palette
	newModel, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	m = newModel.(ui.Model)
	if !strings.Contains(m.ToastMsg, "Switched theme to:") {
		t.Errorf("expected theme switch toast message, got %q", m.ToastMsg)
	}
}

func TestTUIKeyNavigation(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	// Initial window size
	newM, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = newM.(ui.Model)

	// Initially at index 0 (auth-system)
	if m.SelectedIdx != 0 {
		t.Errorf("expected selected index 0, got %d", m.SelectedIdx)
	}

	// 1. Press 'j' (move down)
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = newM.(ui.Model)
	if m.SelectedIdx != 1 {
		t.Errorf("expected selected index 1 after 'j', got %d", m.SelectedIdx)
	}

	// 2. Press 'k' (move up)
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	m = newM.(ui.Model)
	if m.SelectedIdx != 0 {
		t.Errorf("expected selected index 0 after 'k', got %d", m.SelectedIdx)
	}

	// 3. Press 'Tab' (switch active pane)
	if m.ActivePane != 0 {
		t.Errorf("expected initial active pane 0 (tree), got %d", m.ActivePane)
	}
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = newM.(ui.Model)
	if m.ActivePane != 1 {
		t.Errorf("expected active pane 1 (viewport) after Tab, got %d", m.ActivePane)
	}

	// 4. Press 's' (open launcher modal)
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = newM.(ui.Model)
	if !m.ShowLauncher {
		t.Errorf("expected ShowLauncher true after 's'")
	}

	// 5. Press 'Esc' (dismiss launcher modal)
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = newM.(ui.Model)
	if m.ShowLauncher {
		t.Errorf("expected ShowLauncher false after Esc")
	}

	// 6. Press 'a' (toggle archive on topic at index 0 -> moves into Archived group)
	m.ActivePane = 0
	m.SelectedIdx = 0
	currTopic := m.TreeItems[0].Topic
	initialStatus := currTopic.Status
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = newM.(ui.Model)
	if currTopic.Status == initialStatus {
		t.Errorf("expected topic status to toggle after 'a'")
	}
}

func TestTUIArchiveMovesTopicToArchivedGroup(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	newM, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = newM.(ui.Model)

	// Archive first topic (auth-system) with 'a'
	m.SelectedIdx = 0
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = newM.(ui.Model)

	// Find 🗄️ Archived (1) group in collapsed state
	archIdx := -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeTopic && itm.Topic != nil && itm.Topic.ID == "auth-system" {
			t.Fatalf("expected archived topic auth-system to be hidden until Archived group is expanded")
		}
		if itm.Type == ui.ItemTypeArchivedGroup {
			archIdx = i
		}
	}
	if archIdx == -1 {
		t.Fatalf("expected ItemTypeArchivedGroup after archiving a topic")
	}

	// Expand Archived group with Right arrow
	m.SelectedIdx = archIdx
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = newM.(ui.Model)

	archivedItemIdx := -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeTopic && itm.Topic != nil && itm.Topic.ID == "auth-system" && itm.InArchived {
			archivedItemIdx = i
			break
		}
	}
	if archivedItemIdx == -1 {
		t.Fatalf("expected auth-system inside expanded Archived group")
	}

	// Restore auth-system back to main tree with 'a'
	m.SelectedIdx = archivedItemIdx
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = newM.(ui.Model)

	for _, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeArchivedGroup {
			t.Errorf("expected Archived group to disappear once last archived topic is restored")
		}
	}
	if sel := m.TreeItems[m.SelectedIdx]; sel.Type != ui.ItemTypeTopic || sel.Topic == nil || sel.Topic.ID != "auth-system" || sel.InArchived {
		t.Errorf("expected restored topic auth-system to be focused in main tree, got %+v", sel)
	}
}

func TestTUIEnterExpansion(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	_ , _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Index 0 is auth-system, which is expanded initially
	if !m.ExpandedMap["auth-system"] {
		t.Fatalf("expected auth-system to be expanded initially")
	}
	initialCount := len(m.TreeItems)

	// Press Enter to collapse
	newM, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)

	if m.ExpandedMap["auth-system"] {
		t.Errorf("expected auth-system to be collapsed after Enter")
	}
	if len(m.TreeItems) >= initialCount {
		t.Errorf("expected fewer items after collapsing, got %d vs %d", len(m.TreeItems), initialCount)
	}

	// Press Enter again to re-expand
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)

	if !m.ExpandedMap["auth-system"] {
		t.Errorf("expected auth-system to be expanded again after second Enter")
	}
	if len(m.TreeItems) != initialCount {
		t.Errorf("expected %d items after re-expanding, got %d", initialCount, len(m.TreeItems))
	}

	// Press Left arrow to collapse auth-system
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = newM.(ui.Model)
	if m.ExpandedMap["auth-system"] {
		t.Errorf("expected auth-system to be collapsed after Left arrow")
	}

	// Press Right arrow to expand auth-system
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = newM.(ui.Model)
	if !m.ExpandedMap["auth-system"] {
		t.Errorf("expected auth-system to be expanded after Right arrow")
	}

	// Press Right arrow again on already-expanded topic -> steps into first child (idx 1)
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = newM.(ui.Model)
	if m.SelectedIdx != 1 {
		t.Errorf("expected Right arrow on expanded topic to select first child (idx 1), got %d", m.SelectedIdx)
	}

	// Press Left arrow from child item -> collapses parent topic and returns cursor to parent topic (idx 0)
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = newM.(ui.Model)
	if m.SelectedIdx != 0 || m.ExpandedMap["auth-system"] {
		t.Errorf("expected Left arrow from child to collapse parent and select idx 0, got idx=%d expanded=%v", m.SelectedIdx, m.ExpandedMap["auth-system"])
	}
}

func TestTUIEnterOnActions(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	newM, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = newM.(ui.Model)

	// 1. Move to "🚀 Launch AI Session..." (idx 1) and press Enter
	m.SelectedIdx = 1
	if m.TreeItems[1].Type != ui.ItemTypeActionLaunch {
		t.Fatalf("expected item 1 to be ItemTypeActionLaunch, got %v", m.TreeItems[1].Type)
	}

	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)
	if !m.ShowLauncher {
		t.Errorf("expected ShowLauncher to be true after Enter on ActionLaunch")
	}

	// Dismiss launcher
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = newM.(ui.Model)

	// 2. Find ActionNewSubtopic and press Enter
	var subtopicIdx = -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeActionNewSubtopic {
			subtopicIdx = i
			break
		}
	}
	if subtopicIdx == -1 {
		t.Fatalf("ItemTypeActionNewSubtopic not found in tree")
	}

	m.SelectedIdx = subtopicIdx
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)
	if !m.ShowNewTopic {
		t.Errorf("expected ShowNewTopic to be true after Enter on ActionNewSubtopic")
	}
	if m.NewTopic.ParentIdx == 0 {
		t.Errorf("expected ParentIdx to be set for subtopic creation")
	}

	// Dismiss modal
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = newM.(ui.Model)

	// 3. Find ActionNewRoot and press Enter
	var rootIdx = -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeActionNewRoot {
			rootIdx = i
			break
		}
	}
	if rootIdx == -1 {
		t.Fatalf("ItemTypeActionNewRoot not found in tree")
	}

	m.SelectedIdx = rootIdx
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)
	if !m.ShowNewTopic {
		t.Errorf("expected ShowNewTopic to be true after Enter on ActionNewRoot")
	}
	if m.NewTopic.ParentIdx != 0 {
		t.Errorf("expected ParentIdx to be 0 for root topic creation, got %d", m.NewTopic.ParentIdx)
	}
}

func TestTUIQuit(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	m, _ := ui.NewModel(tempDir)

	// Press 'q'
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Errorf("expected quit cmd after 'q'")
	}
}

func TestTUILaunchExitsTUIForTerminalTakeover(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	for _, envKey := range []string{"WMUX_WORKSPACE_ID", "WMUX_SURFACE_ID", "WMUX_PTY_ID", "CMUX_WORKSPACE_ID", "HERDR_ENV", "HERDR_WORKSPACE_ID", "TMUX", "WATCHER_MUX"} {
		t.Setenv(envKey, "")
	}

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}

	// Open launcher with 's'
	newM, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = newM.(ui.Model)
	if !m.ShowLauncher {
		t.Fatalf("expected ShowLauncher true")
	}

	// Press Enter to launch agent at index 0 (Claude Code)
	newM, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)

	// Since claude is installed, it should set PendingLaunch and return tea.Quit
	if m.Launcher.Agents[0].IsAvailable() {
		if cmd == nil {
			t.Errorf("expected tea.Quit command on launch")
		}
		if m.PendingLaunch == nil {
			t.Fatalf("expected PendingLaunch to be populated")
		}
		if m.PendingLaunch.Topic == nil || m.PendingLaunch.Topic.ID != "auth-system" {
			t.Errorf("expected PendingLaunch topic to be auth-system")
		}
		if m.PendingLaunch.Agent.Command != "claude" {
			t.Errorf("expected PendingLaunch agent command to be claude")
		}
	}
}

func TestTUIEnterOnSessionResumesSession(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	// Ensure a mock 'agy' executable is in PATH so resume works in any sandbox/CI environment
	fakeBin := tempDir + "/bin"
	_ = os.MkdirAll(fakeBin, 0755)
	_ = os.WriteFile(fakeBin+"/agy.exe", []byte("mock"), 0755)
	_ = os.WriteFile(fakeBin+"/agy", []byte("#!/bin/sh\n"), 0755)
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	_ = session.RecordSession(tempDir, "auth-system", session.SessionRecord{
		SessionID: "9903fa08-cd8d-45f9-80bd-d8e8683ca232",
		TopicID:   "auth-system",
		Agent:     "agy",
		Turns:     4,
	})

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}

	// Sessions are collapsed by default under ItemTypeSessionsGroup
	sessGrpIdx := -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeSession {
			t.Fatalf("expected sessions to be collapsed by default until Sessions group is expanded")
		}
		if itm.Type == ui.ItemTypeSessionsGroup {
			sessGrpIdx = i
		}
	}
	if sessGrpIdx == -1 {
		t.Fatalf("expected ItemTypeSessionsGroup in unified tree")
	}
	m.SelectedIdx = sessGrpIdx
	newM, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)

	sessIdx := -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeSession {
			sessIdx = i
			break
		}
	}
	if sessIdx == -1 {
		t.Fatalf("expected session item after expanding Sessions group")
	}

	m.SelectedIdx = sessIdx
	newM, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)

	if cmd == nil {
		t.Errorf("expected tea.Quit command when pressing Enter on a session")
	}
	if m.PendingLaunch == nil || !m.PendingLaunch.IsResume {
		t.Fatalf("expected PendingLaunch with IsResume=true")
	}
	if m.PendingLaunch.Agent.Command != "agy" {
		t.Errorf("expected agy command, got %s", m.PendingLaunch.Agent.Command)
	}
	if len(m.PendingLaunch.Agent.Args) != 2 || m.PendingLaunch.Agent.Args[0] != "--conversation" || m.PendingLaunch.Agent.Args[1] != "9903fa08-cd8d-45f9-80bd-d8e8683ca232" {
		t.Errorf("expected [--conversation 9903fa08-...], got %v", m.PendingLaunch.Agent.Args)
	}
}

func TestTUILongMarkdownNeverScrollsOrSwallowsLogo(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	// Write a huge markdown file with 300 lines and very wide unwrapped URLs/tables
	var huge strings.Builder
	huge.WriteString("# Huge Document\n\n")
	for i := 0; i < 300; i++ {
		huge.WriteString("| Col1 | Col2 | https://example.com/very/long/unbreakable/url/segment/that/exceeds/panel/width/by/far/1234567890 |\n")
	}
	mdPath := tempDir + "/.watcher/topics/auth-system/topic.md"
	_ = os.WriteFile(mdPath, []byte(huge.String()), 0644)

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}

	// Simulate an 85x24 terminal where right panel is narrow (~50 cols)
	newM, _ := m.Update(tea.WindowSizeMsg{Width: 85, Height: 24})
	m = newM.(ui.Model)

	// Navigate to the topic.md file item
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeFile && strings.HasSuffix(itm.FilePath, "topic.md") {
			m.SelectedIdx = i
			break
		}
	}
	// Trigger refresh by pressing down/up
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = newM.(ui.Model)
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = newM.(ui.Model)

	view := m.View()
	lines := strings.Split(view, "\n")

	// Total rendered lines must NEVER exceed terminal Height (24), preventing terminal scroll
	if len(lines) > 24 {
		t.Errorf("expected view height <= 24 lines to prevent scrolling off-screen, got %d lines", len(lines))
	}

	// Butterfly-W logo top line must remain visible near the top of the screen (line index 2)
	if !strings.Contains(view, "▀██▄▄▄▄▄▄▄") {
		t.Errorf("expected Butterfly-W logo to remain visible when previewing huge markdown file")
	}
}

func TestTUIFooterWrapsOnNarrowWindowAndShowsArchive(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}

	// 1. Narrow terminal width (72x24) -> bottom menu must wrap cleanly without exceeding width or height
	newM, _ := m.Update(tea.WindowSizeMsg{Width: 72, Height: 24})
	m = newM.(ui.Model)

	view := m.View()
	if !strings.Contains(view, "[a] Archive") {
		t.Errorf("expected footer to include '[a] Archive', got:\n%s", view)
	}
	lines := strings.Split(view, "\n")
	if len(lines) > 24 {
		t.Errorf("expected total view lines <= 24 on wrapped narrow terminal, got %d lines", len(lines))
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > 72 {
			t.Errorf("line %d exceeds terminal width 72 (width=%d): %q", i, w, line)
		}
	}

	// 2. Navigate to inline Archive Topic action and press Enter -> moves topic into Archived group
	archiveActionIdx := -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeActionArchive {
			archiveActionIdx = i
			break
		}
	}
	if archiveActionIdx == -1 {
		t.Fatalf("expected ItemTypeActionArchive in expanded topic tree")
	}
	m.SelectedIdx = archiveActionIdx
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)

	// Find and expand Archived group
	archIdx := -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeArchivedGroup {
			archIdx = i
			break
		}
	}
	if archIdx == -1 {
		t.Fatalf("expected Archived group after Enter on inline Archive action")
	}
	m.SelectedIdx = archIdx
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = newM.(ui.Model)

	// Select archived topic inside Archived group and clear toast -> footer switches to [a] Restore
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeTopic && itm.InArchived {
			m.SelectedIdx = i
			break
		}
	}
	m.ToastMsg = ""
	if archivedView := m.View(); !strings.Contains(archivedView, "[a] Restore") {
		t.Errorf("expected footer to show '[a] Restore' when archived topic is selected, got:\n%s", archivedView)
	}
}

func TestTUIEnterOnLiveSessionFocusesInsteadOfDuplicating(t *testing.T) {
	tempDir := setupTestWorkspace(t)
	defer os.RemoveAll(tempDir)

	for _, envKey := range []string{"WMUX_WORKSPACE_ID", "WMUX_SURFACE_ID", "WMUX_PTY_ID", "CMUX_WORKSPACE_ID", "HERDR_ENV", "HERDR_WORKSPACE_ID", "TMUX", "WATCHER_MUX"} {
		t.Setenv(envKey, "")
	}

	sessID := "session-1795009999-1-abcd"
	if err := session.RecordSession(tempDir, "auth-system", session.SessionRecord{
		SessionID: sessID,
		TopicID:   "auth-system",
		Agent:     "claude",
		Turns:     3,
	}); err != nil {
		t.Fatalf("RecordSession: %v", err)
	}

	stopLive := session.StartLiveSessionWithID(tempDir, "auth-system", "claude", sessID)
	defer stopLive()

	m, err := ui.NewModel(tempDir)
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}

	// Expand collapsed Sessions group first (verify it shows ● LIVE badge even while collapsed)
	sessGrpIdx := -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeSessionsGroup {
			sessGrpIdx = i
			if itm.LiveSessions < 1 {
				t.Errorf("expected collapsed Sessions group to report LiveSessions >= 1")
			}
			break
		}
	}
	if sessGrpIdx == -1 {
		t.Fatalf("expected ItemTypeSessionsGroup in unified tree")
	}
	m.SelectedIdx = sessGrpIdx
	newM, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)

	sessIdx := -1
	for i, itm := range m.TreeItems {
		if itm.Type == ui.ItemTypeSession && itm.SessionRec != nil && itm.SessionRec.SessionID == sessID {
			sessIdx = i
			if !itm.IsLiveSession {
				t.Errorf("expected session item to have IsLiveSession=true while lock is active")
			}
			if rendered := ui.RenderTreeItem(itm, false, 80); !strings.Contains(rendered, "● LIVE") {
				t.Errorf("expected live session row to display '● LIVE', got %q", rendered)
			}
			break
		}
	}
	if sessIdx == -1 {
		t.Fatalf("expected live session item after expanding Sessions group")
	}

	m.SelectedIdx = sessIdx
	newM, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = newM.(ui.Model)

	if cmd != nil {
		t.Errorf("expected Enter on already-running session NOT to quit TUI or spawn duplicate (got non-nil cmd)")
	}
	if m.PendingLaunch != nil {
		t.Errorf("expected PendingLaunch to be nil when session is already running, got %+v", m.PendingLaunch)
	}
	if !strings.Contains(m.ToastMsg, "already running") {
		t.Errorf("expected toast explaining session is already running, got %q", m.ToastMsg)
	}
}

