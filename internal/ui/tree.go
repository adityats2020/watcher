package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui/theme"
)

// ItemType designates what a tree node represents.
type ItemType int

const (
	ItemTypeTopic ItemType = iota
	ItemTypeActionLaunch
	ItemTypeActionNewSubtopic
	ItemTypeActionArchive
	ItemTypeSessionsGroup
	ItemTypeSession
	ItemTypeFile
	ItemTypeArchivedGroup
	ItemTypeUntaggedGroup
	ItemTypeUntaggedSession
	ItemTypeActionOpenHub
	ItemTypeActionNewRoot
)

// SessionsGroupKey returns the ExpandedMap key for a topic's collapsible Sessions group.
func SessionsGroupKey(topicID string) string {
	return "__sessions__:" + topicID
}

// ArchivedGroupKey tracks the collapsed/expanded state of the 🗄️ Archived group in ExpandedMap.
const ArchivedGroupKey = "__archived__"

// UntaggedGroupKey tracks the collapsed/expanded state of the untagged sessions group in ExpandedMap.
const UntaggedGroupKey = "__untagged__"

// TreeItem represents a single visible line in the unified tree.
type TreeItem struct {
	Type          ItemType
	Topic         *topic.Topic
	IsSub         bool
	ParentID      string
	SessionRec    *session.SessionRecord
	FilePath      string
	FileName      string
	Depth         int
	Expanded      bool
	LiveSessions  int
	IsLiveSession bool
	ArchivedCount int
	InArchived    bool
}

