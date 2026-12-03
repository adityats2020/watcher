package telemetry

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseAgyTranscript(t *testing.T) {
	dir := t.TempDir()
	agyCliDir := filepath.Join(dir, ".gemini", "antigravity-cli", "brain", "sess-1", ".system_generated", "logs")
	if err := os.MkdirAll(agyCliDir, 0755); err != nil {
		t.Fatal(err)
	}
	tPath := filepath.Join(agyCliDir, "transcript.jsonl")

	content := `{"step_index":0,"type":"USER_INPUT","created_at":"2026-12-03T03:00:00Z","content":"hello"}
{"step_index":1,"type":"PLANNER_RESPONSE","created_at":"2026-12-03T03:00:05Z","input_tokens":20000,"cache_read_tokens":0,"output_tokens":500}
{"step_index":2,"type":"PLANNER_RESPONSE","created_at":"2026-12-03T03:00:35Z","input_tokens":1500,"cache_read_tokens":20000,"output_tokens":400}
{"step_index":3,"type":"PLANNER_RESPONSE","created_at":"2026-12-03T03:25:35Z","input_tokens":30000,"cache_read_tokens":0,"output_tokens":600}
{"step_index":4,"type":"PLANNER_RESPONSE","created_at":"2026-12-03T03:26:00Z","input_tokens":12000,"cache_read_tokens":0,"output_tokens":300}
`
	if err := os.WriteFile(tPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := ParseTranscriptMetrics(tPath, "", nil)
	if err != nil {
		t.Fatalf("ParseTranscriptMetrics failed: %v", err)
	}

	if m.Agent != "agy-cli" {
		t.Errorf("expected agent agy-cli, got %s", m.Agent)
	}
	if m.TurnCount != 4 {
		t.Fatalf("expected 4 turns, got %d", m.TurnCount)
	}
	if m.TotalInput != 63500 {
		t.Errorf("expected TotalInput 63500, got %d", m.TotalInput)
	}
	if m.TotalCacheRead != 20000 {
		t.Errorf("expected TotalCacheRead 20000, got %d", m.TotalCacheRead)
	}
	if m.TotalOutput != 1800 {
		t.Errorf("expected TotalOutput 1800, got %d", m.TotalOutput)
	}
	if m.PeakContextTokens != 30000 {
		t.Errorf("expected PeakContextTokens 30000, got %d", m.PeakContextTokens)
	}
	if m.LastContextTokens != 12000 {
		t.Errorf("expected LastContextTokens 12000, got %d", m.LastContextTokens)
	}
	// Turn 3 -> Turn 4 dropped from 30000 to 12000 (>35% drop) -> CompactionDetected
	if m.CompactionCount != 1 {
		t.Errorf("expected CompactionCount 1, got %d", m.CompactionCount)
	}
	// Turn 2 -> Turn 3 had a 25 minute idle gap
	if m.Turns[2].IdleGap != 25*time.Minute {
		t.Errorf("expected 25m idle gap on turn 3, got %v", m.Turns[2].IdleGap)
	}

	expectedRatio := 20000.0 / 83500.0
	if math.Abs(m.CacheHitRatio-expectedRatio) > 1e-6 {
		t.Errorf("expected CacheHitRatio %f, got %f", expectedRatio, m.CacheHitRatio)
	}
	if m.EstimatedCostUSD <= 0 {
		t.Errorf("expected positive EstimatedCostUSD, got %f", m.EstimatedCostUSD)
	}
}

func TestParseClaudeTranscript(t *testing.T) {
	dir := t.TempDir()
	tPath := filepath.Join(dir, "claude-session.jsonl")

	content := `{"type":"user","timestamp":"2026-12-03T03:00:00Z","message":{"role":"user","content":"fix bug"}}
{"type":"assistant","timestamp":"2026-12-03T03:00:05Z","message":{"model":"claude-sonnet-4-5","usage":{"input_tokens":100,"cache_creation_input_tokens":25000,"cache_read_input_tokens":0,"output_tokens":400}}}
{"type":"assistant","timestamp":"2026-12-03T03:00:25Z","message":{"model":"claude-sonnet-4-5","usage":{"input_tokens":50,"cache_creation_input_tokens":1000,"cache_read_input_tokens":25000,"output_tokens":500}}}
{"type":"system","subtype":"compact_boundary","timestamp":"2026-12-03T03:01:00Z"}
{"type":"assistant","timestamp":"2026-12-03T03:01:10Z","message":{"model":"claude-sonnet-4-5","usage":{"input_tokens":50,"cache_creation_input_tokens":8000,"cache_read_input_tokens":0,"output_tokens":300}}}
`
	if err := os.WriteFile(tPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := ParseTranscriptMetrics(tPath, "claude-code", nil)
	if err != nil {
		t.Fatalf("ParseTranscriptMetrics failed: %v", err)
	}

	if m.Agent != "claude-code" {
		t.Errorf("expected agent claude-code, got %s", m.Agent)
	}
	if m.Model != "claude-sonnet-4-5" {
		t.Errorf("expected model claude-sonnet-4-5, got %s", m.Model)
	}
	if m.TurnCount != 3 {
		t.Fatalf("expected 3 turns, got %d", m.TurnCount)
	}
	if m.TotalCacheRead != 25000 {
		t.Errorf("expected TotalCacheRead 25000, got %d", m.TotalCacheRead)
	}
	if m.TotalCacheWrite != 34000 {
		t.Errorf("expected TotalCacheWrite 34000, got %d", m.TotalCacheWrite)
	}
	if m.CompactionCount != 1 {
		t.Errorf("expected CompactionCount 1, got %d", m.CompactionCount)
	}
}
