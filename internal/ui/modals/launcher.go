package modals

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/watcher-org/watcher/internal/topic"
	"github.com/watcher-org/watcher/internal/ui/theme"
)

// AgentOption represents an AI CLI tool choice.
type AgentOption struct {
	Name        string
	Description string
	Command     string
	Args        []string
}

var DefaultAgents = []AgentOption{
	{
		Name:        "Claude Code (Anthropic CLI)",
		Description: "Deep repository reasoning and multi-package architectural planning",
		Command:     "claude",
		Args:        []string{},
	},
	{
		Name:        "Antigravity CLI (agy)",
		Description: "Multi-agent orchestration and large-scale AST refactoring",
		Command:     "agy",
		Args:        []string{"run"},
	},
	{
		Name:        "OpenAI Codex CLI",
		Description: "Autonomous script execution, batch tasks, and test repair",
		Command:     "codex",
		Args:        []string{"exec"},
	},
	{
		Name:        "Custom Shell / Subshell",
		Description: "Open subshell with $WATCHER_TOPIC_PATH active",
		Command:     defaultShell(),
		Args:        []string{},
	},
}

func defaultShell() string {
	if runtime.GOOS == "windows" {
		return "powershell.exe"
	}
	return "bash"
}

// LauncherModal represents the agent launch overlay.
type LauncherModal struct {
	ActiveTopic *topic.Topic
	SelectedIdx int
	Agents      []AgentOption
	Visible     bool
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
	modalWidth := 68
	if termWidth > 0 && modalWidth > termWidth-4 {
		modalWidth = termWidth - 4
	}

	var sb strings.Builder
	sb.WriteString(theme.TitleStyle.Render("🚀 LAUNCH AI AGENT SESSION") + "\n\n")

	targetTitle := "None"
	if m.ActiveTopic != nil {
		targetTitle = m.ActiveTopic.DisplayTitle()
	}
	sb.WriteString(fmt.Sprintf("Target Topic: %s\n", lipgloss.NewStyle().Bold(true).Foreground(theme.ElectricCyan).Render(targetTitle)))
	sb.WriteString("Steering:     AGENTS.md -> .watcher/active/topic.md\n")
	sb.WriteString(strings.Repeat("─", modalWidth-4) + "\n\n")

	sb.WriteString("Select AI tool to orchestrate:\n\n")

	for i, a := range m.Agents {
		cursor := "  "
		style := theme.UnselectedRowStyle
		if i == m.SelectedIdx {
			cursor = "● "
			style = theme.SelectedRowStyle
		}
		row := fmt.Sprintf("%s[%d] %s\n      %s", cursor, i+1, a.Name, lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(a.Description))
		sb.WriteString(style.Render(row) + "\n\n")
	}

	sb.WriteString(strings.Repeat("─", modalWidth-4) + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("[Enter/1-4] Launch   [Esc] Cancel"))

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
