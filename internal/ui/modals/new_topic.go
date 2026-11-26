package modals

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui/theme"
)

// NewTopicModal is the overlay form for creating topics and subtopics with a single string.
type NewTopicModal struct {
	NameInput   textinput.Model
	Parents     []*topic.Topic
	ParentIdx   int // 0 = None (Root), 1..N = parents
	ActiveField int // 0 = Name, 1 = Parent
	Visible     bool
	Width       int
	Height      int
}

// NewCreateTopicModal initializes the topic creation modal.
func NewCreateTopicModal(existingTopics []*topic.Topic) NewTopicModal {
	ni := textinput.New()
	ni.Placeholder = "e.g. OAuth 2.0 PKCE Flow, Redis Caching, or Payment Webhooks"
	ni.Focus()
	ni.Prompt = "Topic Name: "
	ni.CharLimit = 80

	return NewTopicModal{
		NameInput:   ni,
		Parents:     existingTopics,
		ParentIdx:   0,
		ActiveField: 0,
		Visible:     true,
	}
}

// Update handles keystrokes for the new topic modal.
func (m NewTopicModal) Update(msg tea.Msg) (NewTopicModal, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "down":
			m.ActiveField = 1 - m.ActiveField
			m.updateFocus()
			return m, nil
		case "shift+tab", "up":
			m.ActiveField = 1 - m.ActiveField
			m.updateFocus()
			return m, nil
		case "left":
			if m.ActiveField == 1 && m.ParentIdx > 0 {
				m.ParentIdx--
			}
			return m, nil
		case "right":
			if m.ActiveField == 1 && m.ParentIdx < len(m.Parents) {
				m.ParentIdx++
			}
			return m, nil
		}
	}

	if m.ActiveField == 0 {
		m.NameInput, cmd = m.NameInput.Update(msg)
	}

	return m, cmd
}

func (m *NewTopicModal) updateFocus() {
	if m.ActiveField == 0 {
		m.NameInput.Focus()
	} else {
		m.NameInput.Blur()
	}
}

// SelectedParentID returns the parent ID or empty string if root.
func (m NewTopicModal) SelectedParentID() string {
	if m.ParentIdx == 0 || m.ParentIdx > len(m.Parents) {
		return ""
	}
	return m.Parents[m.ParentIdx-1].ID
}

// Render displays the styled creation modal box.
func (m NewTopicModal) Render(termWidth, termHeight int) string {
	modalWidth := 68
	if termWidth > 0 && modalWidth > termWidth-4 {
		modalWidth = termWidth - 4
	}

	var sb strings.Builder
	modalTitle := "✨ CREATE NEW TOPIC"
	if m.ParentIdx > 0 && m.ParentIdx <= len(m.Parents) {
		modalTitle = fmt.Sprintf("✨ CREATE SUBTOPIC UNDER: %s", m.Parents[m.ParentIdx-1].DisplayTitle())
	}
	sb.WriteString(theme.TitleStyle.Render(modalTitle) + "\n\n")

	// Field 0: Topic Name Input
	nameStyle := theme.UnselectedRowStyle
	if m.ActiveField == 0 {
		nameStyle = theme.SelectedRowStyle
	}
	sb.WriteString(nameStyle.Render(m.NameInput.View()) + "\n")

	// Live Slug Preview
	rawVal := strings.TrimSpace(m.NameInput.Value())
	if rawVal != "" {
		slug := topic.Slugify(rawVal)
		var relDir string
		if m.ParentIdx > 0 && m.ParentIdx <= len(m.Parents) {
			relDir = fmt.Sprintf(".watcher/topics/%s/subtopics/%s/", m.Parents[m.ParentIdx-1].ID, slug)
		} else {
			relDir = fmt.Sprintf(".watcher/topics/%s/", slug)
		}
		slugHint := lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(fmt.Sprintf("  ↳ Slug ID: %s (%s)", slug, relDir))
		sb.WriteString(slugHint + "\n\n")
	} else {
		sb.WriteString("\n")
	}

	// Field 1: Parent (Subtopic Selector)
	parentName := "None (Create as Root Topic)"
	if m.ParentIdx > 0 && m.ParentIdx <= len(m.Parents) {
		parentName = "↳ Subtopic of: " + m.Parents[m.ParentIdx-1].DisplayTitle()
	}

	parentStyle := theme.UnselectedRowStyle
	if m.ActiveField == 1 {
		parentStyle = theme.SelectedRowStyle
	}
	parentRow := fmt.Sprintf("Parent:     ◄ %s ►", parentName)
	sb.WriteString(parentStyle.Render(parentRow) + "\n\n")

	sb.WriteString(strings.Repeat("─", modalWidth-4) + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("[Enter] Create Topic  [Tab] Change Parent  [◄/►] Select Parent  [Esc] Cancel"))

	modalBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.PrimaryViolet).
		Background(theme.SurfaceBg).
		Padding(1, 2).
		Width(modalWidth)

	return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, modalBox.Render(sb.String()))
}
