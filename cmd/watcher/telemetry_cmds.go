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
	"github.com/adityats2020/watcher/internal/hub"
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
		fmt.Fprintln(os.Stderr, "Usage: watcher hook <pre-compact|session-start|session-end|pre-prompt|permission-request|notification|pre-tool|post-tool|stop> [--topic <id>] [--transcript <path>] [--agent <name>]")
		os.Exit(1)
	}
	event := os.Args[2]
	fs := flag.NewFlagSet("hook", flag.ExitOnError)
	topicID := fs.String("topic", "", "Topic ID (defaults to active topic)")
	transcriptPath := fs.String("transcript", "", "Transcript path")
	agent := fs.String("agent", "claude", "Agent name (claude, agy, gemini, codex, copilot)")
	presetStr := fs.String("preset", "balanced", "Policy preset")
	_ = fs.Parse(os.Args[3:])

	var hookPayload struct {
		Reason               string   `json:"reason"`
		Source               string   `json:"source"`
		SessionID            string   `json:"session_id"`
		ConversationID       string   `json:"conversation_id"`
		TranscriptPath       string   `json:"transcript_path"`
		TranscriptPathCC     string   `json:"transcriptPath"`
		Cwd                  string   `json:"cwd"`
		WorkspacePaths       []string `json:"workspacePaths"`
		ToolName             string   `json:"tool_name"`
		ToolNameCC           string   `json:"toolName"`
		ToolInput            any      `json:"tool_input"`
		ToolInputCC          any      `json:"toolInput"`
		NotificationType     string   `json:"notification_type"`
		NotificationTypeCC   string   `json:"notificationType"`
		Message              string   `json:"message"`
		Title                string   `json:"title"`
		Prompt               string   `json:"prompt"`
		LastAssistantMessage string   `json:"last_assistant_message"`
	}
	if stat, statErr := os.Stdin.Stat(); statErr == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
		if data, readErr := io.ReadAll(io.LimitReader(os.Stdin, 65536)); readErr == nil && len(data) > 0 {
			_ = json.Unmarshal(data, &hookPayload)
		}
	}

	root := resolveHookRoot(hookPayload.Cwd, hookPayload.WorkspacePaths)
	var t *topic.Topic
	var err error
	if *topicID != "" {
		t, err = topic.FindTopicByID(root, *topicID)
	} else {
		t, err = steering.GetActiveTopic(root)
	}

	tPath := *transcriptPath
	if tPath == "" {
		if hookPayload.TranscriptPath != "" {
			tPath = hookPayload.TranscriptPath
		} else if hookPayload.TranscriptPathCC != "" {
			tPath = hookPayload.TranscriptPathCC
		}
	}
	if tPath == "" {
		tPath = resolveTelemetryTranscriptPath(root, hookPayload.ConversationID, firstNonEmptyStr(hookPayload.SessionID, os.Getenv("WATCHER_SESSION_ID")))
	}

	toolName := firstNonEmptyStr(hookPayload.ToolName, hookPayload.ToolNameCC)
	toolInput := hookPayload.ToolInput
	if toolInput == nil {
		toolInput = hookPayload.ToolInputCC
	}
	notifType := strings.ToLower(strings.TrimSpace(firstNonEmptyStr(hookPayload.NotificationType, hookPayload.NotificationTypeCC)))

	resolvedTopicID := ""
	if err == nil && t != nil {
		resolvedTopicID = t.ID
	}
	hookCwd := strings.TrimSpace(hookPayload.Cwd)
	if hookCwd == "" && len(hookPayload.WorkspacePaths) > 0 {
		hookCwd = strings.TrimSpace(hookPayload.WorkspacePaths[0])
	}
	if hookCwd == "" {
		hookCwd, _ = os.Getwd()
	}

	// Record live Session Hub state for all sessions (both Watcher-launched and standalone)
	recordHubHookEvent(root, event, *agent, resolvedTopicID, hookCwd, tPath,
		os.Getenv("WATCHER_SESSION_ID"), firstNonEmptyStr(hookPayload.SessionID, hookPayload.ConversationID),
		toolName, toolInput, notifType, hookPayload.Message, hookPayload.Title, hookPayload.Prompt, hookPayload.LastAssistantMessage)

	// Pure Hub telemetry events do not inject context into the agent
	switch event {
	case "permission-request", "notification", "pre-tool", "post-tool", "stop":
		fmt.Print(formatHookOutput(*agent, event, ""))
		return
	}

	if err != nil || t == nil {
		fmt.Print(formatHookOutput(*agent, event, ""))
		return
	}

	userCfg := policy.LoadUserConfig(root)

	switch event {
	case "pre-compact":
		mut := checkpoint.NewMutator()
		_, _ = mut.CreateSnapshot(root, t)
		_, _ = mut.AppendCheckpoint(t, *agent, "Auto-checkpoint before native context compaction (PreCompact hook)")
		// Soft mode: do not inject instructions into the compaction summarizer; native compaction
		// runs untouched and SessionStart restores the checkpoint note afterward.
		fmt.Print(formatHookOutput(*agent, event, ""))
	case "session-start":
		// After compaction, /clear, or a fresh start, restore the checkpoint note; a resumed
		// session still has it in context.
		text := ""
		if !strings.EqualFold(hookPayload.Source, "resume") {
			text = sessionStartContext(t, hookPayload.Source)
		}
		fmt.Print(formatHookOutput(*agent, event, text))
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
		fmt.Print(formatHookOutput(*agent, event, ""))
	case "pre-prompt":
		if tPath == "" {
			fmt.Print(formatHookOutput(*agent, event, ""))
			return
		}
		m, err := telemetry.ParseTranscriptMetrics(tPath, *agent, telemetry.LoadPricingTable(root))
		if err != nil || m.TurnCount == 0 {
			fmt.Print(formatHookOutput(*agent, event, ""))
			return
		}
		rec := policy.Evaluate(m, time.Now().UTC(), policy.EvalOptions{
			Preset: policy.Preset(strings.ToLower(*presetStr)),
			Config: userCfg,
		})
		text := ""
		if rec.Decision == policy.DecisionCheckpointAndReset {
			text = fmt.Sprintf("[Watcher Policy] %s: %s\n", rec.Decision, rec.Reason)
		}
		fmt.Print(formatHookOutput(*agent, event, text))
	default:
		fmt.Fprintf(os.Stderr, "Unknown hook event: %s (expected pre-compact, session-start, session-end, pre-prompt, permission-request, notification, pre-tool, post-tool, or stop)\n", event)
		os.Exit(1)
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func resolveHookOwnerPID() int {
	ppid := os.Getppid()
	if ppid <= 0 {
		return 0
	}
	snap := hub.SnapshotProcesses()
	if snap == nil {
		return ppid
	}
	chain := snap.AncestorChain(ppid)
	// Walk past transient hook shell wrappers (sh, bash, cmd, powershell, pwsh) to find the long-lived agent PID
	for _, p := range chain {
		low := strings.ToLower(strings.TrimSuffix(filepath.Base(p.Name), ".exe"))
		switch low {
		case "sh", "bash", "zsh", "dash", "cmd", "powershell", "pwsh":
			continue
		default:
			return p.PID
		}
	}
	return ppid
}

func recordHubHookEvent(root, event, agent, topicID, cwd, tPath, watcherSessID, nativeSessID, toolName string, toolInput any, notifType, message, title, prompt, lastAssistantMsg string) {
	ownerPID := resolveHookOwnerPID()
	sessionKey := firstNonEmptyStr(watcherSessID, nativeSessID)
	if sessionKey == "" && ownerPID > 0 {
		sessionKey = fmt.Sprintf("pid-%d", ownerPID)
	}
	if sessionKey == "" {
		return
	}

	if event == "session-end" {
		hub.RemoveHookState(root, sessionKey)
		return
	}

	var state hub.SessionState
	detail := ""
	fullDetail := ""

	switch event {
	case "permission-request":
		state = hub.StatePermission
		detail = hub.FormatToolDetail(toolName, toolInput)
		if detail == "" {
			detail = firstNonEmptyStr(message, title, "Needs permission approval")
		}
		fullDetail = firstNonEmptyStr(message, detail)

	case "notification":
		msg := firstNonEmptyStr(message, title)
		switch {
		case strings.Contains(notifType, "permission") || strings.Contains(strings.ToLower(msg), "permission"):
			state = hub.StatePermission
			detail = firstNonEmptyStr(msg, "Waiting for permission approval")
		case strings.Contains(notifType, "elicitation") || strings.Contains(notifType, "question") || strings.Contains(notifType, "idle"):
			state = hub.StateQuestion
			detail = firstNonEmptyStr(msg, "Waiting for your response")
		default:
			if msg == "" {
				return
			}
			state = hub.StateQuestion
			detail = msg
		}
		fullDetail = detail

	case "pre-tool":
		lowTool := strings.ToLower(strings.TrimSpace(toolName))
		if lowTool == "askuserquestion" || lowTool == "ask_question" || lowTool == "ask_user" {
			state = hub.StateQuestion
			detail = hub.FormatToolDetail(toolName, toolInput)
			if detail == "" {
				detail = "Waiting for your answer"
			}
		} else {
			state = hub.StateWorking
			detail = hub.FormatToolDetail(toolName, toolInput)
			if detail == "" {
				detail = "Running tool..."
			}
		}
		fullDetail = detail

	case "post-tool":
		state = hub.StateWorking
		if toolName != "" {
			detail = fmt.Sprintf("Finished %s · Thinking...", toolName)
		} else {
			detail = "Thinking..."
		}

	case "pre-prompt":
		state = hub.StateWorking
		if p := strings.TrimSpace(prompt); p != "" {
			if len([]rune(p)) > 72 {
				p = string([]rune(p)[:69]) + "..."
			}
			detail = "Working on: " + p
			fullDetail = prompt
		} else {
			detail = "Processing prompt..."
		}

	case "stop":
		if q := hub.ExtractPendingQuestion(lastAssistantMsg); q != "" {
			state = hub.StateQuestion
			detail = q
			fullDetail = lastAssistantMsg
		} else if tPath != "" {
			ts := hub.InspectTranscriptTail(tPath, time.Now().UTC())
			if ts.Valid {
				state = ts.State
				detail = ts.Detail
				fullDetail = ts.FullDetail
			} else {
				state = hub.StateIdle
				detail = "Idle • Ready for prompt"
			}
		} else {
			state = hub.StateIdle
			if lastAssistantMsg != "" {
				detail = lastAssistantMsg
				fullDetail = lastAssistantMsg
			} else {
				detail = "Idle • Ready for prompt"
			}
		}

	case "session-start":
		state = hub.StateIdle
		detail = "Session started • Ready"

	case "pre-compact":
		state = hub.StateWorking
		detail = "Compacting conversation context..."

	default:
		return
	}

	_ = hub.WriteHookState(root, hub.HookStateRecord{
		SessionKey:       sessionKey,
		WatcherSessionID: watcherSessID,
		NativeSessionID:  nativeSessID,
		TopicID:          topicID,
		Agent:            agent,
		PID:              ownerPID,
		Cwd:              cwd,
		TranscriptPath:   tPath,
		State:            state,
		ToolName:         toolName,
		Detail:           detail,
		FullDetail:       fullDetail,
		UpdatedAt:        time.Now().UTC(),
	})
}

// resolveHookRoot resolves the Watcher root for a hook invocation, using the agent's reported
// cwd/workspacePaths when the hook process itself is spawned from a config directory (e.g. ~/.gemini/config).
func resolveHookRoot(payloadCwd string, workspacePaths []string) string {
	dir := strings.TrimSpace(payloadCwd)
	if dir == "" && len(workspacePaths) > 0 {
		dir = strings.TrimSpace(workspacePaths[0])
	}
	if dir != "" && (forceLocal || os.Getenv("WATCHER_LOCAL") == "1") {
		if root, err := topic.FindWatcherRoot(dir); err == nil {
			return root
		}
		return dir
	}
	if tp := strings.TrimSpace(os.Getenv("WATCHER_TOPIC_PATH")); tp != "" {
		if root, err := topic.FindWatcherRoot(filepath.Dir(tp)); err == nil {
			return root
		}
	}
	if home, herr := os.UserHomeDir(); herr == nil && home != "" {
		if info, serr := os.Stat(filepath.Join(home, ".watcher")); serr == nil && info.IsDir() {
			return home
		}
	}
	if dir != "" {
		if root, err := topic.FindWatcherRoot(dir); err == nil {
			return root
		}
	}
	return getRoot()
}

// formatHookOutput formats hook stdout according to each AI CLI's hook protocol:
//   - claude: plain text for session-start/pre-prompt, empty for pre-compact/session-end
//   - agy / antigravity: JSON {"injectSteps":[{"systemMessage":{"systemMessage":...}}]} (or {})
//   - gemini / codex: JSON {"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":...}} (or {})
//   - copilot: JSON {"additionalContext":...} (or {})
func formatHookOutput(agent, event, text string) string {
	a := strings.ToLower(strings.TrimSpace(agent))
	switch a {
	case "agy", "antigravity", "antigravity-agy", "antigravity-cli":
		if text == "" || (event != "session-start" && event != "pre-prompt") {
			return "{}\n"
		}
		payload := map[string]interface{}{
			"injectSteps": []map[string]interface{}{
				{
					"systemMessage": map[string]string{
						"systemMessage": text,
					},
				},
			},
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return "{}\n"
		}
		return string(b) + "\n"
	case "gemini", "gemini-cli", "codex":
		if text == "" || (event != "session-start" && event != "pre-prompt") {
			return "{}\n"
		}
		eventName := "SessionStart"
		if event == "pre-prompt" {
			eventName = "BeforeAgent"
		}
		payload := map[string]interface{}{
			"hookSpecificOutput": map[string]string{
				"hookEventName":     eventName,
				"additionalContext": text,
			},
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return "{}\n"
		}
		return string(b) + "\n"
	case "copilot", "github-copilot":
		if text == "" || (event != "session-start" && event != "pre-prompt") {
			return "{}\n"
		}
		payload := map[string]string{
			"additionalContext": text,
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return "{}\n"
		}
		return string(b) + "\n"
	default:
		// Claude Code (and unknown/generic callers): plain text on stdout for session-start/pre-prompt,
		// empty on pre-compact/session-end so nothing is injected into the compaction summarizer.
		if event == "session-start" || event == "pre-prompt" {
			return text
		}
		return ""
	}
}

// hookNoteLimit keeps hook output under Claude Code's 10,000-character cap on hook text.
const hookNoteLimit = 8000
const nextStepsMaxRunes = 2000

// startupNoteLimit caps the note injected into a brand-new session (source "startup"). Most
// sessions are short and gain little from a long note, and the steering rule already tells the
// agent to read topic.md, so startup gets only the goal, user instructions and next steps.
const startupNoteLimit = 3000

func capRunes(s string, n int, marker string) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n]), "\n") + marker
}

