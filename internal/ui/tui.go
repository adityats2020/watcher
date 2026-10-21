package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	RootDir          string
	Topics           []*topic.Topic
	TreeItems        []TreeItem
	SelectedIdx      int
	TreeScrollOffset int
	ActivePane       int // 0 = Tree, 1 = Viewport
	ActiveTab        int // 0 = KB, 1 = Checkpoints, 2 = Sessions, 3 = Files
	Viewport         viewport.Model
	Launcher         modals.LauncherModal
	ShowLauncher     bool
	NewTopic         modals.NewTopicModal
	ShowNewTopic     bool
	ShowHelp         bool
	ToastMsg         string
	Width            int
	Height           int
	CollapsedMap     map[string]bool
	GlamourRender    *glamour.TermRenderer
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
		RootDir:          rootDir,
		Topics:           topics,
		TreeItems:        treeItems,
		SelectedIdx:      0,
		TreeScrollOffset: 0,
		ActivePane:       0,
		ActiveTab:        0,
		Viewport:         vp,
		CollapsedMap:     collapsed,
		GlamourRender:    r,
	}

	m.refreshPreview()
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

func (m *Model) refreshPreview() {
	curr := m.selectedTopic()
	if curr == nil {
		m.Viewport.SetContent("No topic selected. Press 'n' to create your first topic.")
		return
	}

	switch m.ActiveTab {
	case 0:
		// Tab 0: Knowledge Base Markdown
		rendered, err := m.GlamourRender.Render(curr.BodyMarkdown)
		if err != nil {
			m.Viewport.SetContent(curr.BodyMarkdown)
		} else {
			m.Viewport.SetContent(rendered)
		}
	case 1:
		// Tab 1: Checkpoints Timeline
		m.Viewport.SetContent(m.renderCheckpointsTab(curr))
	case 2:
		// Tab 2: Sessions Lineage
		m.Viewport.SetContent(m.renderSessionsTab(curr))
	case 3:
		// Tab 3: Topic Files
		m.Viewport.SetContent(m.renderFilesTab(curr))
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height

		treeWidth := m.Width * 34 / 100
		if treeWidth < 32 {
			treeWidth = 32
		}
		previewWidth := m.Width - treeWidth - 4
		bodyHeight := m.Height - 6
		if bodyHeight < 10 {
			bodyHeight = 10
		}

		m.Viewport.Width = previewWidth
		m.Viewport.Height = bodyHeight
		m.refreshPreview()

	case sessionExitMsg:
		topics, _ := topic.ListTopics(m.RootDir)
		m.Topics = topics
		m.TreeItems = BuildFlatTree(m.Topics, m.CollapsedMap)
		m.refreshPreview()
		if msg.err != nil {
			m.ToastMsg = fmt.Sprintf("Process exited with: %v", msg.err)
		} else {
			m.ToastMsg = "Process completed cleanly. Knowledge base refreshed."
		}

	case tea.KeyMsg:
		// 1. New Topic Modal Handling
		if m.ShowNewTopic {
			switch msg.String() {
			case "esc":
				m.ShowNewTopic = false
				return m, nil
			case "enter":
				slug := strings.TrimSpace(m.NewTopic.SlugInput.Value())
				title := strings.TrimSpace(m.NewTopic.TitleInput.Value())
				if slug == "" {
					m.ToastMsg = "Error: Topic slug cannot be empty"
					return m, nil
				}
				if title == "" {
					title = slug
				}
				parentID := m.NewTopic.SelectedParentID()

				newTop, err := topic.CreateTopic(m.RootDir, slug, title, nil, parentID)
				if err != nil {
					m.ToastMsg = fmt.Sprintf("Error creating topic: %v", err)
					return m, nil
				}

				_ = steering.SetActiveTopic(m.RootDir, newTop)
				m.Topics, _ = topic.ListTopics(m.RootDir)
				m.TreeItems = BuildFlatTree(m.Topics, m.CollapsedMap)

				// Find and focus the newly created topic
				for i, item := range m.TreeItems {
					if item.Topic.ID == newTop.ID {
						m.SelectedIdx = i
						break
					}
				}

				m.ShowNewTopic = false
				m.refreshPreview()
				m.ToastMsg = fmt.Sprintf("Created topic: %s", newTop.DisplayTitle())
				return m, nil
			}

			var modalCmd tea.Cmd
			m.NewTopic, modalCmd = m.NewTopic.Update(msg)
			return m, modalCmd
		}

		// 2. Launcher Modal Handling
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

		// 3. Help Modal Handling
		if m.ShowHelp {
			if msg.String() == "esc" || msg.String() == "?" || msg.String() == "q" {
				m.ShowHelp = false
			}
			return m, nil
		}

		// 4. Main Navigation
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "tab":
			m.ActivePane = 1 - m.ActivePane

		case "1", "2", "3", "4":
			// Switch preview tabs
			idx := int(msg.Runes[0] - '1')
			if idx >= 0 && idx <= 3 {
				m.ActiveTab = idx
				m.refreshPreview()
			}

		case "[":
			m.ActiveTab = (m.ActiveTab + 3) % 4
			m.refreshPreview()

		case "]":
			m.ActiveTab = (m.ActiveTab + 1) % 4
			m.refreshPreview()

		case "up", "k":
			if m.ActivePane == 0 {
				if m.SelectedIdx > 0 {
					m.SelectedIdx--
					m.adjustTreeScroll()
					m.refreshPreview()
				}
			} else {
				m.Viewport.LineUp(1)
			}

		case "down", "j":
			if m.ActivePane == 0 {
				if m.SelectedIdx < len(m.TreeItems)-1 {
					m.SelectedIdx++
					m.adjustTreeScroll()
					m.refreshPreview()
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

		case "n":
			m.NewTopic = modals.NewCreateTopicModal(m.Topics)
			m.ShowNewTopic = true

		case "e":
			curr := m.selectedTopic()
			if curr != nil {
				editorCmd := findEditor(curr.FilePath)
				return m, tea.ExecProcess(editorCmd, func(err error) tea.Msg {
					return sessionExitMsg{err}
				})
			}

		case "a":
			curr := m.selectedTopic()
			if curr != nil {
				if curr.Status == topic.StatusArchived {
					curr.Status = topic.StatusActive
				} else {
					curr.Status = topic.StatusArchived
				}
				_ = topic.SaveTopic(curr)
				m.TreeItems = BuildFlatTree(m.Topics, m.CollapsedMap)
				m.ToastMsg = fmt.Sprintf("Topic '%s' status: %s", curr.ID, curr.Status)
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

func (m *Model) adjustTreeScroll() {
	bodyHeight := m.Height - 6
	if bodyHeight < 5 {
		bodyHeight = 5
	}
	visibleRows := bodyHeight - 2

	if m.SelectedIdx < m.TreeScrollOffset {
		m.TreeScrollOffset = m.SelectedIdx
	} else if m.SelectedIdx >= m.TreeScrollOffset+visibleRows {
		m.TreeScrollOffset = m.SelectedIdx - visibleRows + 1
	}
}

func findEditor(filePath string) *exec.Cmd {
	if ed := os.Getenv("EDITOR"); ed != "" {
		return exec.Command(ed, filePath)
	}
	if ed := os.Getenv("VISUAL"); ed != "" {
		return exec.Command(ed, filePath)
	}

	if runtime.GOOS == "windows" {
		if p, err := exec.LookPath("code.cmd"); err == nil {
			return exec.Command(p, filePath)
		}
		if p, err := exec.LookPath("code"); err == nil {
			return exec.Command(p, filePath)
		}
		// Windows Notepad is 100% guaranteed to exist
		return exec.Command("notepad.exe", filePath)
	}

	for _, ed := range []string{"nano", "vim", "vi"} {
		if p, err := exec.LookPath(ed); err == nil {
			return exec.Command(p, filePath)
		}
	}
	return exec.Command("vi", filePath)
}

func (m *Model) launchAgent() tea.Cmd {
	m.ShowLauncher = false
	curr := m.selectedTopic()
	if curr == nil {
		return nil
	}

	_ = steering.SetActiveTopic(m.RootDir, curr)

	mut := checkpoint.NewMutator()
	_, _ = mut.CreateSnapshot(m.RootDir, curr)

	cmd := m.Launcher.BuildCommand(m.RootDir)

	cmd.Env = append(os.Environ(),
		fmt.Sprintf("WATCHER_TOPIC_ID=%s", curr.ID),
		fmt.Sprintf("WATCHER_TOPIC_PATH=%s", curr.FilePath),
	)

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

	if m.ShowNewTopic {
		return m.NewTopic.Render(m.Width, m.Height)
	}
	if m.ShowLauncher {
		return m.Launcher.Render(m.Width, m.Height)
	}

	header := m.renderHeader()

	treeWidth := m.Width * 34 / 100
	if treeWidth < 32 {
		treeWidth = 32
	}
	previewWidth := m.Width - treeWidth - 4
	bodyHeight := m.Height - 6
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

	rightHeader := m.renderPreviewTabs(previewWidth)
	rightBody := lipgloss.JoinVertical(lipgloss.Left, rightHeader, m.Viewport.View())
	rightPanel := previewBorder.Width(previewWidth).Height(bodyHeight).Render(rightBody)

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, "  ", rightPanel)

	footer := m.renderFooter()

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderPreviewTabs(width int) string {
	tabs := []string{
		"[1] 📖 Knowledge Base",
		"[2] ⚡ Checkpoints",
		"[3] 🕒 Sessions",
		"[4] 📁 Files",
	}

	var renderedTabs []string
	for i, t := range tabs {
		style := lipgloss.NewStyle().Foreground(theme.SlateMuted).Padding(0, 1)
		if i == m.ActiveTab {
			style = lipgloss.NewStyle().Bold(true).Foreground(theme.ElectricCyan).Background(theme.ActiveRow).Padding(0, 1)
		}
		renderedTabs = append(renderedTabs, style.Render(t))
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, renderedTabs...) + "\n"
}

func (m Model) renderCheckpointsTab(t *topic.Topic) string {
	var sb strings.Builder
	sb.WriteString(theme.TitleStyle.Render(fmt.Sprintf("⚡ CHECKPOINT TIMELINE: %s (%d total)", t.DisplayTitle(), len(t.Checkpoints))) + "\n\n")

	if len(t.Checkpoints) == 0 {
		sb.WriteString("No checkpoints recorded yet for this topic.\n")
		return sb.String()
	}

	for i := len(t.Checkpoints) - 1; i >= 0; i-- {
		chk := t.Checkpoints[i]
		badge := lipgloss.NewStyle().Bold(true).Foreground(theme.MintActive).Render(fmt.Sprintf("◉ %s", chk.ID))
		meta := lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(fmt.Sprintf("%s by %s", chk.Timestamp.Format("2006-01-02 15:04"), chk.Agent))
		summary := lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Render(chk.Summary)

		sb.WriteString(fmt.Sprintf("%s  %s\n   %s\n\n", badge, meta, summary))
	}
	return sb.String()
}

func (m Model) renderSessionsTab(t *topic.Topic) string {
	var sb strings.Builder
	sb.WriteString(theme.TitleStyle.Render(fmt.Sprintf("🕒 SESSION LINEAGE DAG: %s", t.DisplayTitle())) + "\n\n")

	records, _ := session.ListSessions(m.RootDir, t.ID)
	if len(records) == 0 {
		sb.WriteString("No agent sessions recorded on this topic yet.\nPress 's' to launch your first session.\n")
		return sb.String()
	}

	for i, rec := range records {
		parentStr := ""
		if rec.ParentID != "" {
			parentStr = fmt.Sprintf("↳ Child of: %s (/clear)", rec.ParentID)
		}
		header := fmt.Sprintf("[%d] 󰚩 %s (%s)", i+1, rec.Agent, rec.Trigger)
		meta := fmt.Sprintf("Started: %s  Turns: %d  %s", rec.StartedAt.Format("15:04:05"), rec.Turns, parentStr)

		sb.WriteString(theme.SelectedRowStyle.Render(header) + "\n")
		sb.WriteString(lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(meta) + "\n")
		if rec.Summary != "" {
			sb.WriteString(fmt.Sprintf("Summary: %s\n", rec.Summary))
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func (m Model) renderFilesTab(t *topic.Topic) string {
	var sb strings.Builder
	sb.WriteString(theme.TitleStyle.Render(fmt.Sprintf("📁 TOPIC ARTIFACTS & FILES: %s", t.ID)) + "\n\n")

	dir := filepath.Dir(t.FilePath)
	sb.WriteString(fmt.Sprintf("Directory: %s\n\n", lipgloss.NewStyle().Foreground(theme.ElectricCyan).Render(dir)))

	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		info, _ := e.Info()
		sizeStr := ""
		if info != nil && !e.IsDir() {
			sizeStr = fmt.Sprintf("(%d bytes)", info.Size())
		}
		icon := "📄"
		if e.IsDir() {
			icon = "📁"
		}
		sb.WriteString(fmt.Sprintf("  %s %s %s\n", icon, e.Name(), lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(sizeStr)))
	}

	// Check if history snapshots exist
	histDir := filepath.Join(m.RootDir, ".watcher", "history", t.ID)
	if hEntries, err := os.ReadDir(histDir); err == nil && len(hEntries) > 0 {
		sb.WriteString(fmt.Sprintf("\nRollback Snapshots (%d available in .watcher/history/%s/):\n", len(hEntries), t.ID))
		for _, he := range hEntries {
			sb.WriteString(fmt.Sprintf("  💾 %s\n", he.Name()))
		}
	}

	return sb.String()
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

	space := m.Width - lipgloss.Width(left) - lipgloss.Width(right) - 2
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

	visibleRows := height - 3
	if visibleRows < 1 {
		visibleRows = 1
	}

	start := m.TreeScrollOffset
	end := start + visibleRows
	if end > len(m.TreeItems) {
		end = len(m.TreeItems)
	}

	for i := start; i < end; i++ {
		item := m.TreeItems[i]
		sb.WriteString(RenderTreeItem(item, i == m.SelectedIdx, width-4) + "\n")
	}

	return sb.String()
}

func (m Model) renderFooter() string {
	if m.ToastMsg != "" {
		return theme.CommandBarStyle.Render("💡 " + m.ToastMsg)
	}

	commands := "[s] Launch Agent  [n] New Topic  [e] Edit  [Tab] Switch Pane  [1-4] Tabs  [a] Archive  [?] Help  [q] Quit"
	return theme.CommandBarStyle.Render(commands)
}
