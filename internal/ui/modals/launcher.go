package modals

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui/theme"
)

// AgentOption represents an AI CLI tool choice.
type AgentOption struct {
	Name        string
	Description string
	Command     string
	Args        []string
}

// IsAvailable checks if the command executable exists in PATH.
func (a AgentOption) IsAvailable() bool {
	_, err := exec.LookPath(a.Command)
	return err == nil
}

var DefaultAgents = []AgentOption{
	{
		Name:        "Claude Code (Anthropic CLI)",
		Description: "Deep repository reasoning and multi-turn architectural planning",
		Command:     "claude",
		Args:        []string{},
	},
	{
		Name:        "Antigravity CLI (agy)",
		Description: "Multi-agent orchestration and large-scale AST refactoring",
		Command:     "agy",
		Args:        []string{},
	},
	{
		Name:        "Google Gemini CLI (gemini)",
		Description: "Official Google Gemini terminal assistant",
		Command:     "gemini",
		Args:        []string{},
	},
	{
		Name:        "OpenAI Codex CLI (codex)",
		Description: "OpenAI terminal coding agent (@openai/codex)",
		Command:     "codex",
		Args:        []string{},
	},
	{
		Name:        "GitHub Copilot CLI (copilot)",
		Description: "GitHub agentic Copilot terminal assistant (@github/copilot)",
		Command:     "copilot",
		Args:        []string{},
	},
}

// LauncherModal represents the agent launch overlay.
type LauncherModal struct {
	ActiveTopic *topic.Topic
	SelectedIdx int
	Agents      []AgentOption
	Visible     bool
	ErrorMsg    string
	Width       int
	Height      int
}

// NewLauncherModal creates an agent launcher modal.
func NewLauncherModal(t *topic.Topic) LauncherModal {
	return LauncherModal{
		ActiveTopic: t,
		SelectedIdx: 0,
		Agents:      DefaultAgents,
		Visible:     true,
	}
}

// Render renders the launcher modal box.
func (m LauncherModal) Render(termWidth, termHeight int) string {
	modalWidth := 72
	if termWidth > 0 && modalWidth > termWidth-4 {
		modalWidth = termWidth - 4
	}

	var sb strings.Builder
	sb.WriteString(theme.TitleStyle.Render("🚀 LAUNCH AI AGENT SESSION") + "\n\n")

	targetTitle := "None"
	groupLabel := "None"
	if m.ActiveTopic != nil {
		targetTitle = m.ActiveTopic.DisplayTitle()
		groupLabel = m.ActiveTopic.GroupID()
		if m.ActiveTopic.ParentTopic != "" {
			groupLabel = fmt.Sprintf("%s (subtopic '%s' grouped under parent)", m.ActiveTopic.GroupID(), m.ActiveTopic.ID)
		}
	}
	sb.WriteString(fmt.Sprintf("Target Topic:  %s\n", lipgloss.NewStyle().Bold(true).Foreground(theme.ElectricCyan).Render(targetTitle)))
	sb.WriteString(fmt.Sprintf("Sidebar Group: %s\n", lipgloss.NewStyle().Foreground(theme.MintActive).Render("📁 "+groupLabel)))
	sb.WriteString("Steering:      AGENTS.md -> .watcher/active/topic.md\n")
	sb.WriteString(strings.Repeat("─", modalWidth-4) + "\n\n")

	if m.ErrorMsg != "" {
		errBox := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#EF4444")).
			Bold(true).
			Render("⚠️ " + m.ErrorMsg)
		sb.WriteString(errBox + "\n\n")
	}

	sb.WriteString("Select AI tool to take over the terminal window:\n\n")

	for i, a := range m.Agents {
		cursor := "  "
		style := theme.UnselectedRowStyle
		if i == m.SelectedIdx {
			cursor = "● "
			style = theme.SelectedRowStyle
		}

		var availBadge string
		if a.IsAvailable() {
			availBadge = lipgloss.NewStyle().Foreground(theme.MintActive).Bold(true).Render("[✓ Ready]")
		} else {
			availBadge = lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("[✗ Not Found]")
		}

		row := fmt.Sprintf("%s[%d] %-36s %s\n      %s", cursor, i+1, a.Name, availBadge, lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(a.Description))
		sb.WriteString(style.Render(row) + "\n\n")
	}

	sb.WriteString(strings.Repeat("─", modalWidth-4) + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(fmt.Sprintf("[Enter/1-%d] Launch in Terminal   [g] New Grouped Sidebar Tab (cmux/wmux/herdr)   [Esc] Cancel", len(m.Agents))))

	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.PrimaryViolet).
		Background(theme.SurfaceBg).
		Padding(1, 2).
		Width(modalWidth)

	rendered := modalStyle.Render(sb.String())

	// Center on screen
	return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, rendered)
}

// BuildCommand constructs the exec.Cmd for the selected agent.
func (m LauncherModal) BuildCommand(rootDir string) *exec.Cmd {
	selected := m.Agents[m.SelectedIdx]
	cmd := exec.Command(selected.Command, selected.Args...)
	cmd.Dir = rootDir
	return cmd
}
