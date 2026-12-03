package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TurnUsage captures token and timing telemetry for a single model turn.
type TurnUsage struct {
	StepIndex          int           `json:"step_index"`
	Timestamp          time.Time     `json:"timestamp,omitempty"`
	Model              string        `json:"model,omitempty"`
	InputTokens        int64         `json:"input_tokens"`
	CacheReadTokens    int64         `json:"cache_read_tokens"`
	CacheWriteTokens   int64         `json:"cache_write_tokens"`
	OutputTokens       int64         `json:"output_tokens"`
	ContextTokens      int64         `json:"context_tokens"`
	IdleGap            time.Duration `json:"idle_gap_ns,omitempty"`
	CompactionDetected bool          `json:"compaction_detected,omitempty"`
}

// SessionMetrics aggregates token usage, caching efficiency, and estimated cost for a session.
type SessionMetrics struct {
	SessionID         string      `json:"session_id,omitempty"`
	TranscriptPath    string      `json:"transcript_path,omitempty"`
	Agent             string      `json:"agent"`
	Model             string      `json:"model,omitempty"`
	TurnCount         int         `json:"turn_count"`
	Turns             []TurnUsage `json:"turns,omitempty"`
	TotalInput        int64       `json:"total_input"`
	TotalCacheRead    int64       `json:"total_cache_read"`
	TotalCacheWrite   int64       `json:"total_cache_write"`
	TotalOutput       int64       `json:"total_output"`
	PeakContextTokens int64       `json:"peak_context_tokens"`
	LastContextTokens int64       `json:"last_context_tokens"`
	CacheHitRatio     float64     `json:"cache_hit_ratio"`
	CompactionCount   int         `json:"compaction_count"`
	EstimatedCostUSD  float64     `json:"estimated_cost_usd"`
	FirstTurnAt       time.Time   `json:"first_turn_at,omitempty"`
	LastTurnAt        time.Time   `json:"last_turn_at,omitempty"`
}

// ModelPricing defines per-1M-token rates in USD.
type ModelPricing struct {
	InputPer1M      float64 `json:"input_per_1m"`
	CacheReadPer1M  float64 `json:"cache_read_per_1m"`
	CacheWritePer1M float64 `json:"cache_write_per_1m"`
	OutputPer1M     float64 `json:"output_per_1m"`
}

// DefaultPricingTable returns baseline USD per-1M-token pricing for supported models and tools.
func DefaultPricingTable() map[string]ModelPricing {
	return map[string]ModelPricing{
		// Antigravity / Gemini defaults (Gemini 2.5/3/4 Pro-tier & Flash-tier estimates)
		"agy": {
			InputPer1M:      1.25,
			CacheReadPer1M:  0.3125, // 75% cached read discount
			CacheWritePer1M: 1.25,
			OutputPer1M:     10.00,
		},
		"gemini-pro": {
			InputPer1M:      1.25,
			CacheReadPer1M:  0.3125,
			CacheWritePer1M: 1.25,
			OutputPer1M:     10.00,
		},
		"gemini-flash": {
			InputPer1M:      0.15,
			CacheReadPer1M:  0.0375,
			CacheWritePer1M: 0.15,
			OutputPer1M:     0.60,
		},
		// Claude Code defaults
		"claude-code": {
			InputPer1M:      3.00,
			CacheReadPer1M:  0.30, // 90% cached read discount
			CacheWritePer1M: 3.75, // 1.25x 5m cache write
			OutputPer1M:     15.00,
		},
		"claude-sonnet": {
			InputPer1M:      3.00,
			CacheReadPer1M:  0.30,
			CacheWritePer1M: 3.75,
			OutputPer1M:     15.00,
		},
		"claude-opus": {
			InputPer1M:      15.00,
			CacheReadPer1M:  1.50,
			CacheWritePer1M: 18.75,
			OutputPer1M:     75.00,
		},
		"claude-haiku": {
			InputPer1M:      0.80,
			CacheReadPer1M:  0.08,
			CacheWritePer1M: 1.00,
			OutputPer1M:     4.00,
		},
	}
}