// BuildUnifiedTree generates a unified tree containing topics, subtopics, sessions, files, archived group, and actions.
func BuildUnifiedTree(rootDir string, topics []*topic.Topic, expandedMap map[string]bool) []TreeItem {
	var items []TreeItem
	liveCounts := session.LiveSessionCounts(rootDir)

	var archivedRoots []*topic.Topic
	var archivedOrphanSubs []*topic.Topic

	for _, t := range topics {
		if t.Status == topic.StatusArchived {
			archivedRoots = append(archivedRoots, t)
			continue
		}

		// Collect any archived subtopics even if the open parent topic is collapsed
		for _, sub := range t.Subtopics {
			if sub.Status == topic.StatusArchived {
				archivedOrphanSubs = append(archivedOrphanSubs, sub)
			}
		}

		isExpanded := expandedMap[t.ID]
		live := liveCounts[t.ID]
		if !isExpanded {
			for _, sub := range t.Subtopics {
				if sub.Status != topic.StatusArchived {
					live += liveCounts[sub.ID]
				}
			}
		}
		items = append(items, TreeItem{
			Type:         ItemTypeTopic,
			Topic:        t,
			IsSub:        false,
			Depth:        0,
			Expanded:     isExpanded,
			LiveSessions: live,
		})

		if isExpanded {
			// 1. Quick Launch Agent Action
			items = append(items, TreeItem{
				Type:     ItemTypeActionLaunch,
				Topic:    t,
				Depth:    1,
				FileName: "🚀 Launch AI Session...",
			})

			// 2. Open Subtopics (archived subtopics are grouped under Archived)
			for _, sub := range t.Subtopics {
				if sub.Status == topic.StatusArchived {
					continue
				}
				isSubExpanded := expandedMap[sub.ID]
				items = append(items, TreeItem{
					Type:         ItemTypeTopic,
					Topic:        sub,
					IsSub:        true,
					ParentID:     t.ID,
					Depth:        1,
					Expanded:     isSubExpanded,
					LiveSessions: liveCounts[sub.ID],
				})

				if isSubExpanded {
					items = append(items, TreeItem{
						Type:     ItemTypeActionLaunch,
						Topic:    sub,
						Depth:    2,
						FileName: "🚀 Launch AI Session...",
					})
					// Subtopic sessions and files
					items = appendTopicChildrenInTree(rootDir, sub, 2, false, expandedMap, items)
					items = append(items, TreeItem{
						Type:     ItemTypeActionArchive,
						Topic:    sub,
						Depth:    2,
						FileName: "🗄️ Archive Topic",
					})
				}
			}

			// 3. Root Topic Sessions and Files
			items = appendTopicChildrenInTree(rootDir, t, 1, false, expandedMap, items)

			// 4. Quick New Subtopic & Archive Actions
			items = append(items, TreeItem{
				Type:     ItemTypeActionNewSubtopic,
				Topic:    t,
				Depth:    1,
				FileName: "➕ New Subtopic...",
			})
			items = append(items, TreeItem{
				Type:     ItemTypeActionArchive,
				Topic:    t,
				Depth:    1,
				FileName: "🗄️ Archive Topic",
			})
		}
	}

	// Collapsible Archived parent node containing archived root topics and archived subtopics
	totalArchived := len(archivedRoots) + len(archivedOrphanSubs)
	if totalArchived > 0 {
		archExpanded := expandedMap[ArchivedGroupKey]
		archivedLive := 0
		if !archExpanded {
			for _, t := range archivedRoots {
				archivedLive += liveCounts[t.ID]
				for _, sub := range t.Subtopics {
					archivedLive += liveCounts[sub.ID]
				}
			}
			for _, sub := range archivedOrphanSubs {
				archivedLive += liveCounts[sub.ID]
			}
		}

		items = append(items, TreeItem{
			Type:          ItemTypeArchivedGroup,
			Depth:         0,
			Expanded:      archExpanded,
			ArchivedCount: totalArchived,
			LiveSessions:  archivedLive,
			FileName:      fmt.Sprintf("🗄️ Archived (%d)", totalArchived),
		})

		if archExpanded {
			for _, t := range archivedRoots {
				isArchTopicExpanded := expandedMap[t.ID]
				live := liveCounts[t.ID]
				if !isArchTopicExpanded {
					for _, sub := range t.Subtopics {
						live += liveCounts[sub.ID]
					}
				}
				items = append(items, TreeItem{
					Type:         ItemTypeTopic,
					Topic:        t,
					IsSub:        false,
					InArchived:   true,
					Depth:        1,
					Expanded:     isArchTopicExpanded,
					LiveSessions: live,
				})

				if isArchTopicExpanded {
					items = append(items, TreeItem{
						Type:       ItemTypeActionLaunch,
						Topic:      t,
						InArchived: true,
						Depth:      2,
						FileName:   "🚀 Launch AI Session...",
					})
					for _, sub := range t.Subtopics {
						isSubExpanded := expandedMap[sub.ID]
						items = append(items, TreeItem{
							Type:         ItemTypeTopic,
							Topic:        sub,
							IsSub:        true,
							InArchived:   true,
							ParentID:     t.ID,
							Depth:        2,
							Expanded:     isSubExpanded,
							LiveSessions: liveCounts[sub.ID],
						})
						if isSubExpanded {
							items = append(items, TreeItem{
								Type:       ItemTypeActionLaunch,
								Topic:      sub,
								InArchived: true,
								Depth:      3,
								FileName:   "🚀 Launch AI Session...",
							})
							items = appendTopicChildrenInTree(rootDir, sub, 3, true, expandedMap, items)
							items = append(items, TreeItem{
								Type:       ItemTypeActionArchive,
								Topic:      sub,
								InArchived: true,
								Depth:      3,
								FileName:   "↩️ Restore Topic",
							})
						}
					}
					items = appendTopicChildrenInTree(rootDir, t, 2, true, expandedMap, items)
					items = append(items, TreeItem{
						Type:       ItemTypeActionArchive,
						Topic:      t,
						InArchived: true,
						Depth:      2,
						FileName:   "↩️ Restore Topic",
					})
				}
			}

			for _, sub := range archivedOrphanSubs {
				isSubExpanded := expandedMap[sub.ID]
				items = append(items, TreeItem{
					Type:         ItemTypeTopic,
					Topic:        sub,
					IsSub:        true,
					InArchived:   true,
					ParentID:     sub.ParentTopic,
					Depth:        1,
					Expanded:     isSubExpanded,
					LiveSessions: liveCounts[sub.ID],
				})
				if isSubExpanded {
					items = append(items, TreeItem{
						Type:       ItemTypeActionLaunch,
						Topic:      sub,
						InArchived: true,
						Depth:      2,
						FileName:   "🚀 Launch AI Session...",
					})
					items = appendTopicChildrenInTree(rootDir, sub, 2, true, expandedMap, items)
					items = append(items, TreeItem{
						Type:       ItemTypeActionArchive,
						Topic:      sub,
						InArchived: true,
						Depth:      2,
						FileName:   "↩️ Restore Topic",
					})
				}
			}
		}
	}

	// Untagged / ad-hoc sessions (detected outside Watcher topics)
	if strays, err := session.DetectStraySessions(rootDir); err == nil && len(strays) > 0 {
		isUntaggedExpanded := expandedMap[UntaggedGroupKey]
		items = append(items, TreeItem{
			Type:          ItemTypeUntaggedGroup,
			Depth:         0,
			Expanded:      isUntaggedExpanded,
			ArchivedCount: len(strays),
			FileName:      fmt.Sprintf("💬 Untagged Sessions (%d)", len(strays)),
		})
		if isUntaggedExpanded {
			for i := len(strays) - 1; i >= 0; i-- {
				p := strays[i]
				base := strings.TrimSuffix(filepath.Base(p), ".jsonl")
				if len(base) > 12 {
					base = base[:12]
				}
				ts := "untagged"
				if info, statErr := os.Stat(p); statErr == nil {
					ts = info.ModTime().Local().Format("Jan 02 15:04")
				}
				items = append(items, TreeItem{
					Type:     ItemTypeUntaggedSession,
					Depth:    1,
					FilePath: p,
					FileName: fmt.Sprintf("🕒 %s (untagged, %s)", ts, base),
				})
			}
		}
	}

	// Direct tree actions: Open Active Sessions Hub & Create New Topic
	totalLive := 0
	for _, c := range liveCounts {
		totalLive += c
	}
	hubActionLabel := "⚡ Open Active Sessions Hub..."
	if totalLive > 0 {
		hubActionLabel = fmt.Sprintf("⚡ Open Active Sessions Hub (%d live)...", totalLive)
	}
	items = append(items, TreeItem{
		Type:         ItemTypeActionOpenHub,
		Depth:        0,
		LiveSessions: totalLive,
		FileName:     hubActionLabel,
	})
	items = append(items, TreeItem{
		Type:     ItemTypeActionNewRoot,
		Depth:    0,
		FileName: "➕ Create New Topic...",
	})

	return items
}

