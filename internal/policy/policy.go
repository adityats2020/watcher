package policy

import (
	"fmt"
	"strings"
	"time"

	"github.com/adityats2020/watcher/internal/telemetry"
)

// Decision represents Watcher's recommended context action for an active session.
type Decision string

const (
	DecisionKeepWarm           Decision = "KEEP_WARM"
	DecisionCheckpointOnly     Decision = "CHECKPOINT_ONLY"
	DecisionCheckpointAndReset Decision = "CHECKPOINT_AND_RESET"
)

// Preset tunes how aggressively Watcher recommends clean-slate resets.
type Preset string

const (
	PresetConservative Preset = "conservative"
	PresetBalanced     Preset = "balanced"
	PresetAggressive   Preset = "aggressive"
)

// ToolProfile defines cache TTL and compaction thresholds for a specific AI CLI tool.
type ToolProfile struct {
	Name                   string
	CacheTTL               time.Duration
	AutoCompactCliff       int64
	WarmMinContextForReset int64
	ColdMinContextForReset int64
	TopicReloadTokens      int64
}

// ProfileForAgent returns the empirical cache & compaction profile for an agent.
func ProfileForAgent(agent string, preset Preset) ToolProfile {
	a := strings.ToLower(agent)
	var p ToolProfile

	switch {
	case strings.Contains(a, "claude"):
		p = ToolProfile{
			Name:                   "claude-code",
			CacheTTL:               5 * time.Minute,
			AutoCompactCliff:       200_000,
			WarmMinContextForReset: 100_000,
			ColdMinContextForReset: 20_000,
			TopicReloadTokens:      1_500,
		}
	default: // agy-cli, agy-app, agy
		p = ToolProfile{
			Name:                   "agy",
			CacheTTL:               15 * time.Minute,
			AutoCompactCliff:       120_000,
			WarmMinContextForReset: 80_000,
			ColdMinContextForReset: 25_000,
			TopicReloadTokens:      1_500,
		}
	}

	switch preset {
	case PresetConservative:
		p.WarmMinContextForReset = int64(float64(p.WarmMinContextForReset) * 1.35)
		p.ColdMinContextForReset = int64(float64(p.ColdMinContextForReset) * 1.5)
	case PresetAggressive:
		p.WarmMinContextForReset = int64(float64(p.WarmMinContextForReset) * 0.65)
		p.ColdMinContextForReset = int64(float64(p.ColdMinContextForReset) * 0.65)
	}

	return p
}

// EvalOptions controls how Evaluate scores the current session state.
type EvalOptions struct {
	Preset            Preset
	MilestoneComplete bool
	TopicSwitch       bool
	Config            UserConfig
}

// Recommendation is the policy engine's actionable output.
type Recommendation struct {
	Decision            Decision      `json:"decision"`
	Reason              string        `json:"reason"`
	EstimatedSavingsPct float64       `json:"estimated_savings_pct"`
	CacheWarm           bool          `json:"cache_warm"`
	IdleDuration        time.Duration `json:"idle_duration"`
	ContextTokens       int64         `json:"context_tokens"`
	CliffRatio          float64       `json:"cliff_ratio"`
	Profile             string        `json:"profile"`
}

