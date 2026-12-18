package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/adityats2020/watcher/internal/hub"
	"github.com/adityats2020/watcher/internal/ui/theme"
)

// ViewMode selects the active left-sidebar sub-view in the Watcher TUI.
type ViewMode int

const (
	ViewModeTopics ViewMode = iota
	ViewModeHub
)

type hubRefreshMsg struct {
	sessions []hub.ActiveSession
	at       time.Time
}

func fetchHubSessionsCmd(rootDir string) tea.Cmd {
	return func() tea.Msg {
		sessions := hub.CollectActiveSessions(rootDir, hub.CollectOptions{
			IncludeGlobalHomeStates: true,
		})
		return hubRefreshMsg{
			sessions: sessions,
			at:       time.Now().UTC(),
		}
	}
}

// renderViewSubMenu renders the compact sub-menu bar to switch between Topics and Session Hub.
func (m Model) renderViewSubMenu(width int) string {
	permCount, askCount := 0, 0
	for _, s := range m.HubSessions {
		switch s.State {
		case hub.StatePermission:
			permCount++
		case hub.StateQuestion:
			askCount++
		}
	}

	hubLabel := fmt.Sprintf("[2] ⚡ Hub (%d)", len(m.HubSessions))
	if permCount > 0 {
		hubLabel = fmt.Sprintf("[2] 🔐 Hub (%d!)", len(m.HubSessions))
	} else if askCount > 0 {
		hubLabel = fmt.Sprintf("[2] ❓ Hub (%d)", len(m.HubSessions))
	}
	topicsLabel := "[1] 📁 Topics"

	activeStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(theme.ElectricCyan).
		Background(theme.ActiveRow).
		Padding(0, 1)

	inactiveStyle := lipgloss.NewStyle().
		Foreground(theme.SlateMuted).
		Padding(0, 1)

	var tTab, hTab string
	if m.ViewMode == ViewModeTopics {
		tTab = activeStyle.Render(topicsLabel)
		hStyle := inactiveStyle
		if permCount > 0 {
			hStyle = hStyle.Foreground(theme.RoseDanger).Bold(true)
		} else if askCount > 0 {
			hStyle = hStyle.Foreground(theme.AmberPending).Bold(true)
		}
		hTab = hStyle.Render(hubLabel)
	} else {
		tTab = inactiveStyle.Render(topicsLabel)
		hStyle := activeStyle
		if permCount > 0 {
			hStyle = hStyle.Foreground(theme.RoseDanger)
		} else if askCount > 0 {
			hStyle = hStyle.Foreground(theme.AmberPending)
		}
		hTab = hStyle.Render(hubLabel)
	}

	sep := lipgloss.NewStyle().Foreground(theme.BorderInactive).Render(" │ ")
	bar := tTab + sep + hTab
	if lipgloss.Width(bar) > width-2 && width > 18 {
		if m.ViewMode == ViewModeTopics {
			tTab = activeStyle.Render("[1] Topics")
			hTab = inactiveStyle.Render(fmt.Sprintf("[2] Hub(%d)", len(m.HubSessions)))
		} else {
			tTab = inactiveStyle.Render("[1] Topics")
			hTab = activeStyle.Render(fmt.Sprintf("[2] Hub(%d)", len(m.HubSessions)))
		}
		bar = tTab + " " + hTab
	}
	return bar
}

// buildHubDisplayLines flattens State -> Topic -> Session groups into visual lines
// and returns the line slice plus the [startLine, endLine] range for the selected session.
func (m Model) buildHubDisplayLines(availW int) (lines []string, selStart, selEnd int) {
	groups := hub.GroupSessionsByStateAndTopic(m.HubSessions)
	selStart, selEnd = -1, -1
	sessIdx := 0

	for gIdx, sg := range groups {
		if gIdx > 0 {
			lines = append(lines, "")
		}

		// Count total sessions in this state bucket
		stateTotal := 0
		for _, tg := range sg.Topics {
			stateTotal += len(tg.Sessions)
		}

		stateColor := stateAccentColor(sg.State)
		stateHdr := lipgloss.NewStyle().
			Bold(true).
			Foreground(stateColor).
			Render(fmt.Sprintf("%s %s (%d)", sg.State.Icon(), strings.ToUpper(sg.State.LongLabel()), stateTotal))
		stateHdrLine := len(lines)
		lines = append(lines, stateHdr)

		for _, tg := range sg.Topics {
			topicGlyph := "📁"
			if tg.TopicID == "" {
				topicGlyph = "💬"
			}
			topicText := fmt.Sprintf(" %s %s (%d)", topicGlyph, truncateDisplayWidth(tg.Label, max(10, availW-10)), len(tg.Sessions))
			topicHdr := lipgloss.NewStyle().
				Foreground(theme.SlateMuted).
				Bold(true).
				Render(topicText)
			topicHdrLine := len(lines)
			lines = append(lines, topicHdr)

			for _, sess := range tg.Sessions {
				isSel := sessIdx == m.HubSelectedIdx
				card := RenderHubSessionCard(sess, isSel, availW)
				cardLines := strings.Split(card, "\n")
				if isSel {
					// Include the topic header (and state header if first topic in state) so group context stays visible
					if topicHdrLine == stateHdrLine+1 && len(lines) == topicHdrLine+1 {
						selStart = stateHdrLine
					} else if len(lines) == topicHdrLine+1 {
						selStart = topicHdrLine
					} else {
						selStart = len(lines)
					}
					selEnd = len(lines) + len(cardLines) - 1
				}
				lines = append(lines, cardLines...)
				sessIdx++
			}
		}
	}
	return lines, selStart, selEnd
}

