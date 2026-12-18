package ui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui"
)

func TestBuildUnifiedTree(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-unified-tree-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	now := time.Now().UTC()
	rootTopicDir := filepath.Join(tempDir, ".watcher", "topics", "auth-system")
	_ = os.MkdirAll(rootTopicDir, 0755)
	rootTopicFile := filepath.Join(rootTopicDir, "topic.md")
	_ = os.WriteFile(rootTopicFile, []byte("# Auth"), 0644)

	subTopicDir := filepath.Join(tempDir, ".watcher", "topics", "oauth-provider")
	_ = os.MkdirAll(subTopicDir, 0755)
	subTopicFile := filepath.Join(subTopicDir, "topic.md")
	_ = os.WriteFile(subTopicFile, []byte("# OAuth"), 0644)

	sub := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:          "oauth-provider",
			Title:       "OAuth2 Provider",
			Status:      topic.StatusActive,
			ParentTopic: "auth-system",
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		FilePath: subTopicFile,
	}

	root := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:        "auth-system",
			Title:     "Authentication System",
			Status:    topic.StatusActive,
			CreatedAt: now,
			UpdatedAt: now,
		},
		FilePath:  rootTopicFile,
		Subtopics: []*topic.Topic{sub},
	}

	// Add a recorded session
	_ = session.RecordSession(tempDir, "auth-system", session.SessionRecord{
		SessionID: "sess-123",
		TopicID:   "auth-system",
		Agent:     "claude",
		Turns:     5,
		StartedAt: now,
	})

	topics := []*topic.Topic{root}

	// 1. Collapsed tree
	expandedMap := make(map[string]bool)
	collapsedItems := ui.BuildUnifiedTree(tempDir, topics, expandedMap)
	// Collapsed should have root topic + "⚡ Open Active Sessions Hub..." + "➕ Create New Topic..."
	if len(collapsedItems) != 3 {
		t.Fatalf("expected 3 items when root is collapsed, got %d", len(collapsedItems))
	}
	if collapsedItems[0].Type != ui.ItemTypeTopic || collapsedItems[0].Topic.ID != "auth-system" {
		t.Errorf("expected first item to be root topic auth-system")
	}
	if collapsedItems[0].Expanded {
		t.Errorf("expected root topic to not be expanded")
	}
	if collapsedItems[1].Type != ui.ItemTypeActionOpenHub {
		t.Errorf("expected second item to be ActionOpenHub")
	}
	if collapsedItems[2].Type != ui.ItemTypeActionNewRoot {
		t.Errorf("expected third item to be ActionNewRoot")
	}

	// 2. Expand root topic (subtopic collapsed)
	expandedMap["auth-system"] = true
	expandedItems := ui.BuildUnifiedTree(tempDir, topics, expandedMap)

	// Should contain:
	// - Root topic (expanded)
	// - Launch action for root topic
	// - Subtopic (collapsed)
	// - Session item (sess-123)
	// - File item (topic.md, sessions.jsonl)
	// - New subtopic action
	// - New root topic action
	if len(expandedItems) < 6 {
		t.Fatalf("expected at least 6 items when root is expanded, got %d", len(expandedItems))
	}
	if expandedItems[0].Type != ui.ItemTypeTopic || !expandedItems[0].Expanded {
		t.Errorf("expected item 0 to be expanded root topic")
	}
	if expandedItems[1].Type != ui.ItemTypeActionLaunch {
		t.Errorf("expected item 1 to be ActionLaunch")
	}

	var hasSubtopic, hasSessionsGroup, hasSession, hasFile, hasNewSubtopic, hasNewRoot bool
	for _, itm := range expandedItems {
		switch itm.Type {
		case ui.ItemTypeTopic:
			if itm.IsSub && itm.Topic.ID == "oauth-provider" {
				hasSubtopic = true
			}
		case ui.ItemTypeSessionsGroup:
			if itm.Topic != nil && itm.Topic.ID == "auth-system" && !itm.Expanded {
				hasSessionsGroup = true
			}
		case ui.ItemTypeSession:
			if itm.SessionRec != nil && itm.SessionRec.SessionID == "sess-123" {
				hasSession = true
			}
		case ui.ItemTypeFile:
			if strings.Contains(itm.FileName, "topic.md") {
				hasFile = true
			}
		case ui.ItemTypeActionNewSubtopic:
			hasNewSubtopic = true
		case ui.ItemTypeActionNewRoot:
			hasNewRoot = true
		}
	}

	if !hasSubtopic {
		t.Errorf("missing subtopic in unified tree")
	}
	if !hasSessionsGroup {
		t.Errorf("expected collapsed Sessions group in unified tree")
	}
	if hasSession {
		t.Errorf("expected individual session record to stay collapsed until Sessions group is expanded")
	}
	if !hasFile {
		t.Errorf("missing topic.md file item in unified tree")
	}
	if !hasNewSubtopic {
		t.Errorf("missing ActionNewSubtopic in unified tree")
	}
	if !hasNewRoot {
		t.Errorf("missing ActionNewRoot at bottom of unified tree")
	}

	// 2b. Expand Sessions group -> individual session record appears
	expandedMap[ui.SessionsGroupKey("auth-system")] = true
	withSessions := ui.BuildUnifiedTree(tempDir, topics, expandedMap)
	for _, itm := range withSessions {
		if itm.Type == ui.ItemTypeSession && itm.SessionRec != nil && itm.SessionRec.SessionID == "sess-123" {
			hasSession = true
			break
		}
	}
	if !hasSession {
		t.Errorf("missing session record after expanding Sessions group")
	}

	// 3. Expand subtopic as well
	expandedMap["oauth-provider"] = true
	bothExpanded := ui.BuildUnifiedTree(tempDir, topics, expandedMap)
	var subtopicHasLaunch bool
	for _, itm := range bothExpanded {
		if itm.Type == ui.ItemTypeActionLaunch && itm.Topic.ID == "oauth-provider" && itm.Depth == 2 {
			subtopicHasLaunch = true
			break
		}
	}
	if !subtopicHasLaunch {
		t.Errorf("expected subtopic to have its own ActionLaunch item when expanded")
	}
}