// Evaluate determines whether to keep a warm cache alive, checkpoint in-place, or checkpoint + reset.
func Evaluate(metrics *telemetry.SessionMetrics, now time.Time, opts EvalOptions) Recommendation {
	if opts.Preset == "" {
		opts.Preset = PresetBalanced
	}

	agent := "agy"
	if metrics != nil && metrics.Agent != "" {
		agent = metrics.Agent
	}
	prof := ProfileForAgent(agent, opts.Preset)
	if opts.Config.CheckpointTokens > 0 {
		prof.WarmMinContextForReset = opts.Config.CheckpointTokens
	}

	if metrics == nil || metrics.TurnCount == 0 {
		return Recommendation{
			Decision:  DecisionKeepWarm,
			Reason:    "New or empty session; no context bloat to reset.",
			CacheWarm: true,
			Profile:   prof.Name,
		}
	}

	ctx := metrics.LastContextTokens
	if ctx == 0 {
		ctx = metrics.PeakContextTokens
	}

	var idle time.Duration
	if !metrics.LastTurnAt.IsZero() && !now.IsZero() && now.After(metrics.LastTurnAt) {
		idle = now.Sub(metrics.LastTurnAt)
	}

	cacheWarm := idle <= prof.CacheTTL
	cliffRatio := 0.0
	if prof.AutoCompactCliff > 0 {
		cliffRatio = float64(ctx) / float64(prof.AutoCompactCliff)
	}

	savingsPct := 0.0
	if ctx > prof.TopicReloadTokens && ctx > 0 {
		savingsPct = (1.0 - float64(prof.TopicReloadTokens)/float64(ctx)) * 100.0
	}

	// 1. Topic switch always benefits from a clean-slate reset after checkpointing
	if opts.TopicSwitch && ctx > prof.TopicReloadTokens {
		return Recommendation{
			Decision:            DecisionCheckpointAndReset,
			Reason:              fmt.Sprintf("Topic switch with %dk active tokens; checkpoint and reset avoids cross-topic pollution.", ctx/1000),
			EstimatedSavingsPct: savingsPct,
			CacheWarm:           cacheWarm,
			IdleDuration:        idle,
			ContextTokens:       ctx,
			CliffRatio:          cliffRatio,
			Profile:             prof.Name,
		}
	}

	// 2. Cold-cache expiry: resuming pays full uncached prefill anyway
	if !cacheWarm && ctx >= prof.ColdMinContextForReset {
		return Recommendation{
			Decision:            DecisionCheckpointAndReset,
			Reason:              fmt.Sprintf("Prompt cache expired (idle %s > %s TTL) with %dk context; reloading topic.md saves ~%.0f%% prefill.", idle.Round(time.Minute), prof.CacheTTL, ctx/1000, savingsPct),
			EstimatedSavingsPct: savingsPct,
			CacheWarm:           false,
			IdleDuration:        idle,
			ContextTokens:       ctx,
			CliffRatio:          cliffRatio,
			Profile:             prof.Name,
		}
	}

	// 3. Approaching lossy auto-compact cliff (>= 85%) or exceeding universal user token/turn threshold
	if cliffRatio >= 0.85 {
		return Recommendation{
			Decision:            DecisionCheckpointAndReset,
			Reason:              fmt.Sprintf("Context at %dk (%.0f%% of %dk auto-compact cliff); checkpoint MADR/state and reset before lossy compaction.", ctx/1000, cliffRatio*100, prof.AutoCompactCliff/1000),
			EstimatedSavingsPct: savingsPct,
			CacheWarm:           cacheWarm,
			IdleDuration:        idle,
			ContextTokens:       ctx,
			CliffRatio:          cliffRatio,
			Profile:             prof.Name,
		}
	}
	if opts.Config.CheckpointTokens > 0 && ctx >= opts.Config.CheckpointTokens {
		return Recommendation{
			Decision:            DecisionCheckpointAndReset,
			Reason:              fmt.Sprintf("Context (%dk) reached user checkpoint_tokens (%dk); checkpoint and reset.", ctx/1000, opts.Config.CheckpointTokens/1000),
			EstimatedSavingsPct: savingsPct,
			CacheWarm:           cacheWarm,
			IdleDuration:        idle,
			ContextTokens:       ctx,
			CliffRatio:          cliffRatio,
			Profile:             prof.Name,
		}
	}
	if opts.Config.CheckpointTurns > 0 && metrics.TurnCount >= opts.Config.CheckpointTurns {
		return Recommendation{
			Decision:            DecisionCheckpointAndReset,
			Reason:              fmt.Sprintf("Session reached %d turns (checkpoint_turns=%d); checkpoint and reset.", metrics.TurnCount, opts.Config.CheckpointTurns),
			EstimatedSavingsPct: savingsPct,
			CacheWarm:           cacheWarm,
			IdleDuration:        idle,
			ContextTokens:       ctx,
			CliffRatio:          cliffRatio,
			Profile:             prof.Name,
		}
	}

	// 4. Explicit milestone completion above warm reset threshold
	if opts.MilestoneComplete {
		if ctx >= prof.WarmMinContextForReset {
			return Recommendation{
				Decision:            DecisionCheckpointAndReset,
				Reason:              fmt.Sprintf("Milestone complete at %dk tokens; checkpoint and reset to shed stale tool logs.", ctx/1000),
				EstimatedSavingsPct: savingsPct,
				CacheWarm:           cacheWarm,
				IdleDuration:        idle,
				ContextTokens:       ctx,
				CliffRatio:          cliffRatio,
				Profile:             prof.Name,
			}
		}
		return Recommendation{
			Decision:      DecisionCheckpointOnly,
			Reason:        fmt.Sprintf("Milestone complete, but cache is warm and context (%dk) is below reset threshold (%dk); checkpoint in-place and keep warm.", ctx/1000, prof.WarmMinContextForReset/1000),
			CacheWarm:     cacheWarm,
			IdleDuration:  idle,
			ContextTokens: ctx,
			CliffRatio:    cliffRatio,
			Profile:       prof.Name,
		}
	}

	// 5. Default: protect warm prompt cache
	return Recommendation{
		Decision:      DecisionKeepWarm,
		Reason:        fmt.Sprintf("Cache is warm (%dk context, %.0f%% of cliff); keep session alive to preserve prompt cache discount.", ctx/1000, cliffRatio*100),
		CacheWarm:     cacheWarm,
		IdleDuration:  idle,
		ContextTokens: ctx,
		CliffRatio:    cliffRatio,
		Profile:       prof.Name,
	}
}