func appendTopicChildrenInTree(rootDir string, t *topic.Topic, depth int, inArchived bool, expandedMap map[string]bool, items []TreeItem) []TreeItem {
	// Sessions from sessions.jsonl — collapsed by default under a collapsible "🕒 Sessions (N)" node
	records, _ := session.ListSessions(rootDir, t.ID)
	if len(records) > 0 {
		liveMap := session.LiveSessionMap(rootDir)
		liveInGroup := 0
		for _, rec := range records {
			if _, isLive := liveMap[rec.SessionID]; isLive {
				liveInGroup++
			}
		}
		sessExpanded := expandedMap[SessionsGroupKey(t.ID)]
		items = append(items, TreeItem{
			Type:          ItemTypeSessionsGroup,
			Topic:         t,
			InArchived:    inArchived,
			Depth:         depth,
			Expanded:      sessExpanded,
			ArchivedCount: len(records),
			LiveSessions:  liveInGroup,
			FileName:      fmt.Sprintf("🕒 Sessions (%d)", len(records)),
		})
		if sessExpanded {
			for i := len(records) - 1; i >= 0; i-- {
				rec := records[i]
				turns := rec.Turns
				if turns == 0 && len(rec.Messages) > 0 {
					turns = len(rec.Messages)
				}
				_, isLive := liveMap[rec.SessionID]
				items = append(items, TreeItem{
					Type:          ItemTypeSession,
					Topic:         t,
					InArchived:    inArchived,
					SessionRec:    &rec,
					Depth:         depth + 1,
					IsLiveSession: isLive,
					FileName:      fmt.Sprintf("🕒 %s (%s, %d turns)", rec.StartedAt.Local().Format("Jan 02 15:04"), rec.Agent, turns),
				})
			}
		}
	}

	// Topic Directory Files (topic.md, sessions.jsonl, etc.)
	dir := filepath.Dir(t.FilePath)
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			items = append(items, TreeItem{
				Type:       ItemTypeFile,
				Topic:      t,
				InArchived: inArchived,
				FilePath:   filepath.Join(dir, e.Name()),
				FileName:   "📄 " + e.Name(),
				Depth:      depth,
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
		if item.LiveSessions > 0 {
			if width >= 32 {
				liveText := "● LIVE"
				if item.LiveSessions > 1 {
					liveText = fmt.Sprintf("● %d LIVE", item.LiveSessions)
				}
				statusBadge = lipgloss.NewStyle().Foreground(theme.MintActive).Bold(true).Render(liveText)
			} else {
				statusBadge = lipgloss.NewStyle().Foreground(theme.MintActive).Bold(true).Render("●")
			}
		}

		chks := len(item.Topic.Checkpoints)
		var right string
		if statusBadge != "" {
			right = fmt.Sprintf("⚡ %d  %s", chks, statusBadge)
		} else {
			right = lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(fmt.Sprintf("⚡ %d", chks))
		}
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
			return theme.SelectedRowStyle.Render("❯" + row + " ")
		}
		if item.InArchived && item.LiveSessions == 0 {
			return lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(" " + row + " ")
		}
		return theme.UnselectedRowStyle.Render(" " + row + " ")

	case ItemTypeArchivedGroup, ItemTypeUntaggedGroup, ItemTypeSessionsGroup:
		arrow := "▶ "
		if item.Expanded {
			arrow = "▼ "
		}
		left := indent + arrow + item.FileName
		var right string
		if item.LiveSessions > 0 {
			liveText := "● LIVE"
			if item.LiveSessions > 1 {
				liveText = fmt.Sprintf("● %d LIVE", item.LiveSessions)
			}
			if width < 32 {
				liveText = "●"
			}
			right = lipgloss.NewStyle().Foreground(theme.MintActive).Bold(true).Render(liveText)
		}
		row := left
		if right != "" {
			space := width - lipgloss.Width(left) - lipgloss.Width(right) - 2
			if space < 1 {
				space = 1
			}
			row = left + strings.Repeat(" ", space) + right
		} else if isSelected {
			if pad := width - 2 - lipgloss.Width(left); pad > 0 {
				row = left + strings.Repeat(" ", pad)
			}
		}
		if isSelected {
			return theme.SelectedRowStyle.Render("❯" + row + " ")
		}
		return lipgloss.NewStyle().Foreground(theme.SlateMuted).Render(" " + row + " ")

	case ItemTypeActionLaunch, ItemTypeActionOpenHub:
		return renderLeafTreeItem(indent, item.FileName, lipgloss.NewStyle().Foreground(theme.ElectricCyan).Bold(true), isSelected, width)

	case ItemTypeActionNewSubtopic, ItemTypeActionNewRoot, ItemTypeActionArchive:
		return renderLeafTreeItem(indent, item.FileName, lipgloss.NewStyle().Foreground(theme.SlateMuted), isSelected, width)

	case ItemTypeSession, ItemTypeUntaggedSession:
		sessionStyle := lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Dark: "#94A3B8", Light: "#475569"})
		if item.IsLiveSession {
			return renderLiveSessionTreeItem(indent, item.FileName, sessionStyle, isSelected, width)
		}
		return renderLeafTreeItem(indent, item.FileName, sessionStyle, isSelected, width)

	case ItemTypeFile:
		fileStyle := lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Dark: "#94A3B8", Light: "#475569"})
		return renderLeafTreeItem(indent, item.FileName, fileStyle, isSelected, width)
	}

	return ""
}

