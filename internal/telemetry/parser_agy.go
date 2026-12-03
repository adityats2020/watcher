package telemetry

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type agyRawLine struct {
	StepIndex       int    `json:"step_index"`
	Source          string `json:"source"`
	Type            string `json:"type"`
	Status          string `json:"status"`
	CreatedAt       string `json:"created_at"`
	Timestamp       string `json:"timestamp"`
	Model           string `json:"model"`
	InputTokens     int64  `json:"input_tokens"`
	CacheReadTokens int64  `json:"cache_read_tokens"`
	OutputTokens    int64  `json:"output_tokens"`
}

// ParseAgyTranscript parses Antigravity CLI or Antigravity App transcript.jsonl token receipts.
func ParseAgyTranscript(filePath, agentHint string, pricing map[string]ModelPricing) (*SessionMetrics, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	agent := detectAgySurface(filePath, agentHint)
	metrics := &SessionMetrics{
		TranscriptPath: filePath,
		Agent:          agent,
	}

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)

	var prevTurn *TurnUsage
	var pendingCompaction bool

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var raw agyRawLine
		if err := json.Unmarshal(line, &raw); err != nil {
			continue
		}

		if raw.Type == "CHECKPOINT" {
			pendingCompaction = true
			continue
		}

		if raw.Type != "PLANNER_RESPONSE" {
			continue
		}

		// Skip empty/synthetic responses without token fields
		if raw.InputTokens == 0 && raw.CacheReadTokens == 0 && raw.OutputTokens == 0 {
			continue
		}

		ts := parseFlexibleTimestamp(raw.CreatedAt, raw.Timestamp)
		ctxTokens := raw.InputTokens + raw.CacheReadTokens

		turn := TurnUsage{
			StepIndex:       raw.StepIndex,
			Timestamp:       ts,
			Model:           raw.Model,
			InputTokens:     raw.InputTokens,
			CacheReadTokens: raw.CacheReadTokens,
			OutputTokens:    raw.OutputTokens,
			ContextTokens:   ctxTokens,
		}

		if raw.Model != "" && metrics.Model == "" {
			metrics.Model = raw.Model
		}

		if prevTurn != nil {
			if !ts.IsZero() && !prevTurn.Timestamp.IsZero() {
				turn.IdleGap = ts.Sub(prevTurn.Timestamp)
			}
			// Detect native auto-compaction via sharp context drop (>35%) from a meaningful context (>=20K)
			if prevTurn.ContextTokens >= 20000 && ctxTokens < int64(float64(prevTurn.ContextTokens)*0.65) {
				turn.CompactionDetected = true
			}
		}

		if pendingCompaction {
			turn.CompactionDetected = true
			pendingCompaction = false
		}

		metrics.Turns = append(metrics.Turns, turn)
		prevTurn = &metrics.Turns[len(metrics.Turns)-1]
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	metrics.ComputeAggregates(pricing)
	return metrics, nil
}

func detectAgySurface(filePath, agentHint string) string {
	lowerHint := strings.ToLower(agentHint)
	if strings.Contains(lowerHint, "app") {
		return "agy-app"
	}
	if strings.Contains(lowerHint, "cli") {
		return "agy-cli"
	}
	norm := strings.ToLower(filepath.ToSlash(filePath))
	if strings.Contains(norm, "antigravity-cli") {
		return "agy-cli"
	}
	if strings.Contains(norm, "antigravity/brain") {
		return "agy-app"
	}
	if agentHint != "" {
		return agentHint
	}
	return "agy"
}

func parseFlexibleTimestamp(candidates ...string) time.Time {
	for _, s := range candidates {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
