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
	"github.com/adityats2020/watcher/internal/hub"
	"github.com/adityats2020/watcher/internal/mux"
	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/steering"
	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui/modals"
	"github.com/adityats2020/watcher/internal/ui/theme"
)

type sessionExitMsg struct {
	err error
}

type animTickMsg time.Time

func scheduleAnimTick(fast bool) tea.Cmd {
	d := 520 * time.Millisecond
	if fast {
		d = 55 * time.Millisecond
	}
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return animTickMsg(t)
	})
}

// PendingLaunchInfo records an agent launch request to be executed after TUI exit.
type PendingLaunchInfo struct {
	Topic      *topic.Topic
	Agent      modals.AgentOption
	IsResume   bool
	SessionRec *session.SessionRecord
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
	PendingLaunch    *PendingLaunchInfo
	NewTopic         modals.NewTopicModal
	ShowNewTopic     bool
	ShowHelp         bool
	ToastMsg         string
	Width            int
	Height           int
	ExpandedMap      map[string]bool
	GlamourRender    *glamour.TermRenderer
	BannerLines      int
	BannerTarget     int
	CursorBlink      bool
	IdleTicks        int
	LiveRefreshTick  int
	ViewMode         ViewMode
	HubSessions      []hub.ActiveSession
	HubSelectedIdx   int
	HubScrollOffset  int
	HubLastUpdated   time.Time
	HubFetching      bool
	HubRefreshTick   int
	JumpFunc         func(hub.ActiveSession) (bool, string)
}

// NewModel initializes the TUI model.
func NewModel(rootDir string) (Model, error) {
	theme.LoadThemePreference(rootDir)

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
		BannerLines:      6,
		BannerTarget:     6,
		CursorBlink:      true,
		IdleTicks:        0,
		ViewMode:         ViewModeTopics,
	}

	m.refreshHubSessions()
	m.refreshPreview()
	return m, nil
}

// NewHubModel initializes the TUI directly in the Active Sessions Hub view (used by `watcher hub`).
func NewHubModel(rootDir string) (Model, error) {
	m, err := NewModel(rootDir)
	if err != nil {
		return Model{}, err
	}
	m.ViewMode = ViewModeHub
	m.BannerLines = 0
	m.BannerTarget = 0
	m.refreshHubSessions()
	m.refreshPreview()
	return m, nil
}