func TestRenderTreeItem(t *testing.T) {
	now := time.Now().UTC()
	top := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:        "auth-system",
			Title:     "Authentication System",
			Status:    topic.StatusActive,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Checkpoints: []topic.CheckpointEntry{
			{ID: "chk-01", Summary: "Init"},
			{ID: "chk-02", Summary: "Tests"},
		},
	}

	// 1. Idle Open Topic Item -> must NOT show confusing "ACTIVE" or "LIVE" badge
	topicItem := ui.TreeItem{
		Type:         ui.ItemTypeTopic,
		Topic:        top,
		IsSub:        false,
		Expanded:     false,
		LiveSessions: 0,
	}
	rendered := ui.RenderTreeItem(topicItem, false, 80)
	if !strings.Contains(rendered, "Authentication System") {
		t.Errorf("rendered tree item missing title")
	}
	if !strings.Contains(rendered, "⚡ 2") {
		t.Errorf("rendered tree item missing checkpoint count '⚡ 2'")
	}
	if strings.Contains(rendered, "ACTIVE") || strings.Contains(rendered, "LIVE") {
		t.Errorf("expected idle topic not to display ACTIVE or LIVE badge, got %q", rendered)
	}

	// 1b. Topic with 1 Live Session -> renders "● LIVE"
	liveOne := ui.TreeItem{
		Type:         ui.ItemTypeTopic,
		Topic:        top,
		LiveSessions: 1,
	}
	if r := ui.RenderTreeItem(liveOne, false, 80); !strings.Contains(r, "● LIVE") {
		t.Errorf("expected '● LIVE' badge when LiveSessions=1, got %q", r)
	}

	// 1c. Topic with 2 Live Sessions -> renders "● 2 LIVE"
	liveTwo := ui.TreeItem{
		Type:         ui.ItemTypeTopic,
		Topic:        top,
		LiveSessions: 2,
	}
	if r := ui.RenderTreeItem(liveTwo, false, 80); !strings.Contains(r, "● 2 LIVE") {
		t.Errorf("expected '● 2 LIVE' badge when LiveSessions=2, got %q", r)
	}

	// 1d. Archived/Paused/Completed Topics -> NO non-live status badge rendered!
	for _, st := range []topic.Status{topic.StatusArchived, topic.StatusPaused, topic.StatusCompleted} {
		tCopy := *top
		tCopy.Status = st
		item := ui.TreeItem{
			Type:  ui.ItemTypeTopic,
			Topic: &tCopy,
		}
		if r := ui.RenderTreeItem(item, false, 80); strings.Contains(r, "ARCHIVED") || strings.Contains(r, "PAUSED") || strings.Contains(r, "DONE") || strings.Contains(r, "ACTIVE") || strings.Contains(r, "LIVE") {
			t.Errorf("expected no status badge for status %q when not live, got %q", st, r)
		}
	}

	// 2. Action Launch Item
	launchItem := ui.TreeItem{
		Type:     ui.ItemTypeActionLaunch,
		Topic:    top,
		Depth:    1,
		FileName: "🚀 Launch AI Session...",
	}
	renderedLaunch := ui.RenderTreeItem(launchItem, false, 80)
	if !strings.Contains(renderedLaunch, "Launch AI Session") {
		t.Errorf("rendered launch item missing label")
	}

	// 3. Action New Subtopic Item
	newSubItem := ui.TreeItem{
		Type:     ui.ItemTypeActionNewSubtopic,
		Topic:    top,
		Depth:    1,
		FileName: "➕ New Subtopic...",
	}
	renderedNewSub := ui.RenderTreeItem(newSubItem, false, 80)
	if !strings.Contains(renderedNewSub, "New Subtopic") {
		t.Errorf("rendered new subtopic item missing label")
	}

	// 4. Session Item
	sessItem := ui.TreeItem{
		Type:     ui.ItemTypeSession,
		Topic:    top,
		Depth:    1,
		FileName: "🕒 Oct 20 18:30 (claude, 12 turns)",
	}
	renderedSess := ui.RenderTreeItem(sessItem, false, 80)
	if !strings.Contains(renderedSess, "12 turns") {
		t.Errorf("rendered session item missing turns")
	}

	// 5. File Item
	fileItem := ui.TreeItem{
		Type:     ui.ItemTypeFile,
		Topic:    top,
		Depth:    1,
		FileName: "📄 topic.md",
	}
	renderedFile := ui.RenderTreeItem(fileItem, false, 80)
	if !strings.Contains(renderedFile, "topic.md") {
		t.Errorf("rendered file item missing topic.md")
	}

	// 6. Selected state rendering
	renderedSelected := ui.RenderTreeItem(topicItem, true, 80)
	if renderedSelected == "" {
		t.Errorf("rendered selected item should not be empty")
	}
}

