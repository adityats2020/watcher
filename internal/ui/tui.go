package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/watcher-org/watcher/internal/checkpoint"
	"github.com/watcher-org/watcher/internal/session"
	"github.com/watcher-org/watcher/internal/steering"
	"github.com/watcher-org/watcher/internal/topic"
	"github.com/watcher-org/watcher/internal/ui/modals"
	"github.com/watcher-org/watcher/internal/ui/theme"
)

type sessionExitMsg struct {
	err error
}

// Model is the main Bubbletea TUI application model.
type Model struct {
	RootDir       string
	Topics        []*topic.Topic
	TreeItems     []TreeItem
	SelectedIdx   int
	ActivePane    int // 0 = Tree, 1 = Viewport
	Viewport      viewport.Model
	Launcher      modals.LauncherModal
	ShowLauncher  bool
	ShowHelp      bool
	ToastMsg      string
	Width         int
	Height        int
	CollapsedMap  map[string]bool
	GlamourRender *glamour.TermRenderer
}

// NewModel initializes the TUI model.
func NewModel(rootDir string) (Model, error) {
	topics, err := topic.ListTopics(rootDir)
	if err != nil {
		return Model{}, err
	}

	collapsed := make(map[string]bool)
	treeItems := BuildFlatTree(topics, collapsed)

	r, _ := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(80),
	)

	vp := viewport.New(80, 20)

	m := Model{
		RootDir:       rootDir,
		Topics:        topics,
		TreeItems:     treeItems,
		SelectedIdx:   0,
		ActivePane:    0,
		Viewport:      vp,
		CollapsedMap:  collapsed,
		GlamourRender: r,
	}

	m.refreshMarkdown()
	return m, nil
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) selectedTopic() *topic.Topic {
	if len(m.TreeItems) == 0 || m.SelectedIdx >= len(m.TreeItems) {
		return nil
	}
	return m.TreeItems[m.SelectedIdx].Topic
}

func (m *Model) refreshMarkdown() {
	curr := m.selectedTopic()
	if curr == nil {
		m.Viewport.SetContent("No topic selected. Press 'n' to create your first topic.")
		return
	}

	rendered, err := m.GlamourRender.Render(curr.BodyMarkdown)
	if err != nil {
		m.Viewport.SetContent(curr.BodyMarkdown)
	} else {
		m.Viewport.SetContent(rendered)
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height

		// Split layout: 32% Tree / 68% Viewport
		treeWidth := m.Width * 32 / 100
		if treeWidth < 30 {
			treeWidth = 30
		}
		previewWidth := m.Width - treeWidth - 4
		bodyHeight := m.Height - 5
		if bodyHeight < 10 {
			bodyHeight = 10
		}

		m.Viewport.Width = previewWidth
		m.Viewport.Height = bodyHeight
		m.refreshMarkdown()

	case sessionExitMsg:
		// Reload topics and re-render preview after AI session exits
		topics, _ := topic.ListTopics(m.RootDir)
		m.Topics = topics
		m.TreeItems = BuildFlatTree(m.Topics, m.CollapsedMap)
		m.refreshMarkdown()
		if msg.err != nil {
			m.ToastMsg = fmt.Sprintf("Session exited with error: %v", msg.err)
		} else {
			m.ToastMsg = "Session finished cleanly. Topic updated."
		}

	case tea.KeyMsg:
		// Modal handling
		if m.ShowLauncher {
			switch msg.String() {
			case "esc", "q":
				m.ShowLauncher = false
				return m, nil
			case "up", "k":
				if m.Launcher.SelectedIdx > 0 {
					m.Launcher.SelectedIdx--
				}
				return m, nil
			case "down", "j":
				if m.Launcher.SelectedIdx < len(m.Launcher.Agents)-1 {
					m.Launcher.SelectedIdx++
				}
				return m, nil
			case "1", "2", "3", "4":
				idx := int(msg.Runes[0] - '1')
				if idx >= 0 && idx < len(m.Launcher.Agents) {
					m.Launcher.SelectedIdx = idx
					return m, m.launchAgent()
				}
			case "enter":
				return m, m.launchAgent()
			}
			return m, nil
		}

		// Help toggle
		if m.ShowHelp {
			if msg.String() == "esc" || msg.String() == "?" || msg.String() == "q" {
				m.ShowHelp = false
			}
			return m, nil
		}

		// Main navigation keys
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "tab":
			m.ActivePane = 1 - m.ActivePane

		case "up", "k":
			if m.ActivePane == 0 {
				if m.SelectedIdx > 0 {
					m.SelectedIdx--
					m.refreshMarkdown()
				}
			} else {
				m.Viewport.LineUp(1)
			}

		case "down", "j":
			if m.ActivePane == 0 {
				if m.SelectedIdx < len(m.TreeItems)-1 {
					m.SelectedIdx++
					m.refreshMarkdown()
				}
			} else {
				m.Viewport.LineDown(1)
			}

		case "d":
			m.Viewport.HalfViewDown()
		case "u":
			m.Viewport.HalfViewUp()

		case "enter", "s":
			curr := m.selectedTopic()
			if curr != nil {
				_ = steering.SetActiveTopic(m.RootDir, curr)
				m.Launcher = modals.NewLauncherModal(curr)
				m.ShowLauncher = true
			}

		case "e":
			// Open topic in $EDITOR
			curr := m.selectedTopic()
			if curr != nil {
				editor := os.Getenv("EDITOR")
				if editor == "" {
					editor = "vim"
				}
				cmd := exec.Command(editor, curr.FilePath)
				return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
					return sessionExitMsg{err}
				})
			}

		case "a":
			// Toggle archive status
			curr := m.selectedTopic()
			if curr != nil {
				if curr.Status == topic.StatusArchived {
					curr.Status = topic.StatusActive
				} else {
					curr.Status = topic.StatusArchived
				}
				_ = topic.SaveTopic(curr)
				m.TreeItems = BuildFlatTree(m.Topics, m.CollapsedMap)
				m.ToastMsg = fmt.Sprintf("Topic %s status: %s", curr.ID, curr.Status)
			}

		case "?":
			m.ShowHelp = true
		}
	}

	if m.ActivePane == 1 {
		var vpCmd tea.Cmd
		m.Viewport, vpCmd = m.Viewport.Update(msg)
		cmds = append(cmds, vpCmd)
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) launchAgent() tea.Cmd {
	m.ShowLauncher = false
	curr := m.selectedTopic()
	if curr == nil {
		return nil
	}

	// 1. Ensure active pointer is set
	_ = steering.SetActiveTopic(m.RootDir, curr)

	// 2. Create pre-session snapshot
	mut := checkpoint.NewMutator()
	_, _ = mut.CreateSnapshot(m.RootDir, curr)

	// 3. Build command
	cmd := m.Launcher.BuildCommand(m.RootDir)

	// 4. Inject process-scoped environment variables for multi-pane isolation
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("WATCHER_TOPIC_ID=%s", curr.ID),
		fmt.Sprintf("WATCHER_TOPIC_PATH=%s", curr.FilePath),
	)

	// 5. Record session start
	_ = session.RecordSession(m.RootDir, curr.ID, session.SessionRecord{
		SessionID: "manual-session",
		TopicID:   curr.ID,
		Agent:     m.Launcher.Agents[m.Launcher.SelectedIdx].Name,
		Trigger:   "launch",
	})

	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return sessionExitMsg{err}
	})
}