func renderLeafTreeItem(indent, text string, style lipgloss.Style, isSelected bool, width int) string {
	label := indent + "  " + text
	maxLabelW := width - 2
	if maxLabelW < 4 {
		maxLabelW = 4
	}
	if lipgloss.Width(label) > maxLabelW {
		runes := []rune(label)
		for len(runes) > 1 && lipgloss.Width(string(runes)+"..") > maxLabelW {
			runes = runes[:len(runes)-1]
		}
		label = string(runes) + ".."
	}
	if isSelected {
		pad := maxLabelW - lipgloss.Width(label)
		if pad < 0 {
			pad = 0
		}
		return theme.SelectedRowStyle.Render("❯" + label + strings.Repeat(" ", pad) + " ")
	}
	return style.Render(" " + label + " ")
}

func renderLiveSessionTreeItem(indent, text string, style lipgloss.Style, isSelected bool, width int) string {
	liveText := "● LIVE"
	if width < 32 {
		liveText = "●"
	}
	right := lipgloss.NewStyle().Foreground(theme.MintActive).Bold(true).Render(liveText)
	rightW := lipgloss.Width(right)

	label := indent + "  " + text
	maxLabelW := width - rightW - 3
	if maxLabelW < 4 {
		maxLabelW = 4
	}
	if lipgloss.Width(label) > maxLabelW {
		runes := []rune(label)
		for len(runes) > 1 && lipgloss.Width(string(runes)+"..") > maxLabelW {
			runes = runes[:len(runes)-1]
		}
		label = string(runes) + ".."
	}

	space := width - lipgloss.Width(label) - rightW - 2
	if space < 1 {
		space = 1
	}

	if isSelected {
		row := label + strings.Repeat(" ", space) + liveText
		return theme.SelectedRowStyle.Render("❯" + row + " ")
	}
	return style.Render(" "+label+strings.Repeat(" ", space)) + right + style.Render(" ")
}
