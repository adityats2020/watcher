package ui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/watcher-org/watcher/internal/session"
	"github.com/watcher-org/watcher/internal/topic"
	"github.com/watcher-org/watcher/internal/ui"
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
	// Collapsed should have root topic + "➕ Create New Topic..." action
	if len(collapsedItems) != 2 {
		t.Fatalf("expected 2 items when root is collapsed, got %d", len(collapsedItems))
	}
	if collapsedItems[0].Type != ui.ItemTypeTopic || collapsedItems[0].Topic.ID != "auth-system" {
		t.Errorf("expected first item to be root topic auth-system")
	}
	if collapsedItems[0].Expanded {
		t.Errorf("expected root topic to not be expanded")
	}
	if collapsedItems[1].Type != ui.ItemTypeActionNewRoot {
		t.Errorf("expected second item to be ActionNewRoot")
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

	var hasSubtopic, hasSession, hasFile, hasNewSubtopic, hasNewRoot bool
	for _, itm := range expandedItems {
		switch itm.Type {
		case ui.ItemTypeTopic:
			if itm.IsSub && itm.Topic.ID == "oauth-provider" {
				hasSubtopic = true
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
	if !hasSession {
		t.Errorf("missing session record in unified tree")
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

	// 1. Topic Item
	topicItem := ui.TreeItem{
		Type:     ui.ItemTypeTopic,
		Topic:    top,
		IsSub:    false,
		Expanded: false,
	}
	rendered := ui.RenderTreeItem(topicItem, false, 80)
	if !strings.Contains(rendered, "Authentication System") {
		t.Errorf("rendered tree item missing title")
	}
	if !strings.Contains(rendered, "⚡ 2") {
		t.Errorf("rendered tree item missing checkpoint count '⚡ 2'")
	}
	if !strings.Contains(rendered, "ACTIVE") {
		t.Errorf("rendered tree item missing ACTIVE status badge")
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
