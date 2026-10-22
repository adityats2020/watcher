package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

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
	Viewport         viewport.Model
	Launcher         modals.LauncherModal
	ShowLauncher     bool
	NewTopic         modals.NewTopicModal
	ShowNewTopic     bool
	ShowHelp         bool
	ToastMsg         string
	Width            int
	Height           int
	ExpandedMap      map[string]bool
	GlamourRender    *glamour.TermRenderer
}

// NewModel initializes the TUI model.
func NewModel(rootDir string) (Model, error) {
	topics, err := topic.ListTopics(rootDir)
	if err != nil {
		return Model{}, err
	}

	expanded := make(map[string]bool)

	// Expand active topic or first topic by default
	active, _ := steering.GetActiveTopic(rootDir)
	if active != nil {
		expanded[active.ID] = true
		if active.ParentTopic != "" {
			expanded[active.ParentTopic] = true
		}
	} else if len(topics) > 0 {
		expanded[topics[0].ID] = true
	}

	treeItems := BuildUnifiedTree(rootDir, topics, expanded)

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
		Viewport:         vp,
		ExpandedMap:      expanded,
		GlamourRender:    r,
	}

	m.refreshPreview()
	return m, nil
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) selectedItem() *TreeItem {
	if len(m.TreeItems) == 0 || m.SelectedIdx >= len(m.TreeItems) {
		return nil
	}
	return &m.TreeItems[m.SelectedIdx]
}

func (m Model) selectedTopic() *topic.Topic {
	item := m.selectedItem()
	if item == nil {
		return nil
	}
	return item.Topic
}

