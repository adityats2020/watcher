package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/adityats2020/watcher/internal/checkpoint"
	"github.com/adityats2020/watcher/internal/policy"
	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/steering"
	"github.com/adityats2020/watcher/internal/telemetry"
	"github.com/adityats2020/watcher/internal/topic"
)

type statsEntry struct {
	TopicID        string                    `json:"topic_id,omitempty"`
	SessionID      string                    `json:"session_id,omitempty"`
	Metrics        *telemetry.SessionMetrics `json:"metrics"`
	Recommendation policy.Recommendation     `json:"recommendation"`
}

func cmdStats() {
	fs := flag.NewFlagSet("stats", flag.ExitOnError)
	topicID := fs.String("topic", "", "Filter to a specific topic ID")
	sessionID := fs.String("session", "", "Inspect a specific session ID")
	transcriptPath := fs.String("transcript", "", "Inspect a specific transcript JSONL file directly")
	agentHint := fs.String("agent", "", "Agent hint for pricing/profile (agy-cli, agy-app, claude-code)")
	presetStr := fs.String("preset", "balanced", "Policy preset: conservative, balanced, or aggressive")
	all := fs.Bool("all", false, "Scan all local Antigravity and Claude transcripts on disk")
	jsonOut := fs.Bool("json", false, "Output JSON")
	_ = fs.Parse(os.Args[2:])

	root := getRoot()
	pricing := telemetry.LoadPricingTable(root)
	userCfg := policy.LoadUserConfig(root)
	preset := policy.Preset(strings.ToLower(*presetStr))
	now := time.Now().UTC()

	var entries []statsEntry

	if *transcriptPath != "" {
		m, err := telemetry.ParseTranscriptMetrics(*transcriptPath, *agentHint, pricing)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing transcript %s: %v\n", *transcriptPath, err)
			os.Exit(1)
		}
		rec := policy.Evaluate(m, now, policy.EvalOptions{Preset: preset, Config: userCfg})
		entries = append(entries, statsEntry{Metrics: m, Recommendation: rec})
	} else if *all {
		paths := discoverAllLocalTranscripts()
		for _, p := range paths {
			m, err := telemetry.ParseTranscriptMetrics(p, *agentHint, pricing)
			if err != nil || m.TurnCount == 0 {
				continue
			}
			rec := policy.Evaluate(m, now, policy.EvalOptions{Preset: preset, Config: userCfg})
			entries = append(entries, statsEntry{Metrics: m, Recommendation: rec})
		}
	} else {
		targetTopicID := *topicID
		if targetTopicID == "" {
			if t, err := steering.GetActiveTopic(root); err == nil && t != nil {
				targetTopicID = t.ID
			}
		}
		if targetTopicID == "" {
			fmt.Println("No active topic. Pass --topic <id>, --transcript <path>, or --all.")
			os.Exit(1)
		}

		records, _ := session.ListSessions(root, targetTopicID)
		for _, r := range records {
			if *sessionID != "" && r.SessionID != *sessionID {
				continue
			}
			tPath := r.TranscriptPath
			if tPath == "" {
				tPath = session.FindAgentTranscriptPath(root, targetTopicID, r.SessionID, r.Agent, "")
			}
			if tPath == "" {
				continue
			}
			hint := *agentHint
			if hint == "" {
				hint = r.Agent
			}
			m, err := telemetry.ParseTranscriptMetrics(tPath, hint, pricing)
			if err != nil || m.TurnCount == 0 {
				continue
			}
			m.SessionID = r.SessionID
			rec := policy.Evaluate(m, now, policy.EvalOptions{Preset: preset, Config: userCfg})
			entries = append(entries, statsEntry{
				TopicID:        targetTopicID,
				SessionID:      r.SessionID,
				Metrics:        m,
				Recommendation: rec,
			})
		}
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(entries)
		return
	}

	if len(entries) == 0 {
		fmt.Println("No transcript telemetry found. Try 'watcher stats --all' or pass '--transcript <path>'.")
		return
	}

	var totalIn, totalCached, totalOut int64
	var totalCost float64
	var totalCompactions int

	fmt.Printf("Watcher Token & Cost Telemetry (%d session(s))\n", len(entries))
	fmt.Println(strings.Repeat("─", 84))
	for _, e := range entries {
		m := e.Metrics
		totalIn += m.TotalInput
		totalCached += m.TotalCacheRead
		totalOut += m.TotalOutput
		totalCost += m.EstimatedCostUSD
		totalCompactions += m.CompactionCount

		label := m.Agent
		if e.SessionID != "" {
			label = fmt.Sprintf("%s (%s)", e.SessionID, m.Agent)
		} else if m.TranscriptPath != "" {
			label = fmt.Sprintf("%s (%s)", filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(m.TranscriptPath)))), m.Agent)
		}
		fmt.Printf("• %s\n", label)
		fmt.Printf("  Turns: %d │ Fresh In: %s │ Cached: %s (%.1f%%) │ Out: %s │ Peak Ctx: %s │ Compactions: %d │ Est: $%.4f\n",
			m.TurnCount,
			formatTokensCompact(m.TotalInput),
			formatTokensCompact(m.TotalCacheRead),
			m.CacheHitRatio*100,
			formatTokensCompact(m.TotalOutput),
			formatTokensCompact(m.PeakContextTokens),
			m.CompactionCount,
			m.EstimatedCostUSD,
		)
		fmt.Printf("  Policy [%s]: %s — %s\n", e.Recommendation.Profile, e.Recommendation.Decision, e.Recommendation.Reason)
	}
	fmt.Println(strings.Repeat("─", 84))
	totalPrompt := totalIn + totalCached
	overallHit := 0.0
	if totalPrompt > 0 {
		overallHit = float64(totalCached) / float64(totalPrompt) * 100.0
	}
	fmt.Printf("TOTAL: Fresh In %s │ Cached %s (%.1f%% hit) │ Out %s │ Compactions %d │ Est. Cost $%.4f\n",
		formatTokensCompact(totalIn),
		formatTokensCompact(totalCached),
		overallHit,
		formatTokensCompact(totalOut),
		totalCompactions,
		totalCost,
	)
}

