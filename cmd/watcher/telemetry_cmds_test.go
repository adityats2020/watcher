package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adityats2020/watcher/internal/checkpoint"
	"github.com/adityats2020/watcher/internal/policy"
	"github.com/adityats2020/watcher/internal/steering"
	"github.com/adityats2020/watcher/internal/telemetry"
	"github.com/adityats2020/watcher/internal/topic"
)

func TestUniversalConfigAndHooksAcrossAllAgents(t *testing.T) {
	dir := t.TempDir()
	if err := steering.InitWatcherWorkspace(dir); err != nil {
		t.Fatalf("InitWatcherWorkspace: %v", err)
	}

	// Write simple universal .watcher/config.json (tokens + turns)
	cfgPath := filepath.Join(dir, ".watcher", "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"checkpoint_tokens": 10000, "checkpoint_turns": 2}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := policy.LoadUserConfig(dir)
	if cfg.CheckpointTokens != 10000 || cfg.CheckpointTurns != 2 {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	// Verify universal policy evaluation across all 6 supported AI agents
	now := time.Now().UTC()
	agents := []string{"agy-cli", "agy-app", "claude-code", "gemini", "codex", "copilot"}
	for _, agent := range agents {
		m := &telemetry.SessionMetrics{
			Agent:             agent,
			TurnCount:         2,
			LastContextTokens: 12200,
			LastTurnAt:        now.Add(-10 * time.Second),
		}
		rec := policy.Evaluate(m, now, policy.EvalOptions{Config: cfg})
		if rec.Decision != policy.DecisionCheckpointAndReset {
			t.Errorf("agent %s: expected CHECKPOINT_AND_RESET, got %s (%s)", agent, rec.Decision, rec.Reason)
		}
	}

	// Verify PreCompact & /clear SessionEnd checkpointing on active topic
	activeTopic, err := steering.GetActiveTopic(dir)
	if err != nil || activeTopic == nil {
		t.Fatalf("GetActiveTopic: %v", err)
	}
	mut := checkpoint.NewMutator()
	if _, err := mut.CreateSnapshot(dir, activeTopic); err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	if _, err := mut.AppendCheckpoint(activeTopic, "claude", "Auto-checkpoint before /clear (SessionEnd hook)"); err != nil {
		t.Fatalf("AppendCheckpoint /clear: %v", err)
	}
	if _, err := mut.AppendCheckpoint(activeTopic, "agy", "Auto-checkpoint before native context compaction (PreCompact hook)"); err != nil {
		t.Fatalf("AppendCheckpoint PreCompact: %v", err)
	}

	reloaded, err := topic.FindTopicByID(dir, activeTopic.ID)
	if err != nil {
		t.Fatalf("FindTopicByID: %v", err)
	}
	if !strings.Contains(reloaded.BodyMarkdown, "Auto-checkpoint before /clear") {
		t.Errorf("missing /clear checkpoint in topic.md")
	}
	if !strings.Contains(reloaded.BodyMarkdown, "Auto-checkpoint before native context compaction") {
		t.Errorf("missing PreCompact checkpoint in topic.md")
	}
}
