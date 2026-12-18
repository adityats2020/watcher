package checkpoint

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/adityats2020/watcher/internal/topic"
)

// Mutator manages safe checkpoint appending, task completions, and snapshots.
type Mutator struct{}

// NewMutator returns a new Mutator instance.
func NewMutator() *Mutator {
	return &Mutator{}
}

// NextCheckpointID determines the next sequential ID, e.g. chk-02.
func (m *Mutator) NextCheckpointID(t *topic.Topic) string {
	maxIdx := 0
	re := regexp.MustCompile(`chk-(\d+)`)
	for _, c := range t.Checkpoints {
		matches := re.FindStringSubmatch(c.ID)
		if len(matches) == 2 {
			var idx int
			fmt.Sscanf(matches[1], "%d", &idx)
			if idx > maxIdx {
				maxIdx = idx
			}
		}
	}
	return fmt.Sprintf("chk-%02d", maxIdx+1)
}

func sanitizeTableCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "|", "¦")
	return s
}

// AppendCheckpoint safely appends a new checkpoint entry to topic.md.
func (m *Mutator) AppendCheckpoint(t *topic.Topic, agent, summary string) (string, error) {
	if summary == "" {
		summary = "Milestone checkpoint"
	}
	if agent == "" {
		agent = "user"
	}
	agent = sanitizeTableCell(agent)
	summary = sanitizeTableCell(summary)

	chkID := m.NextCheckpointID(t)
	now := time.Now().UTC()
	timeStr := now.Format("2006-01-02 15:04")

	newEntry := topic.CheckpointEntry{
		ID:        chkID,
		Timestamp: now,
		Agent:     agent,
		Summary:   summary,
	}

	newRow := fmt.Sprintf("| `%s` | %s | %s | %s |\n", chkID, timeStr, agent, summary)

	// Append to markdown Checkpoint History table
	if strings.Contains(t.BodyMarkdown, "## 5. Checkpoint History") {
		parts := strings.Split(t.BodyMarkdown, "## 5. Checkpoint History")
		sec := parts[1]
		lines := strings.Split(sec, "\n")
		// Append after the last row of the FIRST table under the heading; later tables
		// (notes or result tables added below the history) must not receive checkpoint rows.
		lastRowIdx := -1
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "|") {
				lastRowIdx = i
			} else if lastRowIdx >= 0 {
				break
			}
		}
		if lastRowIdx >= 0 {
			var newLines []string
			for i, line := range lines {
				newLines = append(newLines, line)
				if i == lastRowIdx {
					newLines = append(newLines, strings.TrimRight(newRow, "\n"))
				}
			}
			t.BodyMarkdown = parts[0] + "## 5. Checkpoint History" + strings.Join(newLines, "\n")
		} else {
			t.BodyMarkdown += "\n" + newRow
		}
	} else {
		// Table doesn't exist yet, append whole section
		t.BodyMarkdown += fmt.Sprintf("\n\n## 5. Checkpoint History\n| Checkpoint | Timestamp | Agent | Summary |\n| :--- | :--- | :--- | :--- |\n%s", newRow)
	}

	t.Checkpoints = append(t.Checkpoints, newEntry)
	t.UpdatedAt = now

	return chkID, topic.SaveTopic(t)
}

// CompleteTasks searches for items matching taskQuery in Current State and marks them checked.
func (m *Mutator) CompleteTasks(t *topic.Topic, tasks []string) int {
	completedCount := 0
	for _, task := range tasks {
		cleanTask := strings.TrimSpace(task)
		if cleanTask == "" {
			continue
		}
		// Match - [ ] with case-insensitive substring
		escaped := regexp.QuoteMeta(cleanTask)
		re := regexp.MustCompile(`(?i)(-\s*\[\s*\]\s*.*` + escaped + `.*)`)
		if re.MatchString(t.BodyMarkdown) {
			t.BodyMarkdown = re.ReplaceAllStringFunc(t.BodyMarkdown, func(match string) string {
				completedCount++
				return strings.Replace(match, "- [ ]", "- [x]", 1)
			})
		}
	}
	return completedCount
}

// CreateSnapshot creates a backup of topic.md before an AI agent session.
func (m *Mutator) CreateSnapshot(rootDir string, t *topic.Topic) (string, error) {
	histDir := filepath.Join(rootDir, ".watcher", "history", t.ID)
	if err := os.MkdirAll(histDir, 0755); err != nil {
		return "", err
	}

	now := time.Now().UTC()
	snapFile := filepath.Join(histDir, fmt.Sprintf("%s.md", now.Format("20060102_150405")))

	content, err := os.ReadFile(t.FilePath)
	if err != nil {
		return "", fmt.Errorf("reading file for snapshot: %w", err)
	}

	if err := os.WriteFile(snapFile, content, 0644); err != nil {
		return "", fmt.Errorf("writing snapshot: %w", err)
	}

	return snapFile, nil
}