func TestArchivedTopicsGroupedUnderArchivedNode(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-archived-tree-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	now := time.Now().UTC()
	openTop := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:        "open-topic",
			Title:     "Open Topic",
			Status:    topic.StatusActive,
			CreatedAt: now,
			UpdatedAt: now,
		},
		FilePath: filepath.Join(tempDir, ".watcher", "topics", "open-topic", "topic.md"),
	}
	oldTop := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:        "old-topic",
			Title:     "Old Archived Topic",
			Status:    topic.StatusArchived,
			CreatedAt: now,
			UpdatedAt: now,
		},
		FilePath: filepath.Join(tempDir, ".watcher", "topics", "old-topic", "topic.md"),
	}

	topics := []*topic.Topic{openTop, oldTop}
	expandedMap := make(map[string]bool)

	// 1. Collapsed Archived group: old-topic hidden at top level, Archived (1) sits above Open Hub & Create New Topic
	collapsed := ui.BuildUnifiedTree(tempDir, topics, expandedMap)
	if len(collapsed) != 4 {
		t.Fatalf("expected 4 items (open-topic, Archived, Open Hub, Create New Topic), got %d", len(collapsed))
	}
	if collapsed[0].Type != ui.ItemTypeTopic || collapsed[0].Topic.ID != "open-topic" {
		t.Errorf("expected item 0 to be open-topic")
	}
	if collapsed[1].Type != ui.ItemTypeArchivedGroup || !strings.Contains(collapsed[1].FileName, "Archived (1)") {
		t.Errorf("expected item 1 to be Archived (1) group, got %+v", collapsed[1])
	}
	if collapsed[2].Type != ui.ItemTypeActionOpenHub {
		t.Errorf("expected item 2 to be ActionOpenHub")
	}
	if collapsed[3].Type != ui.ItemTypeActionNewRoot {
		t.Errorf("expected item 3 to be ActionNewRoot")
	}

	// 2. Expanded Archived group: old-topic revealed at Depth 1 with InArchived=true
	expandedMap[ui.ArchivedGroupKey] = true
	expanded := ui.BuildUnifiedTree(tempDir, topics, expandedMap)
	var foundOld bool
	for _, itm := range expanded {
		if itm.Type == ui.ItemTypeTopic && itm.Topic != nil && itm.Topic.ID == "old-topic" {
			foundOld = true
			if itm.Depth != 1 || !itm.InArchived {
				t.Errorf("expected old-topic at Depth=1 InArchived=true, got Depth=%d InArchived=%v", itm.Depth, itm.InArchived)
			}
		}
	}
	if !foundOld {
		t.Errorf("expected old-topic to appear inside expanded Archived group")
	}
}

