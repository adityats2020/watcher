package policy

import (
	"testing"
	"time"

	"github.com/adityats2020/watcher/internal/telemetry"
)

func TestEvaluatePolicyDecisions(t *testing.T) {
	now := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC)

	t.Run("ShortWarmSessionKeepsWarm", func(t *testing.T) {
		m := &telemetry.SessionMetrics{
			Agent:             "agy-cli",
			TurnCount:         8,
			LastContextTokens: 35_000,
			LastTurnAt:        now.Add(-2 * time.Minute),
		}
		rec := Evaluate(m, now, EvalOptions{Preset: PresetBalanced})
		if rec.Decision != DecisionKeepWarm {
			t.Fatalf("expected KEEP_WARM, got %s (%s)", rec.Decision, rec.Reason)
		}
	})

	t.Run("ColdCacheExpiryTriggersReset", func(t *testing.T) {
		m := &telemetry.SessionMetrics{
			Agent:             "agy-cli",
			TurnCount:         18,
			LastContextTokens: 60_000,
			LastTurnAt:        now.Add(-22 * time.Minute),
		}
		rec := Evaluate(m, now, EvalOptions{Preset: PresetBalanced})
		if rec.Decision != DecisionCheckpointAndReset {
			t.Fatalf("expected CHECKPOINT_AND_RESET, got %s (%s)", rec.Decision, rec.Reason)
		}
		if rec.EstimatedSavingsPct < 90.0 {
			t.Errorf("expected >90%% estimated prefill savings, got %.1f%%", rec.EstimatedSavingsPct)
		}
	})

	t.Run("PreCliffGuardrailTriggersReset", func(t *testing.T) {
		m := &telemetry.SessionMetrics{
			Agent:             "agy-cli",
			TurnCount:         40,
			LastContextTokens: 108_000, // 90% of 120k cliff
			LastTurnAt:        now.Add(-30 * time.Second),
		}
		rec := Evaluate(m, now, EvalOptions{Preset: PresetBalanced})
		if rec.Decision != DecisionCheckpointAndReset {
			t.Fatalf("expected CHECKPOINT_AND_RESET near cliff, got %s (%s)", rec.Decision, rec.Reason)
		}
	})

	t.Run("MilestoneBelowThresholdCheckpointsOnly", func(t *testing.T) {
		m := &telemetry.SessionMetrics{
			Agent:             "claude-code",
			TurnCount:         10,
			LastContextTokens: 45_000, // below 100k warm threshold
			LastTurnAt:        now.Add(-1 * time.Minute),
		}
		rec := Evaluate(m, now, EvalOptions{Preset: PresetBalanced, MilestoneComplete: true})
		if rec.Decision != DecisionCheckpointOnly {
			t.Fatalf("expected CHECKPOINT_ONLY, got %s (%s)", rec.Decision, rec.Reason)
		}
	})

	t.Run("ClaudeShortTTLTriggersColdReset", func(t *testing.T) {
		m := &telemetry.SessionMetrics{
			Agent:             "claude-code",
			TurnCount:         12,
			LastContextTokens: 30_000,
			LastTurnAt:        now.Add(-7 * time.Minute), // > 5m Claude TTL
		}
		rec := Evaluate(m, now, EvalOptions{Preset: PresetBalanced})
		if rec.Decision != DecisionCheckpointAndReset {
			t.Fatalf("expected CHECKPOINT_AND_RESET for cold claude cache, got %s", rec.Decision)
		}
	})
}
