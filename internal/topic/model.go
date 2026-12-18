package topic

import (
	"os"
	"time"
)

// Status represents the lifecycle status of a topic.
type Status string

const (
	StatusActive    Status = "active"
	StatusPaused    Status = "paused"
	StatusCompleted Status = "completed"
	StatusArchived  Status = "archived"
)

// Frontmatter represents the YAML frontmatter at the top of topic.md.
type Frontmatter struct {
	ID           string    `yaml:"id"`
	Title        string    `yaml:"title"`
	Status       Status    `yaml:"status"`
	Tags         []string  `yaml:"tags,omitempty"`
	CreatedAt    time.Time `yaml:"created_at"`
	UpdatedAt    time.Time `yaml:"updated_at"`
	PrimaryAgent string    `yaml:"primary_agent,omitempty"`
	ParentTopic  string    `yaml:"parent_topic,omitempty"`
	GitBranch    string    `yaml:"git_branch,omitempty"`
	Workspace    string    `yaml:"workspace,omitempty"`
}

// CheckpointEntry represents an entry in the Checkpoint History table.
type CheckpointEntry struct {
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Agent     string    `json:"agent"`
	Summary   string    `json:"summary"`
}

// Topic represents an in-memory topic with its frontmatter, raw markdown content, and subtopics.
type Topic struct {
	Frontmatter
	RawContent   string            `json:"-"`
	BodyMarkdown string            `json:"body_markdown"`
	FilePath     string            `json:"file_path"`
	RelPath      string            `json:"rel_path"`
	Subtopics    []*Topic          `json:"subtopics,omitempty"`
	Checkpoints  []CheckpointEntry `json:"checkpoints,omitempty"`
}

// IsRoot returns true if the topic has no parent.
func (t *Topic) IsRoot() bool {
	return t.ParentTopic == ""
}

// DisplayTitle returns the title, falling back to ID.
func (t *Topic) DisplayTitle() string {
	if t.Title != "" {
		return t.Title
	}
	return t.ID
}

// ResolvedWorkspace returns the topic's pinned workspace directory if set and valid,
// otherwise falling back to the provided directory.
func (t *Topic) ResolvedWorkspace(fallback string) string {
	if t != nil && t.Workspace != "" {
		if info, err := os.Stat(t.Workspace); err == nil && info.IsDir() {
			return t.Workspace
		}
	}
	return fallback
}

// GroupID returns the canonical sidebar group ID for this topic.
// Root topics use their own ID; subtopics are grouped under their ParentTopic ID.
func (t *Topic) GroupID() string {
	if t.ParentTopic != "" {
		return t.ParentTopic
	}
	return t.ID
}

// SidebarTabTitle formats a compact workspace/surface tab title inside a topic group (no logo or redundant group name).
func (t *Topic) SidebarTabTitle(agent string) string {
	if t.ParentTopic != "" {
		return "↳ " + t.ID + " • " + agent
	}
	return t.ID + " • " + agent
}

// SidebarGroupedTitle formats a self-contained grouped tab title for flat tab bars (e.g. tmux).
func (t *Topic) SidebarGroupedTitle(agent string) string {
	if t.ParentTopic != "" {
		return "[" + t.ParentTopic + "] ↳ " + t.ID + " • " + agent
	}
	return t.ID + " • " + agent
}
