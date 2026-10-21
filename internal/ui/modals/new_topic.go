package modals

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/watcher-org/watcher/internal/topic"
	"github.com/watcher-org/watcher/internal/ui/theme"
)

// NewTopicModal is the overlay form for creating topics and subtopics.
type NewTopicModal struct {
	SlugInput   textinput.Model
	TitleInput  textinput.Model
	Parents     []*topic.Topic
	ParentIdx   int // 0 = None (Root), 1..N = parents
	ActiveField int // 0 = Slug, 1 = Title, 2 = Parent
	Visible     bool
	Width       int
	Height      int
}

// NewCreateTopicModal initializes the topic creation modal.
func NewCreateTopicModal(existingTopics []*topic.Topic) NewTopicModal {
	si := textinput.New()
	si.Placeholder = "e.g. auth-oauth-pkce"
	si.Focus()
	si.Prompt = "Slug/ID:  "
	si.CharLimit = 40

	ti := textinput.New()
	ti.Placeholder = "e.g. OAuth 2.0 PKCE Flow"
	ti.Prompt = "Title:    "
	ti.CharLimit = 60

	return NewTopicModal{
		SlugInput:   si,
		TitleInput:  ti,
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
			m.ActiveField = (m.ActiveField + 1) % 3
			m.updateFocus()
			return m, nil
		case "shift+tab", "up":
			m.ActiveField = (m.ActiveField + 2) % 3
			m.updateFocus()
			return m, nil
		case "left":
			if m.ActiveField == 2 && m.ParentIdx > 0 {
				m.ParentIdx--
			}
			return m, nil
		case "right":
			if m.ActiveField == 2 && m.ParentIdx < len(m.Parents) {
				m.ParentIdx++
			}
			return m, nil
		}
	}

	if m.ActiveField == 0 {
		m.SlugInput, cmd = m.SlugInput.Update(msg)
	} else if m.ActiveField == 1 {
		m.TitleInput, cmd = m.TitleInput.Update(msg)
	}

	return m, cmd
}

func (m *NewTopicModal) updateFocus() {
	if m.ActiveField == 0 {
		m.SlugInput.Focus()
		m.TitleInput.Blur()
	} else if m.ActiveField == 1 {
		m.SlugInput.Blur()
		m.TitleInput.Focus()
	} else {
		m.SlugInput.Blur()
		m.TitleInput.Blur()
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
	modalWidth := 64
	if termWidth > 0 && modalWidth > termWidth-4 {
		modalWidth = termWidth - 4
	}

	var sb strings.Builder
	sb.WriteString(theme.TitleStyle.Render("✨ CREATE NEW TOPIC OR SUBTOPIC") + "\n\n")

	// Field 0: Slug
	slugStyle := theme.UnselectedRowStyle
	if m.ActiveField == 0 {
		slugStyle = theme.SelectedRowStyle
	}
	sb.WriteString(slugStyle.Render(m.SlugInput.View()) + "\n\n")

	// Field 1: Title
	titleStyle := theme.UnselectedRowStyle
	if m.ActiveField == 1 {
		titleStyle = theme.SelectedRowStyle
	}
	sb.WriteString(titleStyle.Render(m.TitleInput.View()) + "\n\n")

	// Field 2: Parent (Subtopic Selector)
	parentName := "None (Create as Root Topic)"
	if m.ParentIdx > 0 && m.ParentIdx <= len(m.Parents) {
		parentName = "↳ Subtopic of: " + m.Parents[m.ParentIdx-1].DisplayTitle()
	}

	parentStyle := theme.UnselectedRowStyle
	if m.ActiveField == 2 {
		parentStyle = theme.SelectedRowStyle
	}
	parentRow := fmt.Sprintf("Parent:   ◄ %s ►", parentName)
	sb.WriteString(parentStyle.Render(parentRow) + "\n\n")

	sb.WriteString(strings.Repeat("─", modalWidth-4) + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("[Tab] Next Field  [◄/►] Change Parent  [Enter] Create  [Esc] Cancel"))

	modalBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.PrimaryViolet).
		Background(theme.SurfaceBg).
		Padding(1, 2).
		Width(modalWidth)

	return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, modalBox.Render(sb.String()))
}