func cmdHook() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "Usage: watcher hook <pre-compact|session-end|pre-prompt> [--topic <id>] [--transcript <path>] [--agent <name>]")
		os.Exit(1)
	}
	event := os.Args[2]
	fs := flag.NewFlagSet("hook", flag.ExitOnError)
	topicID := fs.String("topic", "", "Topic ID (defaults to active topic)")
	transcriptPath := fs.String("transcript", "", "Transcript path")
	agent := fs.String("agent", "agy", "Agent name")
	presetStr := fs.String("preset", "balanced", "Policy preset")
	_ = fs.Parse(os.Args[3:])

	root := getRoot()
	var t *topic.Topic
	var err error
	if *topicID != "" {
		t, err = topic.FindTopicByID(root, *topicID)
	} else {
		t, err = steering.GetActiveTopic(root)
	}
	if err != nil || t == nil {
		return
	}

	tPath := *transcriptPath
	var hookPayload struct {
		Reason         string `json:"reason"`
		TranscriptPath string `json:"transcript_path"`
	}
	if stat, statErr := os.Stdin.Stat(); statErr == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
		if data, readErr := io.ReadAll(io.LimitReader(os.Stdin, 65536)); readErr == nil && len(data) > 0 {
			_ = json.Unmarshal(data, &hookPayload)
		}
	}
	if tPath == "" && hookPayload.TranscriptPath != "" {
		tPath = hookPayload.TranscriptPath
	}
	if tPath == "" {
		tPath = resolveTelemetryTranscriptPath(root, "", os.Getenv("WATCHER_SESSION_ID"))
	}

	userCfg := policy.LoadUserConfig(root)

	switch event {
	case "pre-compact":
		mut := checkpoint.NewMutator()
		_, _ = mut.CreateSnapshot(root, t)
		chkID, err := mut.AppendCheckpoint(t, *agent, "Auto-checkpoint before native context compaction (PreCompact hook)")
		if err == nil {
			fmt.Printf("Watcher PreCompact: saved %s to %s\n", chkID, t.ID)
		}
	case "session-end":
		if strings.EqualFold(hookPayload.Reason, "clear") {
			mut := checkpoint.NewMutator()
			_, _ = mut.CreateSnapshot(root, t)
			_, _ = mut.AppendCheckpoint(t, *agent, "Auto-checkpoint before /clear (SessionEnd hook)")
		}
		_ = session.SyncSessionFromTranscript(session.SyncOptions{
			RootDir:          root,
			TopicID:          t.ID,
			Agent:            *agent,
			TranscriptPath:   tPath,
			WatcherSessionID: os.Getenv("WATCHER_SESSION_ID"),
			AllowHeuristic:   true,
		})
	case "pre-prompt":
		if tPath == "" {
			return
		}
		m, err := telemetry.ParseTranscriptMetrics(tPath, *agent, telemetry.LoadPricingTable(root))
		if err != nil || m.TurnCount == 0 {
			return
		}
		rec := policy.Evaluate(m, time.Now().UTC(), policy.EvalOptions{
			Preset: policy.Preset(strings.ToLower(*presetStr)),
			Config: userCfg,
		})
		if rec.Decision == policy.DecisionCheckpointAndReset {
			fmt.Printf("[Watcher Policy] %s: %s\n", rec.Decision, rec.Reason)
		}
	default:
		fmt.Fprintf(os.Stderr, "Unknown hook event: %s (expected pre-compact, session-end, or pre-prompt)\n", event)
		os.Exit(1)
	}
}

func discoverAllLocalTranscripts() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var results []string
	for _, sub := range []string{"antigravity", "antigravity-cli"} {
		pattern := filepath.Join(home, ".gemini", sub, "brain", "*", ".system_generated", "logs", "transcript.jsonl")
		if matches, err := filepath.Glob(pattern); err == nil {
			results = append(results, matches...)
		}
	}
	claudePattern := filepath.Join(home, ".claude", "projects", "*", "*.jsonl")
	if matches, err := filepath.Glob(claudePattern); err == nil {
		results = append(results, matches...)
	}
	sort.Strings(results)
	return results
}

func formatTokensCompact(n int64) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.2fM", float64(n)/1_000_000.0)
	}
	if n >= 1_000 {
		return fmt.Sprintf("%.1fk", float64(n)/1_000.0)
	}
	return fmt.Sprintf("%d", n)
}
