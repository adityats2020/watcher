package modals_test

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui/modals"
)

func TestNewTopicModalSingleString(t *testing.T) {
	parent := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:    "auth-system",
			Title: "Authentication Overhaul",
		},
	}
	topics := []*topic.Topic{parent}

	modal := modals.NewCreateTopicModal(topics)

	// 1. Initial State: Only one text input active
	if modal.ActiveField != 0 {
		t.Fatalf("expected ActiveField 0 (NameInput), got %d", modal.ActiveField)
	}

	// 2. Type "OAuth 2.0 PKCE Flow"
	for _, r := range "OAuth 2.0 PKCE Flow" {
		modal, _ = modal.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}

	if modal.NameInput.Value() != "OAuth 2.0 PKCE Flow" {
		t.Errorf("expected NameInput 'OAuth 2.0 PKCE Flow', got '%s'", modal.NameInput.Value())
	}

	// 3. Render contains live slug preview
	rendered := modal.Render(80, 24)
	if !strings.Contains(rendered, "Topic Name:") {
		t.Errorf("missing Topic Name prompt in render")
	}
	if !strings.Contains(rendered, "oauth-2-0-pkce-flow") {
		t.Errorf("missing live auto-generated slug preview in render")
	}

	// 4. Tab to switch to parent selector
	modal, _ = modal.Update(tea.KeyMsg{Type: tea.KeyTab})
	if modal.ActiveField != 1 {
		t.Errorf("expected ActiveField 1 after Tab, got %d", modal.ActiveField)
	}

	// 5. Right arrow to select parent
	modal, _ = modal.Update(tea.KeyMsg{Type: tea.KeyRight})
	if modal.ParentIdx != 1 {
		t.Errorf("expected ParentIdx 1, got %d", modal.ParentIdx)
	}
	if modal.SelectedParentID() != "auth-system" {
		t.Errorf("expected SelectedParentID 'auth-system', got '%s'", modal.SelectedParentID())
	}

	// 6. Render as subtopic contains parent display title
	subtopicRendered := modal.Render(80, 24)
	if !strings.Contains(subtopicRendered, "Authentication Overhaul") {
		t.Errorf("expected render to show parent title 'Authentication Overhaul'")
	}
}