// topicNoteParts splits a topic body (front matter and checkpoint history already removed)
// into the part before "## 2.", the middle (sections 2-3), and "## 4. Next Steps" onward.
func topicNoteParts(body string) (head, middle, next string) {
	head, rest := body, ""
	if i := strings.Index(body, "\n## 2."); i >= 0 {
		head, rest = body[:i], body[i:]
	}
	if i := strings.Index(rest, "\n## 4. Next Steps"); i >= 0 {
		middle, next = rest[:i], rest[i:]
	} else if i := strings.Index(head, "\n## 4. Next Steps"); i >= 0 {
		head, next = head[:i], head[i:]
	} else {
		middle = rest
	}
	return strings.TrimSpace(head), strings.TrimSpace(middle), strings.TrimSpace(next)
}

// topicNoteBody returns the topic body without front matter or the checkpoint history table.
func topicNoteBody(t *topic.Topic) (string, bool) {
	data, err := os.ReadFile(t.FilePath)
	if err != nil {
		return "", false
	}
	body := strings.ReplaceAll(string(data), "\r\n", "\n")
	if strings.HasPrefix(body, "---\n") {
		if end := strings.Index(body[4:], "\n---\n"); end >= 0 {
			body = body[4+end+5:]
		}
	}
	if i := strings.Index(body, "\n## 5. Checkpoint History"); i >= 0 {
		body = body[:i]
	}
	return strings.TrimSpace(body), true
}