func stateAccentColor(s hub.SessionState) lipgloss.AdaptiveColor {
	switch s {
	case hub.StatePermission:
		return theme.RoseDanger
	case hub.StateQuestion:
		return theme.AmberPending
	case hub.StateWorking:
		return theme.ElectricCyan
	default:
		return theme.SlateMuted
	}
}

// renderHubContent renders the live, state-and-topic-grouped Active Sessions Hub in the left panel.
func (m Model) renderHubContent(width, height int) string {
	var sb strings.Builder
	availW := width - 4
	if availW < 16 {
		availW = 16
	}

	sb.WriteString(m.renderViewSubMenu(width) + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(theme.BorderInactive).Render(strings.Repeat("─", max(10, availW))) + "\n")

	permCount, askCount, workCount, idleCount := 0, 0, 0, 0
	for _, s := range m.HubSessions {
		switch s.State {
		case hub.StatePermission:
			permCount++
		case hub.StateQuestion:
			askCount++
		case hub.StateWorking:
			workCount++
		default:
			idleCount++
		}
	}

	pulseGlyph := "●"
	if !m.CursorBlink {
		pulseGlyph = "○"
	}
	liveBadge := lipgloss.NewStyle().Foreground(theme.MintActive).Bold(true).Render(pulseGlyph + " LIVE")
	titleLeft := lipgloss.NewStyle().Bold(true).Foreground(theme.ElectricCyan).Render(fmt.Sprintf("⚡ ACTIVE SESSIONS HUB (%d)", len(m.HubSessions)))
	titleSpace := availW - lipgloss.Width(titleLeft) - lipgloss.Width(liveBadge)
	if titleSpace >= 1 {
		sb.WriteString(titleLeft + strings.Repeat(" ", titleSpace) + liveBadge + "\n")
	} else {
		sb.WriteString(titleLeft + "\n")
	}

	summaryParts := []string{
		lipgloss.NewStyle().Foreground(theme.RoseDanger).Render(fmt.Sprintf("🔐%d", permCount)),
		lipgloss.NewStyle().Foreground(theme.AmberPending).Render(fmt.Sprintf("❓%d", askCount)),
		lipgloss.NewStyle().Foreground(theme.ElectricCyan).Render(fmt.Sprintf("⚙%d", workCount)),
		lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(fmt.Sprintf("💤%d", idleCount)),
	}
	summaryLine := strings.Join(summaryParts, "  ")
	if !m.HubLastUpdated.IsZero() && availW >= 34 {
		tsStr := lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("↻ " + m.HubLastUpdated.Local().Format("15:04:05"))
		sp := availW - lipgloss.Width(summaryLine) - lipgloss.Width(tsStr)
		if sp >= 1 {
			summaryLine += strings.Repeat(" ", sp) + tsStr
		}
	}
	sb.WriteString(summaryLine + "\n\n")

	if len(m.HubSessions) == 0 {
		empty := lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(
			"No active AI sessions detected.\n\n" +
				"• Hub updates live as sessions start or change state.\n" +
				"• Press [1] to switch to Topics and launch a session.\n" +
				"• Run `watcher install --global` to track standalone\n" +
				"  Claude / Gemini / Agy sessions automatically.\n" +
				"• Press [r] to refresh now.",
		)
		sb.WriteString(empty)
		return sb.String()
	}

	headerLines := 5
	visibleRows := height - headerLines
	if visibleRows < 2 {
		visibleRows = 2
	}

	lines, _, _ := m.buildHubDisplayLines(availW)
	start := m.HubScrollOffset
	if start < 0 {
		start = 0
	}
	if start >= len(lines) {
		start = max(0, len(lines)-visibleRows)
	}
	end := start + visibleRows
	if end > len(lines) {
		end = len(lines)
	}

	for i := start; i < end; i++ {
		sb.WriteString(lines[i] + "\n")
	}

	return sb.String()
}

