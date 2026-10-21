package ui_test

import (
	"strings"
	"testing"
	"time"

	"github.com/watcher-org/watcher/internal/topic"
	"github.com/watcher-org/watcher/internal/ui"
)

func TestBuildFlatTree(t *testing.T) {
	now := time.Now().UTC()
	sub := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:          "oauth-provider",
			Title:       "OAuth2 Provider",
			Status:      topic.StatusActive,
			ParentTopic: "auth-system",
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}

	root := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:        "auth-system",
			Title:     "Authentication System",
			Status:    topic.StatusActive,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Subtopics: []*topic.Topic{sub},
	}

	topics := []*topic.Topic{root}

	// 1. Expanded tree
	collapsed := make(map[string]bool)
	items := ui.BuildFlatTree(topics, collapsed)
	if len(items) != 2 {
		t.Fatalf("expected 2 visible items when expanded, got %d", len(items))
	}
	if items[0].IsSub {
		t.Errorf("expected first item to be root, got subtopic")
	}
	if !items[1].IsSub {
		t.Errorf("expected second item to be subtopic, got root")
	}

	// 2. Collapsed tree
	collapsed["auth-system"] = true
	collapsedItems := ui.BuildFlatTree(topics, collapsed)
	if len(collapsedItems) != 1 {
		t.Fatalf("expected 1 visible item when collapsed, got %d", len(collapsedItems))
	}
	if !collapsedItems[0].Collapsed {
		t.Errorf("expected item to be marked collapsed")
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

	item := ui.TreeItem{
		Topic: top,
		IsSub: false,
	}

	// Render unselected
	rendered := ui.RenderTreeItem(item, false, 80)
	if !strings.Contains(rendered, "Authentication System") {
		t.Errorf("rendered tree item missing title")
	}
	if !strings.Contains(rendered, "⚡ 2") {
		t.Errorf("rendered tree item missing checkpoint count '⚡ 2'")
	}
	if !strings.Contains(rendered, "ACTIVE") {
		t.Errorf("rendered tree item missing ACTIVE status badge")
	}

	// Render selected
	renderedSelected := ui.RenderTreeItem(item, true, 80)
	if renderedSelected == "" {
		t.Errorf("rendered selected item should not be empty")
	}

	// Render subtopic
	subItem := ui.TreeItem{
		Topic:    top,
		IsSub:    true,
		ParentID: "auth-system",
	}
	renderedSub := ui.RenderTreeItem(subItem, false, 80)
	if !strings.Contains(renderedSub, "├─ ↳") {
		t.Errorf("subtopic tree item missing hierarchy branch glyph '├─ ↳'")
	}
}
