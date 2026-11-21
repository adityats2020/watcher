package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// LiveSessionLock tracks a currently running AI agent session inside .watcher/locks/.
type LiveSessionLock struct {
	TopicID     string    `json:"topic_id"`
	Agent       string    `json:"agent"`
	PID         int       `json:"pid"`
	GOOS        string    `json:"goos"`
	StartedAt   time.Time `json:"started_at"`
	HeartbeatAt time.Time `json:"heartbeat_at"`
}

func locksDir(rootDir string) string {
	return filepath.Join(rootDir, ".watcher", "locks")
}

func writeLiveLock(lockPath string, lock LiveSessionLock) {
	data, err := json.Marshal(lock)
	if err != nil {
		return
	}
	tmpPath := lockPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err == nil {
		if err := os.Rename(tmpPath, lockPath); err != nil {
			_ = os.Remove(tmpPath)
			_ = os.WriteFile(lockPath, data, 0644)
		}
	}
}

// StartLiveSession registers a running agent session lock file under .watcher/locks/
// and returns an idempotent cleanup function that removes the lock when the session exits.
func StartLiveSession(rootDir, topicID, agent string) func() {
	if rootDir == "" || topicID == "" {
		return func() {}
	}
	dir := locksDir(rootDir)
	_ = os.MkdirAll(dir, 0755)

	pid := os.Getpid()
	now := time.Now().UTC()
	safeTopic := strings.ReplaceAll(topicID, string(filepath.Separator), "_")
	lockPath := filepath.Join(dir, fmt.Sprintf("live-%s-%d-%d.json", safeTopic, pid, now.UnixNano()))

	lock := LiveSessionLock{
		TopicID:     topicID,
		Agent:       agent,
		PID:         pid,
		GOOS:        runtime.GOOS,
		StartedAt:   now,
		HeartbeatAt: now,
	}
	writeLiveLock(lockPath, lock)

	done := make(chan struct{})
	var mu sync.Mutex
	var once sync.Once
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case t := <-ticker.C:
				mu.Lock()
				lock.HeartbeatAt = t.UTC()
				writeLiveLock(lockPath, lock)
				mu.Unlock()
			}
		}
	}()

	return func() {
		once.Do(func() {
			close(done)
			wg.Wait()
			mu.Lock()
			_ = os.Remove(lockPath)
			_ = os.Remove(lockPath + ".tmp")
			mu.Unlock()
		})
	}
}

// LiveSessionCounts returns the number of currently active AI sessions per topic ID,
// automatically pruning stale or dead lock files.
func LiveSessionCounts(rootDir string) map[string]int {
	counts := make(map[string]int)
	if rootDir == "" {
		return counts
	}
	dir := locksDir(rootDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return counts
	}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "live-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		fullPath := filepath.Join(dir, name)
		data, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		var lock LiveSessionLock
		if err := json.Unmarshal(data, &lock); err != nil || lock.TopicID == "" {
			continue
		}

		alive := false
		if lock.GOOS == "" || lock.GOOS == runtime.GOOS {
			alive = isProcessAlive(lock.PID)
		} else {
			// Cross-OS lock (e.g., WSL Linux session viewed from Windows TUI): use fresh heartbeat window
			refTime := lock.HeartbeatAt
			if refTime.IsZero() {
				refTime = lock.StartedAt
			}
			alive = !refTime.IsZero() && time.Since(refTime) < 45*time.Second
		}

		if !alive {
			_ = os.Remove(fullPath)
			continue
		}
		counts[lock.TopicID]++
	}

	return counts
}
