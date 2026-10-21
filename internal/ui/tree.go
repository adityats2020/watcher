package ui

import (
	"fmt"
	"strings"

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

// RenderTreeItem formats a tree item for terminal display.
func RenderTreeItem(item TreeItem, isSelected bool, width int) string {
	indent := ""
	glyph := "▼ 📁 "
	if item.IsSub {
		indent = "  ├─ ↳ "
		glyph = ""
	} else if item.Collapsed {
		glyph = "▶ 📁 "
	}

	title := item.Topic.DisplayTitle()
	chks := len(item.Topic.Checkpoints)

	// Status badge
	var statusBadge string
	switch item.Topic.Status {
	case topic.StatusActive:
		statusBadge = theme.ActivePill.Render("● ACTIVE")
	case topic.StatusPaused:
		statusBadge = theme.PausedPill.Render("⏸ PAUSED")
	case topic.StatusArchived:
		statusBadge = theme.ArchivedPill.Render("◌ ARCHIVED")
	default:
		statusBadge = string(item.Topic.Status)
	}

	left := fmt.Sprintf("%s%s%s", indent, glyph, title)
	right := fmt.Sprintf("⚡ %d  %s", chks, statusBadge)

	// Pad between left and right
	space := width - len(left) - len(right) - 4
	if space < 1 {
		space = 1
	}

	row := fmt.Sprintf("%s%s%s", left, strings.Repeat(" ", space), right)

	if isSelected {
		return theme.SelectedRowStyle.Width(width).Render(" " + row)
	}
	return theme.UnselectedRowStyle.Width(width).Render(" " + row)
}