func (m Model) Init() tea.Cmd {
	return scheduleAnimTick(false)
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
	m.Viewport.GotoTop()

	if m.ViewMode == ViewModeHub {
		if len(m.HubSessions) == 0 || m.HubSelectedIdx < 0 || m.HubSelectedIdx >= len(m.HubSessions) {
			md := "# ⚡ Active Sessions Hub\n\nNo active AI sessions are currently detected.\n\n- Sessions are automatically sorted by urgency:\n  1. **🔐 Pending Permission** — tool or shell command awaiting approval\n  2. **❓ Pending Response** — question or next-step answer needed\n  3. **⚙ Currently Working** — active tool calls or child shell processes\n  4. **💤 Idle** — ready for your next prompt\n\nPress **`[1]`** to switch to **Topics**, or run `watcher install --global` to enable live status hooks across Claude Code and Gemini CLI."
			if rendered, err := m.GlamourRender.Render(md); err == nil {
				m.Viewport.SetContent(rendered)
			} else {
				m.Viewport.SetContent(md)
			}
			return
		}
		md := hub.FormatSessionPreviewMarkdown(m.HubSessions[m.HubSelectedIdx], m.RootDir)
		if rendered, err := m.GlamourRender.Render(md); err == nil {
			m.Viewport.SetContent(rendered)
		} else {
			m.Viewport.SetContent(md)
		}
		return
	}

	item := m.selectedItem()
	if item == nil {
		m.Viewport.SetContent("No topic selected. Press 'n' or select '➕ Create New Topic'.")
		return
	}

	switch item.Type {
	case ItemTypeTopic, ItemTypeActionLaunch, ItemTypeActionNewSubtopic, ItemTypeActionArchive:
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
			recCopy := *item.SessionRec
			if live := session.FindLiveSession(m.RootDir, recCopy.SessionID); live != nil {
				env := live.MuxKind
				if env == "" {
					env = recCopy.MuxKind
				}
				if env == "" {
					env = "terminal"
				}
				recCopy.MuxKind = fmt.Sprintf("● LIVE in `%s` (PID %d)", env, live.PID)
			} else if recCopy.MuxKind != "" {
				recCopy.MuxKind = fmt.Sprintf("`%s`", recCopy.MuxKind)
			}
			messages, _ := session.GetRecentMessages(m.RootDir, item.Topic.ID, recCopy.SessionID, 20)
			markdown := session.FormatSessionMarkdown(item.Topic.DisplayTitle(), &recCopy, messages)

			rendered, err := m.GlamourRender.Render(markdown)
			if err != nil {
				m.Viewport.SetContent(markdown)
			} else {
				m.Viewport.SetContent(rendered)
			}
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

	case ItemTypeArchivedGroup:
		summary := fmt.Sprintf("# 🗄️ Archived Topics (%d)\n\nOlder or completed topics are grouped here to keep your main workspace uncluttered.\n\n- Press **`Enter`** or **`→`** to expand and browse archived topics.\n- Select any archived topic and press **`a`** to restore it to your main workspace tree.\n- You can still expand an archived topic to launch or resume an AI session at any time.", item.ArchivedCount)
		if rendered, err := m.GlamourRender.Render(summary); err == nil {
			m.Viewport.SetContent(rendered)
		} else {
			m.Viewport.SetContent(summary)
		}

	case ItemTypeUntaggedGroup:
		summary := fmt.Sprintf("# 💬 Untagged Sessions (%d)\n\nThese AI sessions ran outside any Watcher topic (no `--topic` flag and no global `.watcher/active` default).\n\n- Press **`Enter`** or **`→`** to expand and inspect untagged transcripts.\n- To start a topic-scoped session, select a topic and choose **`🚀 Launch AI Session...`** (or run `watcher launch --topic <id> <agent>`).", item.ArchivedCount)
		if rendered, err := m.GlamourRender.Render(summary); err == nil {
			m.Viewport.SetContent(rendered)
		} else {
			m.Viewport.SetContent(summary)
		}

	case ItemTypeUntaggedSession:
		summary := fmt.Sprintf("# 🕒 Untagged Session\n\n- **Transcript:** `%s`\n\nThis session was started outside Watcher without an active topic, so it remains untagged.", item.FilePath)
		if rendered, err := m.GlamourRender.Render(summary); err == nil {
			m.Viewport.SetContent(rendered)
		} else {
			m.Viewport.SetContent(summary)
		}

	case ItemTypeSessionsGroup:
		title := "Topic"
		if item.Topic != nil {
			title = item.Topic.DisplayTitle()
		}
		summary := fmt.Sprintf("# 🕒 Sessions for %s (%d)\n\nPast and active AI sessions for this topic are collapsed here to keep the sidebar clean.\n\n- Press **`Enter`** or **`→`** to expand and browse individual sessions.\n- Select any session and press **`Enter`** to focus a live session or resume a past one.\n- Press **`2`** (or select **`⚡ Open Active Sessions Hub...`**) to monitor all live sessions across topics.", title, item.ArchivedCount)
		if rendered, err := m.GlamourRender.Render(summary); err == nil {
			m.Viewport.SetContent(rendered)
		} else {
			m.Viewport.SetContent(summary)
		}

	case ItemTypeActionOpenHub:
		summary := fmt.Sprintf("# ⚡ Active Sessions Hub (%d active)\n\nView all live AI sessions across topics and tools, grouped by urgency and topic:\n\n1. **🔐 Pending Permission** — tool or shell command awaiting approval\n2. **❓ Pending Response** — question or next-step answer needed\n3. **⚙ Currently Working** — active tools and child shell processes\n4. **💤 Idle** — ready for your next prompt\n\nPress **`Enter`** (or **`2`** anywhere) to open the live Hub.", len(m.HubSessions))
		if rendered, err := m.GlamourRender.Render(summary); err == nil {
			m.Viewport.SetContent(rendered)
		} else {
			m.Viewport.SetContent(summary)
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
		previewWidth := m.Width - treeWidth - 6
		if previewWidth < 24 {
			previewWidth = 24
		}
		bodyHeight := m.computeBodyHeight()

		innerPreviewWidth := max(20, previewWidth-4)
		m.Viewport.Width = innerPreviewWidth
		m.Viewport.Height = bodyHeight

		if r, err := glamour.NewTermRenderer(
			glamour.WithStandardStyle("dark"),
			glamour.WithWordWrap(max(20, innerPreviewWidth-2)),
		); err == nil {
			m.GlamourRender = r
		}

		m.adjustTreeScroll()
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

	case hubRefreshMsg:
		m.HubFetching = false
		m.applyHubSessions(msg.sessions, msg.at)
		if m.ViewMode == ViewModeHub {
			m.refreshPreview()
		}
		return m, nil

	case animTickMsg:
		if m.BannerLines != m.BannerTarget {
			if m.BannerLines > m.BannerTarget {
				m.BannerLines--
			} else {
				m.BannerLines++
			}
			m.adjustTreeScroll()
			return m, scheduleAnimTick(m.BannerLines != m.BannerTarget)
		}

		// Steady-state tick (~520ms): blink cursor eye, live-poll Session Hub asynchronously,
		// and refresh topic tree periodically.
		m.CursorBlink = !m.CursorBlink
		m.LiveRefreshTick++
		m.HubRefreshTick++

		var tickCmds []tea.Cmd
		if m.LiveRefreshTick >= 3 {
			m.LiveRefreshTick = 0
			if freshTopics, err := topic.ListTopics(m.RootDir); err == nil {
				m.Topics = freshTopics
			}
			m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
			if len(m.TreeItems) == 0 {
				m.SelectedIdx = 0
			} else if m.SelectedIdx >= len(m.TreeItems) {
				m.SelectedIdx = len(m.TreeItems) - 1
			}
		}

		// Live Hub polling: every ~1s when viewing the Hub, every ~2.6s in Topics mode for live badge updates
		hubInterval := 5
		if m.ViewMode == ViewModeHub {
			hubInterval = 2
		}
		if m.HubRefreshTick >= hubInterval && !m.HubFetching {
			m.HubRefreshTick = 0
			m.HubFetching = true
			tickCmds = append(tickCmds, fetchHubSessionsCmd(m.RootDir))
		}

		if m.BannerTarget > 0 {
			m.IdleTicks++
			if m.IdleTicks >= 7 {
				m.BannerTarget = 0
				tickCmds = append(tickCmds, scheduleAnimTick(true))
				return m, tea.Batch(tickCmds...)
			}
		}
		tickCmds = append(tickCmds, scheduleAnimTick(false))
		return m, tea.Batch(tickCmds...)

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
			case "g":
				m.spawnGroupedTabFromModal()
				return m, nil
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

		case "esc":
			if m.ActivePane == 1 {
				m.ActivePane = 0
				m.ToastMsg = ""
			} else if m.ViewMode == ViewModeHub {
				m.ViewMode = ViewModeTopics
				m.ToastMsg = ""
				m.adjustTreeScroll()
				m.refreshPreview()
			}

		case "tab":
			m.ActivePane = 1 - m.ActivePane

		case "1":
			if m.ViewMode != ViewModeTopics {
				m.ViewMode = ViewModeTopics
				m.ActivePane = 0
				m.ToastMsg = ""
				m.adjustTreeScroll()
				m.refreshPreview()
			}

		case "2":
			if m.ViewMode != ViewModeHub {
				m.ViewMode = ViewModeHub
				m.ActivePane = 0
				m.ToastMsg = ""
				m.refreshHubSessions()
				m.refreshPreview()
			}

		case "H":
			if m.ViewMode == ViewModeTopics {
				m.ViewMode = ViewModeHub
				m.ActivePane = 0
				m.ToastMsg = ""
				m.refreshHubSessions()
				m.refreshPreview()
			} else {
				m.ViewMode = ViewModeTopics
				m.ActivePane = 0
				m.ToastMsg = ""
				m.adjustTreeScroll()
				m.refreshPreview()
			}

		case "up", "k":
			if m.ActivePane == 0 {
				if m.ViewMode == ViewModeHub {
					if m.HubSelectedIdx > 0 {
						m.HubSelectedIdx--
						m.adjustHubScroll()
						m.refreshPreview()
					}
				} else if m.SelectedIdx > 0 {
					m.SelectedIdx--
					m.adjustTreeScroll()
					m.refreshPreview()
				} else if m.BannerTarget == 0 {
					// Pressing up at the very top smoothly slides the Butterfly-W logo back open!
					m.BannerTarget = 6
					m.IdleTicks = 0
					cmds = append(cmds, scheduleAnimTick(true))
				}
			} else {
				m.Viewport.LineUp(1)
			}

		case "down", "j":
			if m.ActivePane == 0 {
				if m.ViewMode == ViewModeHub {
					if m.HubSelectedIdx < len(m.HubSessions)-1 {
						m.HubSelectedIdx++
						m.adjustHubScroll()
						m.refreshPreview()
					}
				} else if m.SelectedIdx < len(m.TreeItems)-1 {
					m.SelectedIdx++
					if m.BannerTarget > 0 {
						// Smoothly slide the banner up into the header bar as user navigates down
						m.BannerTarget = 0
						cmds = append(cmds, scheduleAnimTick(true))
					}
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

		case "right", "l":
			if m.ActivePane == 0 {
				item := m.selectedItem()
				if item != nil && item.Type == ItemTypeArchivedGroup {
					if !m.ExpandedMap[ArchivedGroupKey] {
						m.ExpandedMap[ArchivedGroupKey] = true
						m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
						m.adjustTreeScroll()
						m.refreshPreview()
					} else if m.SelectedIdx+1 < len(m.TreeItems) {
						m.SelectedIdx++
						m.adjustTreeScroll()
						m.refreshPreview()
					}
				} else if item != nil && item.Type == ItemTypeSessionsGroup && item.Topic != nil {
					key := SessionsGroupKey(item.Topic.ID)
					if !m.ExpandedMap[key] {
						m.ExpandedMap[key] = true
						m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
						m.adjustTreeScroll()
						m.refreshPreview()
					} else if m.SelectedIdx+1 < len(m.TreeItems) {
						m.SelectedIdx++
						m.adjustTreeScroll()
						m.refreshPreview()
					}
				} else if item != nil && item.Type == ItemTypeTopic && item.Topic != nil {
					if !m.ExpandedMap[item.Topic.ID] {
						m.ExpandedMap[item.Topic.ID] = true
						m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
						m.adjustTreeScroll()
						m.refreshPreview()
					} else if m.SelectedIdx+1 < len(m.TreeItems) {
						m.SelectedIdx++
						m.adjustTreeScroll()
						m.refreshPreview()
					}
				}
			}

		case "left", "h":
			if m.ActivePane == 0 {
				item := m.selectedItem()
				if item != nil {
					if item.Type == ItemTypeArchivedGroup {
						if m.ExpandedMap[ArchivedGroupKey] {
							m.ExpandedMap[ArchivedGroupKey] = false
							m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
							m.adjustTreeScroll()
							m.refreshPreview()
						}
					} else if item.Type == ItemTypeSessionsGroup && item.Topic != nil {
						key := SessionsGroupKey(item.Topic.ID)
						if m.ExpandedMap[key] {
							m.ExpandedMap[key] = false
							m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
							m.adjustTreeScroll()
							m.refreshPreview()
						} else {
							ownerID := item.Topic.ID
							m.ExpandedMap[ownerID] = false
							m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
							for i, itm := range m.TreeItems {
								if itm.Type == ItemTypeTopic && itm.Topic != nil && itm.Topic.ID == ownerID {
									m.SelectedIdx = i
									break
								}
							}
							m.adjustTreeScroll()
							m.refreshPreview()
						}
					} else if item.Type == ItemTypeSession && item.Topic != nil {
						key := SessionsGroupKey(item.Topic.ID)
						m.ExpandedMap[key] = false
						m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
						for i, itm := range m.TreeItems {
							if itm.Type == ItemTypeSessionsGroup && itm.Topic != nil && itm.Topic.ID == item.Topic.ID {
								m.SelectedIdx = i
								break
							}
						}
						m.adjustTreeScroll()
						m.refreshPreview()
					} else if item.InArchived {
						if item.Type == ItemTypeTopic && item.Topic != nil {
							if m.ExpandedMap[item.Topic.ID] {
								m.ExpandedMap[item.Topic.ID] = false
								m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
								m.adjustTreeScroll()
								m.refreshPreview()
							} else if item.Depth == 2 && item.ParentID != "" {
								parentID := item.ParentID
								m.ExpandedMap[parentID] = false
								m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
								for i, itm := range m.TreeItems {
									if itm.InArchived && itm.Type == ItemTypeTopic && itm.Topic != nil && itm.Topic.ID == parentID {
										m.SelectedIdx = i
										break
									}
								}
								m.adjustTreeScroll()
								m.refreshPreview()
							} else {
								m.ExpandedMap[ArchivedGroupKey] = false
								m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
								for i, itm := range m.TreeItems {
									if itm.Type == ItemTypeArchivedGroup {
										m.SelectedIdx = i
										break
									}
								}
								m.adjustTreeScroll()
								m.refreshPreview()
							}
						} else if item.Topic != nil {
							ownerID := item.Topic.ID
							m.ExpandedMap[ownerID] = false
							m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
							for i, itm := range m.TreeItems {
								if itm.InArchived && itm.Type == ItemTypeTopic && itm.Topic != nil && itm.Topic.ID == ownerID {
									m.SelectedIdx = i
									break
								}
							}
							m.adjustTreeScroll()
							m.refreshPreview()
						}
					} else if item.Type == ItemTypeTopic && item.Topic != nil {
						if m.ExpandedMap[item.Topic.ID] {
							// Collapse currently expanded topic/subtopic
							m.ExpandedMap[item.Topic.ID] = false
							m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
							m.adjustTreeScroll()
							m.refreshPreview()
						} else if item.Topic.ParentTopic != "" {
							// Collapsed subtopic -> jump up to parent topic and collapse it
							parentID := item.Topic.ParentTopic
							m.ExpandedMap[parentID] = false
							m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
							for i, itm := range m.TreeItems {
								if itm.Type == ItemTypeTopic && itm.Topic != nil && itm.Topic.ID == parentID {
									m.SelectedIdx = i
									break
								}
							}
							m.adjustTreeScroll()
							m.refreshPreview()
						}
					} else if item.Topic != nil {
						// Child item (action, session, file) -> collapse owning topic and select its header
						ownerID := item.Topic.ID
						m.ExpandedMap[ownerID] = false
						m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
						for i, itm := range m.TreeItems {
							if itm.Type == ItemTypeTopic && itm.Topic != nil && itm.Topic.ID == ownerID {
								m.SelectedIdx = i
								break
							}
						}
						m.adjustTreeScroll()
						m.refreshPreview()
					}
				}
			} else {
				// Pressing Left arrow from the right-hand preview pane returns focus to the sidebar tree
				m.ActivePane = 0
				m.ToastMsg = ""
			}

		case "enter":
			if m.ViewMode == ViewModeHub {
				if m.HubSelectedIdx >= 0 && m.HubSelectedIdx < len(m.HubSessions) {
					sess := m.HubSessions[m.HubSelectedIdx]
					jumpFn := m.JumpFunc
					if jumpFn == nil {
						jumpFn = func(s hub.ActiveSession) (bool, string) {
							return hub.JumpToSession(s, nil)
						}
					}
					_, msg := jumpFn(sess)
					m.ToastMsg = msg
				}
				return m, nil
			}

			item := m.selectedItem()
			if item == nil {
				return m, nil
			}

			switch item.Type {
			case ItemTypeArchivedGroup:
				m.ExpandedMap[ArchivedGroupKey] = !m.ExpandedMap[ArchivedGroupKey]
				m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
				m.adjustTreeScroll()
				m.refreshPreview()

			case ItemTypeUntaggedGroup:
				m.ExpandedMap[UntaggedGroupKey] = !m.ExpandedMap[UntaggedGroupKey]
				m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
				m.adjustTreeScroll()
				m.refreshPreview()

			case ItemTypeTopic:
				// ENTER on a topic toggles expansion to reveal subtopics, sessions, and files!
				m.ExpandedMap[item.Topic.ID] = !m.ExpandedMap[item.Topic.ID]
				m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
				m.refreshPreview()

			case ItemTypeActionLaunch:
				if item.Topic != nil {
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

			case ItemTypeSessionsGroup:
				if item.Topic != nil {
					key := SessionsGroupKey(item.Topic.ID)
					m.ExpandedMap[key] = !m.ExpandedMap[key]
					m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
					m.adjustTreeScroll()
					m.refreshPreview()
				}

			case ItemTypeActionOpenHub:
				m.ViewMode = ViewModeHub
				m.ActivePane = 0
				m.ToastMsg = ""
				m.refreshHubSessions()
				m.refreshPreview()

			case ItemTypeActionNewRoot:
				m.NewTopic = modals.NewCreateTopicModal(m.Topics)
				m.NewTopic.ParentIdx = 0
				m.ShowNewTopic = true

			case ItemTypeActionArchive:
				if item.Topic != nil {
					m.toggleArchiveTopic(item.Topic)
				}

			case ItemTypeFile:
				// Focus the Markdown Preview pane to read/scroll the file cleanly inside Watcher
				// (avoids trapping the user in nano/vi on Enter; 'e' remains available for external editing)
				m.refreshPreview()
				m.ActivePane = 1
				m.ToastMsg = "Viewing file in preview pane (↑/↓ to scroll, Left/Tab/Esc for tree, 'e' for external editor)"
				return m, nil

			case ItemTypeSession:
				if item.Topic != nil && item.SessionRec != nil {
					return m, m.resumeSession(item.Topic, item.SessionRec)
				}
				m.refreshPreview()
			}

		case "r":
			if m.ViewMode == ViewModeHub {
				m.refreshHubSessions()
				m.refreshPreview()
				m.ToastMsg = fmt.Sprintf("Refreshed Session Hub (%d active)", len(m.HubSessions))
				return m, nil
			}
			item := m.selectedItem()
			if item != nil && item.Type == ItemTypeSession && item.Topic != nil && item.SessionRec != nil {
				return m, m.resumeSession(item.Topic, item.SessionRec)
			}

		case "s":
			curr := m.selectedTopic()
			if curr != nil {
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
			m.toggleArchiveTopic(m.selectedTopic())

		case "t":
			p := theme.NextTheme()
			theme.SaveThemePreference(m.RootDir)
			m.ToastMsg = fmt.Sprintf("Switched theme to: %s", p.Name)
			m.BannerTarget = 6
			m.IdleTicks = 0
			cmds = append(cmds, scheduleAnimTick(true))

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

func (m *Model) toggleArchiveTopic(curr *topic.Topic) {
	if curr == nil {
		return
	}
	restored := false
	if curr.Status == topic.StatusArchived {
		curr.Status = topic.StatusActive
		restored = true
		m.ToastMsg = fmt.Sprintf("Restored '%s' from Archived", curr.ID)
	} else {
		curr.Status = topic.StatusArchived
		m.ToastMsg = fmt.Sprintf("Moved '%s' to Archived", curr.ID)
	}
	_ = topic.SaveTopic(curr)
	m.TreeItems = BuildUnifiedTree(m.RootDir, m.Topics, m.ExpandedMap)
	if restored {
		for i, itm := range m.TreeItems {
			if itm.Type == ItemTypeTopic && itm.Topic != nil && itm.Topic.ID == curr.ID {
				m.SelectedIdx = i
				break
			}
		}
	}
	if len(m.TreeItems) == 0 {
		m.SelectedIdx = 0
	} else if m.SelectedIdx >= len(m.TreeItems) {
		m.SelectedIdx = len(m.TreeItems) - 1
	}
	m.adjustTreeScroll()
	m.refreshPreview()
}

func (m *Model) adjustTreeScroll() {
	bodyHeight := m.computeBodyHeight()
	headerLines := 5
	if m.BannerLines > 0 {
		headerLines = m.BannerLines + 6
	}
	visibleRows := bodyHeight - headerLines
	if visibleRows < 1 {
		visibleRows = 1
	}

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

	curr := m.selectedTopic()
	if curr == nil {
		return nil
	}

	// When running inside a multiplexer where this topic lives in its own grouped tab,
	// spawn the grouped tab and keep the Watcher TUI menu open in the launching pane.
	if mux.ShouldRedirectToTopicGroup(m.RootDir, curr, nil, false) {
		m.spawnGroupedTabFromModal()
		return nil
	}

	m.ShowLauncher = false
	m.Launcher.ErrorMsg = ""
	m.PendingLaunch = &PendingLaunchInfo{
		Topic: curr,
		Agent: selected,
	}

	// Cleanly exit TUI cockpit so the AI agent takes over 100% of the terminal
	return tea.Quit
}

func (m *Model) spawnGroupedTabFromModal() {
	if m.Launcher.SelectedIdx >= len(m.Launcher.Agents) {
		return
	}
	selected := m.Launcher.Agents[m.Launcher.SelectedIdx]
	if !selected.IsAvailable() {
		m.Launcher.ErrorMsg = fmt.Sprintf("'%s' is not installed or not in PATH.", selected.Command)
		return
	}
	curr := m.selectedTopic()
	if curr == nil {
		return
	}
	kind, err := mux.SpawnGroupedTab(m.RootDir, curr, selected.Command, nil, selected.Args...)
	if err != nil {
		m.Launcher.ErrorMsg = err.Error()
		return
	}
	m.ShowLauncher = false
	m.Launcher.ErrorMsg = ""
	m.ToastMsg = fmt.Sprintf("Spawned %s in %s sidebar group '%s'", selected.Command, kind, curr.GroupID())
}

func (m *Model) resumeSession(t *topic.Topic, rec *session.SessionRecord) tea.Cmd {
	if rec != nil {
		if live := session.FindLiveSession(m.RootDir, rec.SessionID); live != nil {
			if live.MuxKind != "" {
				if ok, msg := mux.FocusSession(mux.Kind(live.MuxKind), live.MuxWorkspaceID, live.MuxTabID, live.MuxPaneID, t.GroupID(), nil); ok {
					m.ToastMsg = fmt.Sprintf("%s (PID %d)", msg, live.PID)
					return nil
				}
			}
			m.ToastMsg = fmt.Sprintf("Session is already running (PID %d) — switch to its terminal window instead of opening a duplicate", live.PID)
			return nil
		}
	}

	cmdName, args := session.BuildResumeCommandArgs(rec)
	if _, err := exec.LookPath(cmdName); err != nil {
		m.ToastMsg = fmt.Sprintf("Cannot resume: '%s' is not installed or not in PATH.", cmdName)
		return nil
	}

	m.PendingLaunch = &PendingLaunchInfo{
		Topic: t,
		Agent: modals.AgentOption{
			Name:    rec.Agent,
			Command: cmdName,
			Args:    args,
		},
		IsResume:   true,
		SessionRec: rec,
	}

	return tea.Quit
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
	if m.ShowHelp {
		return m.renderHelpModal()
	}

	header := m.renderHeader()

	treeWidth := m.Width * 36 / 100
	if treeWidth < 34 {
		treeWidth = 34
	}
	previewWidth := m.Width - treeWidth - 6
	if previewWidth < 24 {
		previewWidth = 24
	}
	bodyHeight := m.computeBodyHeight()

	innerTreeWidth := max(16, treeWidth-2)
	innerPreviewWidth := max(20, previewWidth-2)

	leftRaw := m.renderTreeContent(treeWidth, bodyHeight)
	if m.ViewMode == ViewModeHub {
		leftRaw = m.renderHubContent(treeWidth, bodyHeight)
	}
	treeContent := clampPanelContent(leftRaw, innerTreeWidth, bodyHeight)
	previewContent := clampPanelContent(m.Viewport.View(), innerPreviewWidth, bodyHeight)

	treeBorder := theme.InactivePanelBorder
	previewBorder := theme.InactivePanelBorder
	if m.ActivePane == 0 {
		treeBorder = theme.ActivePanelBorder
	} else {
		previewBorder = theme.ActivePanelBorder
	}

	leftPanel := treeBorder.Width(treeWidth).Height(bodyHeight).MaxHeight(bodyHeight + 2).Render(treeContent)
	rightPanel := previewBorder.Width(previewWidth).Height(bodyHeight).MaxHeight(bodyHeight + 2).Render(previewContent)

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, "  ", rightPanel)

	footer := m.renderFooter()

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

// clampPanelContent ensures every line fits within maxWidth (preventing Lipgloss line-wrap)
// and that the total line count is strictly equal to exactHeight so panels never shift vertically.
func clampPanelContent(content string, maxWidth, exactHeight int) string {
	if exactHeight < 1 {
		exactHeight = 1
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	rawLines := strings.Split(content, "\n")
	lineClamp := lipgloss.NewStyle().MaxWidth(maxWidth)

	out := make([]string, 0, exactHeight)
	for i := 0; i < len(rawLines) && len(out) < exactHeight; i++ {
		out = append(out, lineClamp.Render(rawLines[i]))
	}
	for len(out) < exactHeight {
		out = append(out, "")
	}
	return strings.Join(out, "\n")
}

func (m Model) renderHeader() string {
	topicBreadcrumb := "No Topic"
	if m.ViewMode == ViewModeHub {
		topicBreadcrumb = fmt.Sprintf("⚡ Session Hub (%d)", len(m.HubSessions))
		if m.HubSelectedIdx >= 0 && m.HubSelectedIdx < len(m.HubSessions) {
			topicBreadcrumb = "⚡ " + m.HubSessions[m.HubSelectedIdx].DisplayName()
		}
	} else if curr := m.selectedTopic(); curr != nil {
		topicBreadcrumb = curr.DisplayTitle()
	}

	brand := theme.RenderInlineLogoAnimated(m.CursorBlink)
	path := lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(filepath.Base(m.RootDir))
	crumb := lipgloss.NewStyle().Foreground(theme.ElectricCyan).Bold(true).Render(topicBreadcrumb)

	left := fmt.Sprintf("%s  %s ❯ %s", brand, path, crumb)
	right := lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(fmt.Sprintf("🎨 %s [t]  ⎇ main", theme.CurrentTheme().Name))

	maxContentW := m.Width - 2
	if maxContentW < 10 {
		maxContentW = 10
	}

	if lipgloss.Width(left)+1+lipgloss.Width(right) > maxContentW {
		right = lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("[t] Theme")
		if lipgloss.Width(left)+1+lipgloss.Width(right) > maxContentW {
			right = ""
		}
	}

	availLeft := maxContentW
	if right != "" {
		availLeft = maxContentW - lipgloss.Width(right) - 1
	}
	if lipgloss.Width(left) > availLeft && availLeft > 4 {
		prefixW := lipgloss.Width(fmt.Sprintf("%s  %s ❯ ", brand, path))
		maxCrumb := availLeft - prefixW
		if maxCrumb >= 4 && lipgloss.Width(topicBreadcrumb) > maxCrumb {
			runes := []rune(topicBreadcrumb)
			for len(runes) > 1 && lipgloss.Width(string(runes)+"..") > maxCrumb {
				runes = runes[:len(runes)-1]
			}
			crumb = lipgloss.NewStyle().Foreground(theme.ElectricCyan).Bold(true).Render(string(runes) + "..")
			left = fmt.Sprintf("%s  %s ❯ %s", brand, path, crumb)
		}
		if lipgloss.Width(left) > availLeft {
			left = lipgloss.NewStyle().MaxWidth(availLeft).Render(left)
		}
	}

	if right == "" {
		return theme.HeaderBarStyle.Width(m.Width).Render(left)
	}
	space := maxContentW - lipgloss.Width(left) - lipgloss.Width(right)
	if space < 1 {
		space = 1
	}

	return theme.HeaderBarStyle.Width(m.Width).Render(left + strings.Repeat(" ", space) + right)
}

func (m Model) renderTreeContent(width, height int) string {
	var sb strings.Builder
	visibleRows := height - 5

	if m.BannerLines > 0 {
		sb.WriteString(theme.RenderBannerLogoAnimated(m.CursorBlink, m.BannerLines) + "\n")
		sb.WriteString(lipgloss.NewStyle().Foreground(theme.BorderInactive).Render(strings.Repeat("─", max(10, width-4))) + "\n")
		visibleRows = height - (m.BannerLines + 6)
	}

	sb.WriteString(m.renderViewSubMenu(width) + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(theme.BorderInactive).Render(strings.Repeat("─", max(10, width-4))) + "\n")

	title := fmt.Sprintf("📁 WORKSPACE TOPICS & TREE (%d items)", len(m.TreeItems))
	sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(theme.ElectricCyan).Render(title) + "\n\n")

	if len(m.TreeItems) == 0 {
		sb.WriteString(lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("No topics yet.\nPress 'Enter' or 'n' to create one."))
		return sb.String()
	}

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

func (m Model) computeBodyHeight() int {
	fLines := len(m.buildFooterLines(m.Width))
	if fLines < 1 {
		fLines = 1
	}
	bh := m.Height - (4 + fLines)
	if bh < 6 {
		bh = max(3, m.Height-(3+fLines))
	}
	return bh
}

func (m Model) buildFooterLines(totalWidth int) []string {
	availW := totalWidth - 2
	if availW < 20 {
		availW = 20
	}

	if m.ToastMsg != "" {
		return wrapFooterText("💡 "+m.ToastMsg, availW)
	}

	var tokens []string
	if m.ViewMode == ViewModeHub {
		tokens = []string{
			"[↑/↓] Traverse",
			"[Enter] Jump to Window",
			"[r] Refresh",
			"[1] Topics",
			"[t] Theme",
			"[Tab] Details",
			"[?] Help",
			"[q] Quit",
		}
	} else {
		archiveCmd := "[a] Archive"
		if itm := m.selectedItem(); itm != nil && (itm.InArchived || (itm.Topic != nil && itm.Topic.Status == topic.StatusArchived)) {
			archiveCmd = "[a] Restore"
		}
		tokens = []string{
			"[1/2] Topics/Hub",
			"[←/→] Collapse/Expand",
			"[Enter] Select/Expand/Resume",
			"[s] Launch",
			"[n] New Topic",
			archiveCmd,
			"[t] Theme",
			"[e] Edit",
			"[Tab] Pane",
			"[?] Help",
			"[q] Quit",
		}
	}

	var lines []string
	currLine := ""
	for _, tok := range tokens {
		if currLine == "" {
			currLine = tok
			continue
		}
		cand := currLine + "  " + tok
		if lipgloss.Width(cand) <= availW {
			currLine = cand
		} else {
			lines = append(lines, currLine)
			currLine = tok
		}
	}
	if currLine != "" {
		lines = append(lines, currLine)
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func wrapFooterText(text string, maxW int) []string {
	if maxW < 8 {
		maxW = 8
	}
	if lipgloss.Width(text) <= maxW {
		return []string{text}
	}
	var lines []string
	curr := ""
	for _, word := range strings.Fields(text) {
		if curr == "" {
			if lipgloss.Width(word) <= maxW {
				curr = word
				continue
			}
			chunk := ""
			for _, r := range word {
				cand := chunk + string(r)
				if lipgloss.Width(cand) > maxW && chunk != "" {
					lines = append(lines, chunk)
					chunk = string(r)
				} else {
					chunk = cand
				}
			}
			curr = chunk
			continue
		}
		cand := curr + " " + word
		if lipgloss.Width(cand) <= maxW {
			curr = cand
		} else {
			lines = append(lines, curr)
			if lipgloss.Width(word) <= maxW {
				curr = word
			} else {
				chunk := ""
				for _, r := range word {
					c2 := chunk + string(r)
					if lipgloss.Width(c2) > maxW && chunk != "" {
						lines = append(lines, chunk)
						chunk = string(r)
					} else {
						chunk = c2
					}
				}
				curr = chunk
			}
		}
	}
	if curr != "" {
		lines = append(lines, curr)
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func (m Model) renderFooter() string {
	lines := m.buildFooterLines(m.Width)
	rendered := make([]string, 0, len(lines))
	for _, line := range lines {
		rendered = append(rendered, theme.CommandBarStyle.Render(line))
	}
	return strings.Join(rendered, "\n")
}

func (m Model) renderHelpModal() string {
	var sb strings.Builder
	sb.WriteString(theme.RenderBannerLogo() + "\n\n")
	sb.WriteString(theme.TitleStyle.Render("KEYBOARD & WORKFLOW GUIDE") + "\n\n")
	sb.WriteString("Navigation & Unified Tree:\n")
	sb.WriteString("  [1 / 2 or H]   Switch between Topics Tree and Active Sessions Hub\n")
	sb.WriteString("  [↑/↓ or j/k]   Move selection in tree/hub or scroll preview\n")
	sb.WriteString("  [←/→ or h/l]   Collapse / Expand topic tree node\n")
	sb.WriteString("  [Enter]        Expand/collapse topic, resume session, or jump to live window\n")
	sb.WriteString("  [Tab]          Switch focus between Sidebar Tree and Markdown Preview\n")
	sb.WriteString("  [d / u]        Scroll preview down / up half-page\n\n")
	sb.WriteString("Quick Actions:\n")
	sb.WriteString("  [s]            Open AI Agent Launcher for selected topic\n")
	sb.WriteString("  [r]            Resume selected past AI session (🕒)\n")
	sb.WriteString("  [n]            Create a new Topic or Subtopic\n")
	sb.WriteString("  [t]            Cycle UI & Logo color theme (persisted in .watcher/theme)\n")
	sb.WriteString("  [e]            Open selected file or topic.md in editor\n")
	sb.WriteString("  [a]            Move to / Restore from Archived group\n")
	sb.WriteString("  [? / Esc]      Close this help guide\n")
	sb.WriteString("  [q / Ctrl+C]   Quit Watcher\n")

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.PrimaryViolet).
		Background(theme.SurfaceBg).
		Padding(1, 2).
		Width(68).
		Render(sb.String())

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box)
}
