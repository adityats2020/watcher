package telemetry

import (
	"bufio"
	"encoding/json"
	"os"
)

type claudeUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
}

type claudeRawLine struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	Timestamp string `json:"timestamp"`
	CreatedAt string `json:"created_at"`
	Message   *struct {
		Model string       `json:"model"`
		Usage *claudeUsage `json:"usage"`
	} `json:"message"`
	Usage *claudeUsage `json:"usage"` // claude -p --output-format json top-level usage
}

// ParseClaudeTranscript parses Claude Code JSONL or `claude -p --output-format json` telemetry.
func ParseClaudeTranscript(filePath, agentHint string, pricing map[string]ModelPricing) (*SessionMetrics, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	agent := "claude-code"
	if agentHint != "" {
		agent = agentHint
	}

	metrics := &SessionMetrics{
		TranscriptPath: filePath,
		Agent:          agent,
	}

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)

	var prevTurn *TurnUsage
	var pendingCompaction bool
	step := 0

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var raw claudeRawLine
		if err := json.Unmarshal(line, &raw); err != nil {
			continue
		}

		if raw.Type == "system" && raw.Subtype == "compact_boundary" {
			pendingCompaction = true
			continue
		}

		var u *claudeUsage
		var model string
		if raw.Message != nil && raw.Message.Usage != nil {
			u = raw.Message.Usage
			model = raw.Message.Model
		} else if raw.Usage != nil {
			u = raw.Usage
		}

		if u == nil {
			continue
		}

		if u.InputTokens == 0 && u.CacheReadInputTokens == 0 && u.CacheCreationInputTokens == 0 && u.OutputTokens == 0 {
			continue
		}

		step++
		ts := parseFlexibleTimestamp(raw.Timestamp, raw.CreatedAt)
		ctxTokens := u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens

		turn := TurnUsage{
			StepIndex:        step,
			Timestamp:        ts,
			Model:            model,
			InputTokens:      u.InputTokens,
			CacheReadTokens:  u.CacheReadInputTokens,
			CacheWriteTokens: u.CacheCreationInputTokens,
			OutputTokens:     u.OutputTokens,
			ContextTokens:    ctxTokens,
		}

		if model != "" && metrics.Model == "" {
			metrics.Model = model
		}

		if prevTurn != nil {
			if !ts.IsZero() && !prevTurn.Timestamp.IsZero() {
				turn.IdleGap = ts.Sub(prevTurn.Timestamp)
			}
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
