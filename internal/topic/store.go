package topic

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var (
	frontmatterRegex = regexp.MustCompile(`(?s)^---\r?\n(.*?)\r?\n---\r?\n(.*)$`)
	checkpointRegex  = regexp.MustCompile(`(?m)^\|\s*` + "`" + `?([a-zA-Z0-9_-]+)` + "`" + `?\s*\|\s*([^|]+)\s*\|\s*([^|]+)\s*\|\s*([^|]+)\s*\|$`)
)

func samePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// FindWatcherRoot searches upward from startDir for a .watcher directory.
func FindWatcherRoot(startDir string) (string, error) {
	curr, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}
	startAbs := curr

	homeAbs := ""
	if homeDir, hErr := os.UserHomeDir(); hErr == nil && homeDir != "" {
		if absH, absErr := filepath.Abs(homeDir); absErr == nil {
			homeAbs = absH
		}
	}

	for {
		// Never escape upward out of an uninitialized subdirectory into ~/.watcher
		if homeAbs != "" && samePath(curr, homeAbs) && !samePath(startAbs, homeAbs) {
			return "", fmt.Errorf("no .watcher directory found in %s (stopped before $HOME)", startDir)
		}

		candidate := filepath.Join(curr, ".watcher")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return curr, nil
		}

		// Never cross a Git repository boundary (e.g. an uninitialized child repo must not inherit parent .watcher)
		if _, gitErr := os.Stat(filepath.Join(curr, ".git")); gitErr == nil {
			return "", fmt.Errorf("no .watcher directory found in git repository %s", curr)
		}

		parent := filepath.Dir(curr)
		if parent == curr {
			break
		}
		curr = parent
	}

	return "", fmt.Errorf("no .watcher directory found in %s or any parent", startDir)
}

// ParseTopicFile reads and parses a topic.md file.
func ParseTopicFile(filePath string) (*Topic, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("reading topic file %s: %w", filePath, err)
	}

	raw := string(data)
	matches := frontmatterRegex.FindStringSubmatch(raw)
	if len(matches) < 3 {
		return nil, fmt.Errorf("invalid topic file format (missing frontmatter) in %s", filePath)
	}

	yamlContent := matches[1]
	bodyMarkdown := matches[2]

	var fm Frontmatter
	if err := yaml.Unmarshal([]byte(yamlContent), &fm); err != nil {
		return nil, fmt.Errorf("parsing YAML frontmatter in %s: %w", filePath, err)
	}

	// Parse Checkpoints table if present
	checkpoints := parseCheckpoints(bodyMarkdown)

	return &Topic{
		Frontmatter:  fm,
		RawContent:   raw,
		BodyMarkdown: bodyMarkdown,
		FilePath:     filePath,
		Checkpoints:  checkpoints,
		Subtopics:    make([]*Topic, 0),
	}, nil
}

func parseCheckpoints(markdown string) []CheckpointEntry {
	var entries []CheckpointEntry
	// Agents on Windows may save topic.md with CRLF endings; (?m)$ does not match before '\r',
	// which would hide every row and restart checkpoint IDs at chk-01.
	markdown = strings.ReplaceAll(markdown, "\r\n", "\n")
	tableMatches := checkpointRegex.FindAllStringSubmatch(markdown, -1)
	for _, m := range tableMatches {
		id := strings.TrimSpace(m[1])
		if strings.EqualFold(id, "Checkpoint") || strings.EqualFold(id, "---") || strings.HasPrefix(id, ":") {
			continue
		}
		timeStr := strings.TrimSpace(m[2])
		agent := strings.TrimSpace(m[3])
		summary := strings.TrimSpace(m[4])

		ts, _ := time.Parse("2006-01-02 15:04", timeStr)
		if ts.IsZero() {
			ts, _ = time.Parse(time.RFC3339, timeStr)
		}

		entries = append(entries, CheckpointEntry{
			ID:        id,
			Timestamp: ts,
			Agent:     agent,
			Summary:   summary,
		})
	}
	return entries
}

