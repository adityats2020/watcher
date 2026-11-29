package session

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	lockRetryDelay = 15 * time.Millisecond
	lockMaxWait    = 2500 * time.Millisecond
	lockStaleAge   = 10 * time.Second
)

// atomicWriteFile writes data to a unique temporary file and renames it atomically into place.
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmpPath := fmt.Sprintf("%s.%d.%d.tmp", path, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(tmpPath, data, perm); err != nil {
		return err
	}

	var lastErr error
	for attempt := 0; attempt < 6; attempt++ {
		if err := os.Rename(tmpPath, path); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(15 * time.Millisecond)
	}

	_ = os.Remove(tmpPath)
	return lastErr
}

// withFileLock acquires an exclusive lockfile using O_CREATE|O_EXCL around fn.
func withFileLock(lockPath string, fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0755); err != nil {
		return fmt.Errorf("creating lock dir: %w", err)
	}

	deadline := time.Now().Add(lockMaxWait)
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
			defer func() { _ = os.Remove(lockPath) }()
			return fn()
		}

		if info, statErr := os.Stat(lockPath); statErr == nil {
			if time.Since(info.ModTime()) > lockStaleAge {
				_ = os.Remove(lockPath)
				continue
			}
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("timeout waiting for file lock %s: %w", lockPath, err)
		}
		time.Sleep(lockRetryDelay)
	}
}

func safeIDToken(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "..", "_")
	s = strings.ReplaceAll(s, "/", "_")
	s = strings.ReplaceAll(s, "\\", "_")
	s = strings.ReplaceAll(s, ":", "_")
	return s
}

func sessionsLockPath(rootDir, topicID string) string {
	return filepath.Join(rootDir, ".watcher", "locks", "sessions-"+safeIDToken(topicID)+".lock")
}

func normalizeTranscriptPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	cleaned := filepath.ToSlash(filepath.Clean(p))
	if runtime.GOOS == "windows" {
		cleaned = strings.ToLower(cleaned)
	}
	return cleaned
}

func extractUUIDFromPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	slashPath := strings.ReplaceAll(p, "\\", "/")
	parts := strings.Split(slashPath, "/")
	for i, part := range parts {
		if part == "brain" && i+1 < len(parts) && isUUIDLike(parts[i+1]) {
			return parts[i+1]
		}
	}
	base := strings.TrimSuffix(filepath.Base(p), ".jsonl")
	if isUUIDLike(base) {
		return base
	}
	return ""
}
