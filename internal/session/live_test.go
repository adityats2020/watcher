package session_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/adityats2020/watcher/internal/session"
)

func TestLiveSessionLifecycleAndStalePruning(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-live-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// 1. Write a stale lock for a non-existent PID on current GOOS
	locksDir := filepath.Join(tempDir, ".watcher", "locks")
	if err := os.MkdirAll(locksDir, 0755); err != nil {
		t.Fatalf("creating locks dir: %v", err)
	}
	stalePath := filepath.Join(locksDir, "live-stale-topic-99999999-1.json")
	staleLock := session.LiveSessionLock{
		TopicID:     "stale-topic",
		Agent:       "claude",
		PID:         99999999,
		GOOS:        runtime.GOOS,
		StartedAt:   time.Now().UTC(),
		HeartbeatAt: time.Now().UTC(),
	}
	staleBytes, _ := json.Marshal(staleLock)
	if err := os.WriteFile(stalePath, staleBytes, 0644); err != nil {
		t.Fatalf("writing stale lock: %v", err)
	}

	counts := session.LiveSessionCounts(tempDir)
	if counts["stale-topic"] != 0 {
		t.Errorf("expected stale PID lock not to be counted, got %d", counts["stale-topic"])
	}
	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Errorf("expected stale lock file %s to be pruned", stalePath)
	}

	// 2. Start a real live session using current test process PID
	stop := session.StartLiveSession(tempDir, "core-architecture", "claude")
	counts = session.LiveSessionCounts(tempDir)
	if counts["core-architecture"] != 1 {
		t.Errorf("expected 1 live session for core-architecture, got %d", counts["core-architecture"])
	}

	// 3. Stopping immediately drops count to 0 and cleans up lock file (idempotent)
	stop()
	stop()

	counts = session.LiveSessionCounts(tempDir)
	if counts["core-architecture"] != 0 {
		t.Errorf("expected 0 live sessions after stop(), got %d", counts["core-architecture"])
	}
	remaining, _ := filepath.Glob(filepath.Join(locksDir, "live-*.json"))
	if len(remaining) != 0 {
		t.Errorf("expected all live lock files to be removed, found %v", remaining)
	}
}
