package ui_test

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/watcher-org/watcher/internal/topic"
	"github.com/watcher-org/watcher/internal/ui"
)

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

	if len(m.TreeItems) != 2 {
		t.Fatalf("expected 2 tree items, got %d", len(m.TreeItems))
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
	if !strings.Contains(view, "TOPICS (2)") {
		t.Errorf("view missing TOPICS tree header")
	}
	if !strings.Contains(view, "Launch Agent") {
		t.Errorf("view missing command footer")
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

	// 6. Press 'a' (toggle archive)
	currTopic := m.TreeItems[m.SelectedIdx].Topic
	initialStatus := currTopic.Status
	newM, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = newM.(ui.Model)
	if currTopic.Status == initialStatus {
		t.Errorf("expected topic status to toggle after 'a'")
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