// checkpointNote returns the topic's checkpoint note without front matter or the
// checkpoint history table, capped at hookNoteLimit runes. When it is too long, it keeps
// the goal and verbatim user instructions, the next steps, and as many of the NEWEST
// sections 2-3 blocks (ADRs, state) as fit; older blocks are listed by heading only.
func checkpointNote(t *topic.Topic) string {
	body, ok := topicNoteBody(t)
	if !ok {
		return ""
	}
	if len([]rune(body)) <= hookNoteLimit {
		return body
	}
	readMore := " read " + t.FilePath + " for the rest]"
	head, middle, next := topicNoteParts(body)
	head = capRunes(head, hookNoteLimit/2, "\n[... truncated;"+readMore)
	next = capRunes(next, nextStepsMaxRunes, "\n[... next steps truncated;"+readMore)

	// Split the middle into blocks at "## " / "### " headings.
	var blocks []string
	for _, line := range strings.Split(middle, "\n") {
		if len(blocks) == 0 || strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			blocks = append(blocks, line)
			continue
		}
		blocks[len(blocks)-1] += "\n" + line
	}

	// Reserve room for the list of omitted headings (at most omittedListMax runes).
	const omittedListMax = 900
	headingsLen := 0
	for _, blk := range blocks {
		headingsLen += len([]rune(strings.SplitN(blk, "\n", 2)[0])) + 3
	}
	reserve := headingsLen
	if reserve > omittedListMax {
		reserve = omittedListMax
	}
	budget := hookNoteLimit - len([]rune(head)) - len([]rune(next)) - reserve - 250
	keepFrom := len(blocks)
	for i := len(blocks) - 1; i >= 0; i-- {
		n := len([]rune(blocks[i])) + 2
		if n > budget {
			// Keep the start of the newest block that does not fit whole, if there is room.
			if budget > 400 {
				blocks[i] = capRunes(blocks[i], budget-80, "\n[... section truncated;"+readMore)
				keepFrom = i
			}
			break
		}
		budget -= n
		keepFrom = i
	}

	var b strings.Builder
	b.WriteString(head)
	if keepFrom > 0 {
		var omitted strings.Builder
		for _, blk := range blocks[:keepFrom] {
			heading := strings.TrimSpace(strings.SplitN(blk, "\n", 2)[0])
			if strings.HasPrefix(heading, "#") {
				omitted.WriteString("\n- " + heading)
			}
		}
		b.WriteString("\n\n[... middle truncated: older sections omitted;" + readMore)
		b.WriteString(capRunes(omitted.String(), omittedListMax, "\n- ..."))
	}
	for _, blk := range blocks[keepFrom:] {
		b.WriteString("\n\n" + strings.TrimSpace(blk))
	}
	if next != "" {
		b.WriteString("\n\n" + next)
	}
	return capRunes(b.String(), hookNoteLimit, "\n[... note truncated;"+readMore)
}

