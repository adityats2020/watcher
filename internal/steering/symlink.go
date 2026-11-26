package steering

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/adityats2020/watcher/internal/topic"
)

// SetActiveTopic points .watcher/active to the target topic directory.
func SetActiveTopic(rootDir string, t *topic.Topic) error {
	activeLink := filepath.Join(rootDir, ".watcher", "active")
	targetDir := filepath.Dir(t.FilePath)

	// Clean up existing symlink/junction/folder
	_ = os.Remove(activeLink)
	if runtime.GOOS == "windows" {
		// Remove Windows junction if it exists
		_ = exec.Command("cmd", "/c", "rmdir", activeLink).Run()
	}
	if fi, err := os.Lstat(activeLink); err == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
		_ = os.RemoveAll(activeLink)
	}

	// Record active target in a fallback reference file for maximum compatibility
	targetRef := filepath.Join(rootDir, ".watcher", "active.target")
	_ = os.WriteFile(targetRef, []byte(t.ID), 0644)

	// Try creating symlink or junction
	if runtime.GOOS == "windows" {
		// Try creating a directory junction via mklink /J
		cmd := exec.Command("cmd", "/c", "mklink", "/J", activeLink, targetDir)
		if err := cmd.Run(); err == nil {
			return nil
		}
		// Fallback to standard symlink
		if err := os.Symlink(targetDir, activeLink); err == nil {
			return nil
		}
	} else {
		// Unix / macOS
		relTarget, err := filepath.Rel(filepath.Dir(activeLink), targetDir)
		if err == nil {
			targetDir = relTarget
		}
		if err := os.Symlink(targetDir, activeLink); err == nil {
			return nil
		}
	}

	// If OS symlink failed (e.g. unprivileged Windows user), create directory with mirrored topic.md link/copy
	if err := os.MkdirAll(activeLink, 0755); err != nil {
		return fmt.Errorf("creating active directory fallback: %w", err)
	}

	activeTopicFile := filepath.Join(activeLink, "topic.md")
	_ = os.Remove(activeTopicFile)
	if err := os.Symlink(t.FilePath, activeTopicFile); err != nil {
		// Ultimate fallback: copy content
		content, err := os.ReadFile(t.FilePath)
		if err == nil {
			_ = os.WriteFile(activeTopicFile, content, 0644)
		}
	}

	return nil
}

// GetActiveTopic inspects .watcher/active or .watcher/active.target to find the current topic.
func GetActiveTopic(rootDir string) (*topic.Topic, error) {
	// First check environment variable override (for multi-pane isolation)
	if envPath := os.Getenv("WATCHER_TOPIC_PATH"); envPath != "" {
		if _, err := os.Stat(envPath); err == nil {
			return topic.ParseTopicFile(envPath)
		}
	}

	// Next check active.target so callers always get the canonical .watcher/topics/... path
	// even if .watcher/active fell back to a plain directory copy on Windows.
	targetRef := filepath.Join(rootDir, ".watcher", "active.target")
	if data, err := os.ReadFile(targetRef); err == nil {
		slug := strings.TrimSpace(string(data))
		if slug != "" {
			topics, err := topic.ListTopics(rootDir)
			if err == nil {
				for _, top := range topics {
					if top.ID == slug {
						return top, nil
					}
					for _, sub := range top.Subtopics {
						if sub.ID == slug {
							return sub, nil
						}
					}
				}
			}
		}
	}

	// Fallback: inspect .watcher/active/topic.md directly (resolving symlinks when possible)
	activeTopicFile := filepath.Join(rootDir, ".watcher", "active", "topic.md")
	if _, err := os.Stat(activeTopicFile); err == nil {
		if resolved, err := filepath.EvalSymlinks(activeTopicFile); err == nil {
			activeTopicFile = resolved
		}
		return topic.ParseTopicFile(activeTopicFile)
	}

	return nil, fmt.Errorf("no active topic currently selected")
}