func (m Model) View() string {
	if m.Width == 0 {
		return "Initializing Watcher..."
	}

	if m.ShowLauncher {
		return m.Launcher.Render(m.Width, m.Height)
	}

	// 1. Header Bar
	header := m.renderHeader()

	// 2. Main Body (Tree on left, Markdown Viewport on right)
	treeWidth := m.Width * 32 / 100
	if treeWidth < 30 {
		treeWidth = 30
	}
	previewWidth := m.Width - treeWidth - 4
	bodyHeight := m.Height - 5
	if bodyHeight < 10 {
		bodyHeight = 10
	}

	treeContent := m.renderTreeContent(treeWidth, bodyHeight)

	treeBorder := theme.InactivePanelBorder
	previewBorder := theme.InactivePanelBorder
	if m.ActivePane == 0 {
		treeBorder = theme.ActivePanelBorder
	} else {
		previewBorder = theme.ActivePanelBorder
	}

	leftPanel := treeBorder.Width(treeWidth).Height(bodyHeight).Render(treeContent)
	rightPanel := previewBorder.Width(previewWidth).Height(bodyHeight).Render(m.Viewport.View())

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, "  ", rightPanel)

	// 3. Command Footer Bar
	footer := m.renderFooter()

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader() string {
	curr := m.selectedTopic()
	topicBreadcrumb := "No Topic"
	if curr != nil {
		topicBreadcrumb = curr.DisplayTitle()
	}

	brand := theme.TitleStyle.Render("◈ WATCHER")
	path := lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(filepath.Base(m.RootDir))
	crumb := lipgloss.NewStyle().Foreground(theme.ElectricCyan).Bold(true).Render(topicBreadcrumb)

	left := fmt.Sprintf("%s  %s ❯ %s", brand, path, crumb)
	right := lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("⎇ main [clean]")

	space := m.Width - len(left) - len(right) - 2
	if space < 1 {
		space = 1
	}

	return theme.HeaderBarStyle.Width(m.Width).Render(left + strings.Repeat(" ", space) + right)
}

func (m Model) renderTreeContent(width, height int) string {
	var sb strings.Builder
	title := fmt.Sprintf("📁 TOPICS (%d)", len(m.TreeItems))
	sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(theme.ElectricCyan).Render(title) + "\n\n")

	if len(m.TreeItems) == 0 {
		sb.WriteString(lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("No topics yet.\nPress 'n' to create one."))
		return sb.String()
	}

	for i, item := range m.TreeItems {
		sb.WriteString(RenderTreeItem(item, i == m.SelectedIdx, width-2) + "\n")
	}

	return sb.String()
}

func (m Model) renderFooter() string {
	if m.ToastMsg != "" {
		return theme.CommandBarStyle.Render("💡 " + m.ToastMsg)
	}

	commands := "[s] Launch Agent  [n] New Topic  [e] Edit  [Tab] Switch Pane  [a] Archive  [?] Help  [q] Quit"
	return theme.CommandBarStyle.Render(commands)
}