// RenderHubSessionCard renders a 2-line priority-badged session row with ANSI-safe width clamping.
func RenderHubSessionCard(sess hub.ActiveSession, isSelected bool, width int) string {
	if width < 16 {
		width = 16
	}

	badgeColor := stateAccentColor(sess.State)
	badgeText := fmt.Sprintf("%s %s", sess.State.Icon(), sess.State.Label())
	badgeStyled := lipgloss.NewStyle().Foreground(badgeColor).Bold(true).Render(badgeText)
	winRight := ""
	if sess.WindowHint != "" && width >= 30 {
		winRight = truncateDisplayWidth(sess.WindowHint, 16)
	}

	// Line 1: [cursor] [badge] [agent · topic/cwd]   [windowHint]
	name := sess.DisplayName()
	rightW := 0
	if winRight != "" {
		rightW = lipgloss.Width(winRight) + 2
	}
	prefixW := 2 + lipgloss.Width(badgeText) + 2
	availNameW := width - prefixW - rightW - 1
	if availNameW < 6 {
		availNameW = 6
		winRight = ""
		rightW = 0
	}
	name = truncateDisplayWidth(name, availNameW)

	// Line 2: indented detail string (permission / question / running cmd / idle status)
	detailPrefix := "   ↳ "
	availDetailW := width - lipgloss.Width(detailPrefix) - 1
	if availDetailW < 8 {
		availDetailW = 8
	}
	detail := truncateDisplayWidth(sess.Detail, availDetailW)

	if isSelected {
		l1Plain := fmt.Sprintf("❯ %s  %s", badgeText, name)
		if winRight != "" {
			space := width - lipgloss.Width(l1Plain) - lipgloss.Width(winRight) - 1
			if space < 1 {
				space = 1
			}
			l1Plain += strings.Repeat(" ", space) + winRight
		}
		if pad := width - lipgloss.Width(l1Plain); pad > 0 {
			l1Plain += strings.Repeat(" ", pad)
		}

		l2Plain := detailPrefix + detail
		if pad := width - lipgloss.Width(l2Plain); pad > 0 {
			l2Plain += strings.Repeat(" ", pad)
		}
		return theme.SelectedRowStyle.Render(l1Plain) + "\n" + theme.SelectedRowStyle.Render(l2Plain)
	}

	l1Left := fmt.Sprintf("  %s  %s", badgeStyled, theme.UnselectedRowStyle.Render(name))
	var line1 string
	if winRight != "" {
		winStyled := lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(winRight)
		space := width - lipgloss.Width(l1Left) - lipgloss.Width(winStyled) - 1
		if space < 1 {
			space = 1
		}
		line1 = l1Left + strings.Repeat(" ", space) + winStyled
	} else {
		line1 = l1Left
	}

	detailStyle := lipgloss.NewStyle().Foreground(theme.SlateMuted)
	if sess.State == hub.StatePermission {
		detailStyle = lipgloss.NewStyle().Foreground(theme.RoseDanger)
	} else if sess.State == hub.StateQuestion {
		detailStyle = lipgloss.NewStyle().Foreground(theme.AmberPending)
	}
	line2 := detailStyle.Render(detailPrefix + detail)

	return line1 + "\n" + line2
}

func truncateDisplayWidth(s string, maxW int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if maxW < 4 || lipgloss.Width(s) <= maxW {
		return s
	}
	runes := []rune(s)
	for len(runes) > 1 && lipgloss.Width(string(runes)+"..") > maxW {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + ".."
}

func (m *Model) refreshHubSessions() {
	sessions := hub.CollectActiveSessions(m.RootDir, hub.CollectOptions{
		IncludeGlobalHomeStates: true,
	})
	m.applyHubSessions(sessions, time.Now().UTC())
}

func (m *Model) applyHubSessions(sessions []hub.ActiveSession, at time.Time) {
	prevID := ""
	if m.HubSelectedIdx >= 0 && m.HubSelectedIdx < len(m.HubSessions) {
		prevID = m.HubSessions[m.HubSelectedIdx].ID
	}

	m.HubSessions = sessions
	if !at.IsZero() {
		m.HubLastUpdated = at
	}

	if len(m.HubSessions) == 0 {
		m.HubSelectedIdx = 0
		m.HubScrollOffset = 0
		return
	}

	// Keep selection anchored on the same session ID as its status moves across groups
	if prevID != "" {
		for i, s := range m.HubSessions {
			if s.ID == prevID {
				m.HubSelectedIdx = i
				m.adjustHubScroll()
				return
			}
		}
	}
	if m.HubSelectedIdx >= len(m.HubSessions) {
		m.HubSelectedIdx = len(m.HubSessions) - 1
	}
	if m.HubSelectedIdx < 0 {
		m.HubSelectedIdx = 0
	}
	m.adjustHubScroll()
}

func (m *Model) adjustHubScroll() {
	bodyHeight := m.computeBodyHeight()
	visibleRows := bodyHeight - 5
	if visibleRows < 2 {
		visibleRows = 2
	}

	treeWidth := m.Width * 36 / 100
	if treeWidth < 34 {
		treeWidth = 34
	}
	availW := treeWidth - 4
	if availW < 16 {
		availW = 16
	}

	lines, selStart, selEnd := m.buildHubDisplayLines(availW)
	if selStart < 0 {
		m.HubScrollOffset = 0
		return
	}

	if selStart < m.HubScrollOffset {
		m.HubScrollOffset = selStart
	} else if selEnd >= m.HubScrollOffset+visibleRows {
		m.HubScrollOffset = selEnd - visibleRows + 1
	}
	if maxScroll := len(lines) - visibleRows; maxScroll >= 0 && m.HubScrollOffset > maxScroll {
		m.HubScrollOffset = maxScroll
	}
	if m.HubScrollOffset < 0 {
		m.HubScrollOffset = 0
	}
}
