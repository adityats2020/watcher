package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/watcher-org/watcher/internal/session"
	"github.com/watcher-org/watcher/internal/topic"
	"github.com/watcher-org/watcher/internal/ui/theme"
)

// ItemType designates what a tree node represents.
type ItemType int

const (
	ItemTypeTopic ItemType = iota
	ItemTypeActionLaunch
	ItemTypeActionNewSubtopic
	ItemTypeSession
	ItemTypeFile
	ItemTypeActionNewRoot
)

// TreeItem represents a single visible line in the unified tree.
type TreeItem struct {
	Type       ItemType
	Topic      *topic.Topic
	IsSub      bool
	ParentID   string
	SessionRec *session.SessionRecord
	FilePath   string
	FileName   string
	Depth      int
	Expanded   bool
}

// BuildUnifiedTree generates a unified tree containing topics, subtopics, sessions, files, and actions.
func BuildUnifiedTree(rootDir string, topics []*topic.Topic, expandedMap map[string]bool) []TreeItem {
	var items []TreeItem

	for _, t := range topics {
		isExpanded := expandedMap[t.ID]
		items = append(items, TreeItem{
			Type:     ItemTypeTopic,
			Topic:    t,
			IsSub:    false,
			Depth:    0,
			Expanded: isExpanded,
		})

		if isExpanded {
			// 1. Quick Launch Agent Action
			items = append(items, TreeItem{
				Type:     ItemTypeActionLaunch,
				Topic:    t,
				Depth:    1,
				FileName: "🚀 Launch AI Session...",
			})

			// 2. Subtopics
			for _, sub := range t.Subtopics {
				isSubExpanded := expandedMap[sub.ID]
				items = append(items, TreeItem{
					Type:     ItemTypeTopic,
					Topic:    sub,
					IsSub:    true,
					ParentID: t.ID,
					Depth:    1,
					Expanded: isSubExpanded,
				})

				if isSubExpanded {
					items = append(items, TreeItem{
						Type:     ItemTypeActionLaunch,
						Topic:    sub,
						Depth:    2,
						FileName: "🚀 Launch AI Session...",
					})
					// Subtopic sessions and files
					items = appendTopicChildren(rootDir, sub, 2, items)
				}
			}

			// 3. Root Topic Sessions and Files
			items = appendTopicChildren(rootDir, t, 1, items)

			// 4. Quick New Subtopic Action
			items = append(items, TreeItem{
				Type:     ItemTypeActionNewSubtopic,
				Topic:    t,
				Depth:    1,
				FileName: "➕ New Subtopic...",
			})
		}
	}

	// Bottom action to create a new root topic
	items = append(items, TreeItem{
		Type:     ItemTypeActionNewRoot,
		Depth:    0,
		FileName: "➕ Create New Topic...",
	})

	return items
}

func appendTopicChildren(rootDir string, t *topic.Topic, depth int, items []TreeItem) []TreeItem {
	// Sessions from sessions.jsonl
	records, _ := session.ListSessions(rootDir, t.ID)
	for i := len(records) - 1; i >= 0; i-- {
		rec := records[i]
		turns := rec.Turns
		if turns == 0 && len(rec.Messages) > 0 {
			turns = len(rec.Messages)
		}
		items = append(items, TreeItem{
			Type:       ItemTypeSession,
			Topic:      t,
			SessionRec: &rec,
			Depth:      depth,
			FileName:   fmt.Sprintf("🕒 %s (%s, %d turns)", rec.StartedAt.Local().Format("Jan 02 15:04"), rec.Agent, turns),
		})
	}

	// Topic Directory Files (topic.md, sessions.jsonl, etc.)
	dir := filepath.Dir(t.FilePath)
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			items = append(items, TreeItem{
				Type:     ItemTypeFile,
				Topic:    t,
				FilePath: filepath.Join(dir, e.Name()),
				FileName: "📄 " + e.Name(),
				Depth:    depth,
			})
		}
	}

	return items
}

// RenderTreeItem formats a tree item for terminal display without line wrapping.
func RenderTreeItem(item TreeItem, isSelected bool, width int) string {
	if width < 15 {
		width = 15
	}

	indent := strings.Repeat("  ", item.Depth)

	switch item.Type {
	case ItemTypeTopic:
		arrow := "▶ "
		if item.Expanded {
			arrow = "▼ "
		}
		glyph := "📁 "
		if item.IsSub {
			glyph = "↳ 📁 "
		}

		var statusBadge string
		if width >= 32 {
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

		prefix := indent + arrow + glyph
		prefixW := lipgloss.Width(prefix)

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

	case ItemTypeActionLaunch:
		label := indent + "  " + item.FileName
		style := lipgloss.NewStyle().Foreground(theme.ElectricCyan)
		if isSelected {
			return theme.SelectedRowStyle.Render(" " + label + " ")
		}
		return style.Render(" " + label + " ")

	case ItemTypeActionNewSubtopic, ItemTypeActionNewRoot:
		label := indent + "  " + item.FileName
		style := lipgloss.NewStyle().Foreground(theme.SlateMuted)
		if isSelected {
			return theme.SelectedRowStyle.Render(" " + label + " ")
		}
		return style.Render(" " + label + " ")

	case ItemTypeSession:
		label := indent + "  " + item.FileName
		style := lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Dark: "#A5B4FC", Light: "#4338CA"})
		if isSelected {
			return theme.SelectedRowStyle.Render(" " + label + " ")
		}
		return style.Render(" " + label + " ")

	case ItemTypeFile:
		label := indent + "  " + item.FileName
		style := lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Dark: "#94A3B8", Light: "#475569"})
		if isSelected {
			return theme.SelectedRowStyle.Render(" " + label + " ")
		}
		return style.Render(" " + label + " ")
	}

	return ""
}