func (m *Model) refreshPreview() {
	item := m.selectedItem()
	if item == nil {
		m.Viewport.SetContent("No topic selected. Press 'n' or select '➕ Create New Topic'.")
		return
	}

	switch item.Type {
	case ItemTypeTopic, ItemTypeActionLaunch, ItemTypeActionNewSubtopic:
		if item.Topic != nil {
			rendered, err := m.GlamourRender.Render(item.Topic.BodyMarkdown)
			if err != nil {
				m.Viewport.SetContent(item.Topic.BodyMarkdown)
			} else {
				m.Viewport.SetContent(rendered)
			}
		}

	case ItemTypeSession:
		if item.SessionRec != nil {
			var sb strings.Builder
			sb.WriteString(theme.TitleStyle.Render("🕒 SESSION DETAILS & TRANSCRIPT") + "\n\n")
			sb.WriteString(fmt.Sprintf("Topic:     %s\n", item.Topic.DisplayTitle()))
			sb.WriteString(fmt.Sprintf("Agent:     %s\n", item.SessionRec.Agent))
			sb.WriteString(fmt.Sprintf("Trigger:   %s\n", item.SessionRec.Trigger))
			sb.WriteString(fmt.Sprintf("Started:   %s\n", item.SessionRec.StartedAt.Format("2006-01-02 15:04:05")))
			sb.WriteString(fmt.Sprintf("Turns:     %d\n", item.SessionRec.Turns))
			if item.SessionRec.ParentID != "" {
				sb.WriteString(fmt.Sprintf("Parent:    %s (/clear lineage)\n", item.SessionRec.ParentID))
			}
			if item.SessionRec.Summary != "" {
				sb.WriteString(fmt.Sprintf("Summary:   %s\n", item.SessionRec.Summary))
			}
			sb.WriteString("\n" + strings.Repeat("─", 60) + "\n\n")

			// Check if transcript file exists to preview turns
			transDir, err := session.GetClaudeProjectTranscriptsDir(m.RootDir)
			if err == nil {
				jsonlPath := filepath.Join(transDir, item.SessionRec.SessionID+".jsonl")
				if data, err := os.ReadFile(jsonlPath); err == nil {
					sb.WriteString(fmt.Sprintf("Transcript Preview (%d bytes on disk):\n\n", len(data)))
					lines := strings.Split(string(data), "\n")
					maxLines := 25
					if len(lines) < maxLines {
						maxLines = len(lines)
					}
					for i := 0; i < maxLines; i++ {
						sb.WriteString(lines[i] + "\n")
					}
				}
			}

			m.Viewport.SetContent(sb.String())
		}

	case ItemTypeFile:
		if data, err := os.ReadFile(item.FilePath); err == nil {
			content := string(data)
			if strings.HasSuffix(item.FilePath, ".md") {
				if rendered, err := m.GlamourRender.Render(content); err == nil {
					m.Viewport.SetContent(rendered)
					return
				}
			}
			m.Viewport.SetContent(content)
		} else {
			m.Viewport.SetContent(fmt.Sprintf("Error reading file: %v", err))
		}

	case ItemTypeActionNewRoot:
		m.Viewport.SetContent(theme.TitleStyle.Render("➕ Create a New Topic") + "\n\nPress 'Enter' to open the topic creation form.")
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height

		treeWidth := m.Width * 36 / 100
		if treeWidth < 34 {
			treeWidth = 34
		}
		previewWidth := m.Width - treeWidth - 4
		bodyHeight := m.Height - 5
		if bodyHeight < 10 {
			bodyHeight = 10
		}

		m.Viewport.Width = previewWidth
		m.Viewport.Height = bodyHeight
		m.refreshPreview()

	case sessionExitMsg:
		topics, _ := topic.ListTopics(m.RootDir)
		m.Topics = topics
		m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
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
				rawName := strings.TrimSpace(m.NewTopic.NameInput.Value())
				if rawName == "" {
					m.ToastMsg = "Error: Topic name cannot be empty"
					return m, nil
				}
				parentID := m.NewTopic.SelectedParentID()

				newTop, err := topic.CreateTopic(m.RootDir, rawName, rawName, nil, parentID)
				if err != nil {
					m.ToastMsg = fmt.Sprintf("Error creating topic: %v", err)
					return m, nil
				}

				_ = steering.SetActiveTopic(m.RootDir, newTop)
				m.ExpandedMap[newTop.ID] = true
				if parentID != "" {
					m.ExpandedMap[parentID] = true
				}

				m.Topics, _ = topic.ListTopics(m.RootDir)
				m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)

				// Find and focus the newly created topic
				for i, itm := range m.TreeItems {
					if itm.Topic != nil && itm.Topic.ID == newTop.ID {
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
				m.Launcher.ErrorMsg = ""
				return m, nil
			case "up", "k":
				if m.Launcher.SelectedIdx > 0 {
					m.Launcher.SelectedIdx--
					m.Launcher.ErrorMsg = ""
				}
				return m, nil
			case "down", "j":
				if m.Launcher.SelectedIdx < len(m.Launcher.Agents)-1 {
					m.Launcher.SelectedIdx++
					m.Launcher.ErrorMsg = ""
				}
				return m, nil
			case "1", "2", "3", "4", "5":
				idx := int(msg.Runes[0] - '1')
				if idx >= 0 && idx < len(m.Launcher.Agents) {
					m.Launcher.SelectedIdx = idx
					m.Launcher.ErrorMsg = ""
					cmd := m.launchAgent()
					return m, cmd
				}
			case "enter":
				cmd := m.launchAgent()
				return m, cmd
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

		case "enter":
			item := m.selectedItem()
			if item == nil {
				return m, nil
			}

			switch item.Type {
			case ItemTypeTopic:
				// ENTER on a topic toggles expansion to reveal subtopics, sessions, and files!
				m.ExpandedMap[item.Topic.ID] = !m.ExpandedMap[item.Topic.ID]
				_ = steering.SetActiveTopic(m.RootDir, item.Topic)
				m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
				m.refreshPreview()

			case ItemTypeActionLaunch:
				if item.Topic != nil {
					_ = steering.SetActiveTopic(m.RootDir, item.Topic)
					m.Launcher = modals.NewLauncherModal(item.Topic)
					m.ShowLauncher = true
				}

			case ItemTypeActionNewSubtopic:
				m.NewTopic = modals.NewCreateTopicModal(m.Topics)
				// Find parent index
				for idx, top := range m.Topics {
					if top.ID == item.Topic.ID {
						m.NewTopic.ParentIdx = idx + 1
						break
					}
				}
				m.ShowNewTopic = true

			case ItemTypeActionNewRoot:
				m.NewTopic = modals.NewCreateTopicModal(m.Topics)
				m.NewTopic.ParentIdx = 0
				m.ShowNewTopic = true

			case ItemTypeFile:
				editorCmd := findEditor(item.FilePath)
				return m, tea.ExecProcess(editorCmd, func(err error) tea.Msg {
					return sessionExitMsg{err}
				})

			case ItemTypeSession:
				m.refreshPreview()
			}

		case "s":
			curr := m.selectedTopic()
			if curr != nil {
				_ = steering.SetActiveTopic(m.RootDir, curr)
				m.Launcher = modals.NewLauncherModal(curr)
				m.ShowLauncher = true
			}

		case "n":
			m.NewTopic = modals.NewCreateTopicModal(m.Topics)
			curr := m.selectedTopic()
			if curr != nil {
				for idx, top := range m.Topics {
					if top.ID == curr.ID {
						m.NewTopic.ParentIdx = idx + 1
						break
					}
				}
			}
			m.ShowNewTopic = true

		case "e":
			item := m.selectedItem()
			var editPath string
			if item != nil && item.FilePath != "" {
				editPath = item.FilePath
			} else if curr := m.selectedTopic(); curr != nil {
				editPath = curr.FilePath
			}

			if editPath != "" {
				editorCmd := findEditor(editPath)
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
				m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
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
	bodyHeight := m.Height - 5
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
	if m.Launcher.SelectedIdx >= len(m.Launcher.Agents) {
		return nil
	}
	selected := m.Launcher.Agents[m.Launcher.SelectedIdx]
	if !selected.IsAvailable() {
		m.Launcher.ErrorMsg = fmt.Sprintf("'%s' is not installed or not in PATH.", selected.Command)
		return nil
	}

	m.ShowLauncher = false
	m.Launcher.ErrorMsg = ""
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
		SessionID: fmt.Sprintf("session-%d", time.Now().Unix()),
		TopicID:   curr.ID,
		Agent:     selected.Name,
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

	treeWidth := m.Width * 36 / 100
	if treeWidth < 34 {
		treeWidth = 34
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

	space := m.Width - lipgloss.Width(left) - lipgloss.Width(right) - 2
	if space < 1 {
		space = 1
	}

	return theme.HeaderBarStyle.Width(m.Width).Render(left + strings.Repeat(" ", space) + right)
}

func (m Model) renderTreeContent(width, height int) string {
	var sb strings.Builder
	title := fmt.Sprintf("📁 WORKSPACE TOPICS & TREE (%d items)", len(m.TreeItems))
	sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(theme.ElectricCyan).Render(title) + "\n\n")

	if len(m.TreeItems) == 0 {
		sb.WriteString(lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("No topics yet.\nPress 'Enter' or 'n' to create one."))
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

	commands := "[Enter] Select/Expand  [s] Launch Agent  [n] New Topic  [e] Edit  [Tab] Switch Pane  [?] Help  [q] Quit"
	return theme.CommandBarStyle.Render(commands)
}