// ListTopics discovers all topics and hierarchical subtopics inside .watcher/topics/.
func ListTopics(rootDir string) ([]*Topic, error) {
	topicsDir := filepath.Join(rootDir, ".watcher", "topics")
	if info, err := os.Stat(topicsDir); os.IsNotExist(err) || !info.IsDir() {
		return nil, nil
	}

	entries, err := os.ReadDir(topicsDir)
	if err != nil {
		return nil, fmt.Errorf("reading topics dir: %w", err)
	}

	var rootTopics []*Topic

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		topicFile := filepath.Join(topicsDir, entry.Name(), "topic.md")
		if _, err := os.Stat(topicFile); err != nil {
			continue
		}

		top, err := ParseTopicFile(topicFile)
		if err != nil {
			continue
		}
		top.RelPath = entry.Name()

		// Discover subtopics inside subtopics/ directory
		subtopicsDir := filepath.Join(topicsDir, entry.Name(), "subtopics")
		if subEntries, err := os.ReadDir(subtopicsDir); err == nil {
			for _, subEntry := range subEntries {
				if !subEntry.IsDir() {
					continue
				}
				subFile := filepath.Join(subtopicsDir, subEntry.Name(), "topic.md")
				subTop, err := ParseTopicFile(subFile)
				if err == nil {
					subTop.RelPath = filepath.Join(entry.Name(), subEntry.Name())
					top.Subtopics = append(top.Subtopics, subTop)
				}
			}
		}

		rootTopics = append(rootTopics, top)
	}

	return rootTopics, nil
}

// FindTopicByID searches all root topics and subtopics for the matching topic ID.
func FindTopicByID(rootDir, id string) (*Topic, error) {
	topics, err := ListTopics(rootDir)
	if err != nil {
		return nil, err
	}
	for _, top := range topics {
		if top.ID == id {
			return top, nil
		}
		for _, sub := range top.Subtopics {
			if sub.ID == id {
				return sub, nil
			}
		}
	}
	return nil, fmt.Errorf("topic '%s' not found", id)
}

// CreateTopic scaffolds a new topic or subtopic on disk.
// The nameOrSlug parameter can be any human-friendly topic name (e.g. "OAuth 2.0 PKCE Flow" or "auth-system").
// The unique filesystem slug ID is automatically generated. If title is empty, it defaults to nameOrSlug.
func CreateTopic(rootDir, nameOrSlug, title string, tags []string, parentID string) (*Topic, error) {
	nameOrSlug = strings.TrimSpace(nameOrSlug)
	if nameOrSlug == "" {
		return nil, fmt.Errorf("topic name cannot be empty")
	}

	slug := Slugify(nameOrSlug)
	if slug == "" {
		return nil, fmt.Errorf("invalid topic name: generated slug is empty")
	}

	if strings.TrimSpace(title) == "" {
		title = nameOrSlug
	}

	// Prevent creating duplicate sibling topics with the same ID or Title under the same parent
	existingTopics, _ := ListTopics(rootDir)
	for _, rootTop := range existingTopics {
		if parentID == "" {
			if strings.EqualFold(rootTop.ID, slug) || strings.EqualFold(strings.TrimSpace(rootTop.Title), strings.TrimSpace(title)) {
				return nil, fmt.Errorf("topic '%s' already exists (id: %s)", title, rootTop.ID)
			}
		} else if strings.EqualFold(rootTop.ID, parentID) {
			for _, sub := range rootTop.Subtopics {
				if strings.EqualFold(sub.ID, slug) || strings.EqualFold(strings.TrimSpace(sub.Title), strings.TrimSpace(title)) {
					return nil, fmt.Errorf("topic '%s' already exists (id: %s)", title, sub.ID)
				}
			}
		}
	}

	now := time.Now().UTC()
	fm := Frontmatter{
		ID:           slug,
		Title:        title,
		Status:       StatusActive,
		Tags:         tags,
		CreatedAt:    now,
		UpdatedAt:    now,
		PrimaryAgent: "claude-code",
		ParentTopic:  parentID,
	}

	var topicDir string
	if parentID != "" {
		// If the parent topic was archived, restore it to active so the new subtopic isn't hidden in Archived.
		if parent, perr := FindTopicByID(rootDir, parentID); perr == nil && parent != nil && parent.Status == StatusArchived {
			parent.Status = StatusActive
			_ = SaveTopic(parent)
		}
		topicDir = filepath.Join(rootDir, ".watcher", "topics", parentID, "subtopics", slug)
	} else {
		topicDir = filepath.Join(rootDir, ".watcher", "topics", slug)
	}

	if err := os.MkdirAll(topicDir, 0755); err != nil {
		return nil, fmt.Errorf("creating topic directory: %w", err)
	}

	topicFilePath := filepath.Join(topicDir, "topic.md")
	if _, err := os.Stat(topicFilePath); err == nil {
		return nil, fmt.Errorf("topic '%s' already exists at %s", slug, topicFilePath)
	}

	body := fmt.Sprintf(`# %s

## 1. Goal & Requirements
- Define primary objectives for this topic.

### User instructions (verbatim)
<!-- Quote the user's instructions, constraints and scope decisions in their own words. Keep entries unless the user replaces them (mark "replaces: ..."). -->

## 2. Architectural Decisions (MADR)
<!-- Document key technical choices using MADR style: Status (accepted/superseded), Date, Context, Decision, Consequences -->

## 3. Current State & Discoveries
- [ ] Initial scoping and environment setup.

## 4. Next Steps
- [ ] Formulate initial implementation task.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `+"`chk-01`"+` | %s | system | Topic initialized |
`, title, now.Format("2006-01-02 15:04"))

	top := &Topic{
		Frontmatter:  fm,
		BodyMarkdown: body,
		FilePath:     topicFilePath,
		Checkpoints: []CheckpointEntry{
			{
				ID:        "chk-01",
				Timestamp: now,
				Agent:     "system",
				Summary:   "Topic initialized",
			},
		},
	}

	if err := SaveTopic(top); err != nil {
		return nil, err
	}

	return top, nil
}