// startupNote is the short note for a brand-new session: goal, user instructions and next steps.
func startupNote(t *topic.Topic) string {
	body, ok := topicNoteBody(t)
	if !ok || body == "" {
		return ""
	}
	head, middle, next := topicNoteParts(body)
	readMore := " read " + t.FilePath + " for decisions and current state]"
	nextBudget := startupNoteLimit / 3
	next = capRunes(next, nextBudget, "\n[... next steps truncated;"+readMore)
	head = capRunes(head, startupNoteLimit-len([]rune(next))-200, "\n[... truncated;"+readMore)
	note := head
	if middle != "" {
		note += "\n\n[Decisions (MADR) and current state omitted at startup;" + readMore
	}
	if next != "" {
		note += "\n\n" + next
	}
	return note
}

// sessionStartContext is the SessionStart hook's output: the checkpoint note, restored into
// a new or compacted context. source is the agent's SessionStart source ("startup", "clear",
// "compact", ...): a brand-new session gets the short startup note.
func sessionStartContext(t *topic.Topic, source string) string {
	note := ""
	if strings.EqualFold(source, "startup") {
		note = startupNote(t)
	} else {
		note = checkpointNote(t)
	}
	if note == "" {
		return ""
	}
	return fmt.Sprintf("Watcher checkpoint note for the current work (%s). It records rules, decisions and progress from earlier in this work; continue from it and keep it up to date:\n\n%s\n", t.FilePath, note)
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