// LoadPricingTable loads DefaultPricingTable and merges any overrides from <rootDir>/.watcher/pricing.json.
func LoadPricingTable(rootDir string) map[string]ModelPricing {
	table := DefaultPricingTable()
	if rootDir == "" {
		return table
	}
	overridePath := filepath.Join(rootDir, ".watcher", "pricing.json")
	data, err := os.ReadFile(overridePath)
	if err != nil {
		return table
	}
	var overrides map[string]ModelPricing
	if err := json.Unmarshal(data, &overrides); err == nil {
		for k, v := range overrides {
			table[strings.ToLower(k)] = v
		}
	}
	return table
}

// ResolvePricing picks the best matching ModelPricing for a session's model or agent.
func ResolvePricing(agent, model string, table map[string]ModelPricing) ModelPricing {
	if table == nil {
		table = DefaultPricingTable()
	}
	mLower := strings.ToLower(model)
	aLower := strings.ToLower(agent)

	for _, candidate := range []string{mLower, aLower} {
		if candidate == "" {
			continue
		}
		if p, ok := table[candidate]; ok {
			return p
		}
	}

	switch {
	case strings.Contains(mLower, "opus"):
		return table["claude-opus"]
	case strings.Contains(mLower, "haiku"):
		return table["claude-haiku"]
	case strings.Contains(mLower, "sonnet") || strings.Contains(aLower, "claude"):
		return table["claude-code"]
	case strings.Contains(mLower, "flash"):
		return table["gemini-flash"]
	default:
		return table["agy"]
	}
}

// ComputeAggregates populates summary totals, cache hit ratio, and USD cost from Turns.
func (m *SessionMetrics) ComputeAggregates(table map[string]ModelPricing) {
	m.TurnCount = len(m.Turns)
	m.TotalInput = 0
	m.TotalCacheRead = 0
	m.TotalCacheWrite = 0
	m.TotalOutput = 0
	m.PeakContextTokens = 0
	m.LastContextTokens = 0
	m.CompactionCount = 0

	for i, t := range m.Turns {
		m.TotalInput += t.InputTokens
		m.TotalCacheRead += t.CacheReadTokens
		m.TotalCacheWrite += t.CacheWriteTokens
		m.TotalOutput += t.OutputTokens
		if t.ContextTokens > m.PeakContextTokens {
			m.PeakContextTokens = t.ContextTokens
		}
		if i == len(m.Turns)-1 {
			m.LastContextTokens = t.ContextTokens
		}
		if t.CompactionDetected {
			m.CompactionCount++
		}
		if i == 0 || (!t.Timestamp.IsZero() && (m.FirstTurnAt.IsZero() || t.Timestamp.Before(m.FirstTurnAt))) {
			m.FirstTurnAt = t.Timestamp
		}
		if !t.Timestamp.IsZero() && (m.LastTurnAt.IsZero() || t.Timestamp.After(m.LastTurnAt)) {
			m.LastTurnAt = t.Timestamp
		}
	}

	totalPromptTokens := m.TotalInput + m.TotalCacheRead + m.TotalCacheWrite
	if totalPromptTokens > 0 {
		m.CacheHitRatio = float64(m.TotalCacheRead) / float64(totalPromptTokens)
	}

	p := ResolvePricing(m.Agent, m.Model, table)
	m.EstimatedCostUSD = (float64(m.TotalInput)/1_000_000.0)*p.InputPer1M +
		(float64(m.TotalCacheRead)/1_000_000.0)*p.CacheReadPer1M +
		(float64(m.TotalCacheWrite)/1_000_000.0)*p.CacheWritePer1M +
		(float64(m.TotalOutput)/1_000_000.0)*p.OutputPer1M
}