// SaveTopic writes the topic back to its FilePath using an atomic rename.
func SaveTopic(t *Topic) error {
	t.UpdatedAt = time.Now().UTC()

	var buf bytes.Buffer
	buf.WriteString("---\n")
	yamlData, err := yaml.Marshal(&t.Frontmatter)
	if err != nil {
		return fmt.Errorf("marshaling frontmatter: %w", err)
	}
	buf.Write(yamlData)
	buf.WriteString("---\n")
	buf.WriteString(t.BodyMarkdown)

	tmpFile := fmt.Sprintf("%s.%d.%d.tmp", t.FilePath, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(tmpFile, buf.Bytes(), 0644); err != nil {
		// Fallback for agent sandboxes that block creating new .tmp files but allow overwriting existing topic.md
		if directErr := os.WriteFile(t.FilePath, buf.Bytes(), 0644); directErr == nil {
			t.RawContent = buf.String()
			return nil
		} else {
			return fmt.Errorf("writing topic file %s (if inside an AI sandbox, approve unsandboxed execution or run 'watcher checkpoint' in your terminal): %w", t.FilePath, directErr)
		}
	}

	var renameErr error
	for attempt := 0; attempt < 6; attempt++ {
		if renameErr = os.Rename(tmpFile, t.FilePath); renameErr == nil {
			t.RawContent = buf.String()
			return nil
		}
		time.Sleep(15 * time.Millisecond)
	}
	_ = os.Remove(tmpFile)
	if directErr := os.WriteFile(t.FilePath, buf.Bytes(), 0644); directErr == nil {
		t.RawContent = buf.String()
		return nil
	}
	return fmt.Errorf("committing topic file: %w", renameErr)
}

// Slugify converts any free-form topic name into a clean, filesystem-safe slug.
func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	reg := regexp.MustCompile(`[^a-z0-9-_]+`)
	s = reg.ReplaceAllString(s, "-")
	regHyphens := regexp.MustCompile(`-+`)
	s = regHyphens.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func sanitizeSlug(s string) string {
	return Slugify(s)
}
