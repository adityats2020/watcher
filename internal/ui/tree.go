package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/watcher-org/watcher/internal/topic"
	"github.com/watcher-org/watcher/internal/ui/theme"
)

// TreeItem represents a flattened row in the visible topic tree.
type TreeItem struct {
	Topic     *topic.Topic
	IsSub     bool
	ParentID  string
	Collapsed bool
}

// BuildFlatTree flattens a hierarchy of topics into visible lines.
func BuildFlatTree(topics []*topic.Topic, collapsedMap map[string]bool) []TreeItem {
	var items []TreeItem
	for _, t := range topics {
		items = append(items, TreeItem{
			Topic:     t,
			IsSub:     false,
			Collapsed: collapsedMap[t.ID],
		})
		if !collapsedMap[t.ID] {
			for _, sub := range t.Subtopics {
				items = append(items, TreeItem{
					Topic:    sub,
					IsSub:    true,
					ParentID: t.ID,
				})
			}
		}
	}
	return items
}

// RenderTreeItem formats a tree item for terminal display without wrapping.
func RenderTreeItem(item TreeItem, isSelected bool, width int) string {
	if width < 15 {
		width = 15
	}

	indent := ""
	glyph := "📁 "
	if item.IsSub {
		indent = "  ├─ ↳ "
		glyph = ""
	} else if item.Collapsed {
		glyph = "▶ "
	}

	// Status icon / badge
	var statusBadge string
	if width >= 30 {
		switch item.Topic.Status {
		case topic.StatusActive:
			statusBadge = lipgloss.NewStyle().Foreground(theme.MintActive).Bold(true).Render("● ACTIVE")
		case topic.StatusPaused:
			statusBadge = lipgloss.NewStyle().Foreground(theme.AmberPending).Bold(true).Render("⏸ PAUSED")
		case topic.StatusArchived:
			statusBadge = lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("◌ ARCHIVED")
		default:
			statusBadge = string(item.Topic.Status)
		}
	} else {
		switch item.Topic.Status {
		case topic.StatusActive:
			statusBadge = lipgloss.NewStyle().Foreground(theme.MintActive).Bold(true).Render("●")
		case topic.StatusPaused:
			statusBadge = lipgloss.NewStyle().Foreground(theme.AmberPending).Bold(true).Render("⏸")
		case topic.StatusArchived:
			statusBadge = lipgloss.NewStyle().Foreground(theme.SlateMuted).Render("◌")
		default:
			statusBadge = "●"
		}
	}

	chks := len(item.Topic.Checkpoints)
	right := fmt.Sprintf("⚡ %d  %s", chks, statusBadge)
	rightW := lipgloss.Width(right)

	prefix := indent + glyph
	prefixW := lipgloss.Width(prefix)

	// Available space for the title
	availTitleW := width - prefixW - rightW - 3
	title := item.Topic.DisplayTitle()
	if availTitleW < 4 {
		availTitleW = 4
	}

	if lipgloss.Width(title) > availTitleW {
		runes := []rune(title)
		if len(runes) > availTitleW-2 && availTitleW > 2 {
			title = string(runes[:availTitleW-2]) + ".."
		}
	}

	left := prefix + title
	leftW := lipgloss.Width(left)

	space := width - leftW - rightW - 2
	if space < 1 {
		space = 1
	}

	row := left + strings.Repeat(" ", space) + right

	if isSelected {
		return theme.SelectedRowStyle.Render(" " + row + " ")
	}
	return theme.UnselectedRowStyle.Render(" " + row + " ")
}
