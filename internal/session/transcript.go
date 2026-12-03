package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/adityats2020/watcher/internal/telemetry"
)

// GetRecentMessages retrieves the last N conversational messages from disk or sessions.jsonl.
func GetRecentMessages(rootDir, topicID, sessionID string, maxCount int) ([]SessionMessage, error) {
	if maxCount <= 0 {
		maxCount = 8
	}

	// 1. Check embedded messages or linked transcript in sessions.jsonl first
	records, err := ListSessions(rootDir, topicID)
	if err == nil {
		for _, r := range records {
			if r.SessionID == sessionID {
				if r.TranscriptPath != "" {
					if msgs, err := parseTranscriptFile(r.TranscriptPath); err == nil && len(msgs) > 0 {
						if len(msgs) > maxCount {
							return msgs[len(msgs)-maxCount:], nil
						}
						return msgs, nil
					}
				}
				if len(r.Messages) > 0 {
					msgs := r.Messages
					if len(msgs) > maxCount {
						return msgs[len(msgs)-maxCount:], nil
					}
					return msgs, nil
				}
			}
		}
	}

	// 2. Discover direct session-specific transcript file from disk (never guess global cache when viewing a specific session)
	if tPath := findAgentTranscriptPathInternal(rootDir, topicID, sessionID, "", "", false, time.Time{}, nil); tPath != "" {
		if msgs, err := parseTranscriptFile(tPath); err == nil && len(msgs) > 0 {
			if len(msgs) > maxCount {
				return msgs[len(msgs)-maxCount:], nil
			}
			return msgs, nil
		}
	}

	// 3. Fallback to summary if present
	if err == nil {
		for _, r := range records {
			if r.SessionID == sessionID && r.Summary != "" {
				return []SessionMessage{
					{
						Role:      "user",
						Content:   fmt.Sprintf("Start %s session on topic '%s'", r.Agent, r.TopicID),
						Timestamp: r.StartedAt.Format("15:04"),
					},
					{
						Role:      "assistant",
						Content:   r.Summary,
						Timestamp: r.EndedAt.Format("15:04"),
					},
				}, nil
			}
		}
	}

	return nil, nil
}

func enrichSessionFromTranscript(rootDir, topicID string, rec *SessionRecord, allowGlobalGuess bool, claimed map[string]bool) bool {
	// Avoid cross-contaminating synthetic test records in temp directories when TranscriptPath is not set
	isRealAgent := strings.Contains(strings.ToLower(rec.Agent), "agy") ||
		strings.Contains(strings.ToLower(rec.Agent), "antigravity") ||
		strings.Contains(strings.ToLower(rec.Agent), "claude") ||
		rec.TranscriptPath != ""

	if !isRealAgent {
		return false
	}

	var minModTime time.Time
	if !rec.StartedAt.IsZero() {
		minModTime = rec.StartedAt.Add(-2 * time.Second)
	}

	tPath := findAgentTranscriptPathInternal(rootDir, topicID, rec.SessionID, rec.Agent, rec.TranscriptPath, allowGlobalGuess, minModTime, claimed)
	if tPath == "" {
		return false
	}

	msgs, err := parseTranscriptFile(tPath)
	if err != nil || len(msgs) == 0 {
		return false
	}

	rec.TranscriptPath = tPath
	rec.Turns = len(msgs)
	if len(msgs) > 10 {
		rec.Messages = msgs[len(msgs)-10:]
	} else {
		rec.Messages = msgs
	}
	if sm, err := telemetry.ParseTranscriptMetrics(tPath, rec.Agent, telemetry.LoadPricingTable(rootDir)); err == nil && sm != nil && sm.TurnCount > 0 {
		rec.InputTokens = sm.TotalInput
		rec.CacheReadTokens = sm.TotalCacheRead
		rec.OutputTokens = sm.TotalOutput
		rec.EstimatedCostUSD = sm.EstimatedCostUSD
	}
	if rec.Summary == "" && len(msgs) > 0 {
		first := msgs[0].Content
		if len(first) > 90 {
			first = first[:87] + "..."
		}
		rec.Summary = first
	}
	return true
}

// FindAgentTranscriptPath resolves the transcript JSONL file for a session across Watcher, Claude Code, and Antigravity CLI,
// excluding any transcripts already claimed by other topics or sessions.
func FindAgentTranscriptPath(rootDir, topicID, sessionID, agent, hintPath string) string {
	claimed := ClaimedTranscripts(rootDir, topicID, sessionID)
	return findAgentTranscriptPathInternal(rootDir, topicID, sessionID, agent, hintPath, true, time.Time{}, claimed)
}

func isTranscriptClaimed(candidatePath, candidateID string, claimed map[string]bool) bool {
	if len(claimed) == 0 {
		return false
	}
	if norm := normalizeTranscriptPath(candidatePath); norm != "" && claimed[norm] {
		return true
	}
	if candidateID != "" && claimed[candidateID] {
		return true
	}
	if uuid := extractUUIDFromPath(candidatePath); uuid != "" && claimed[uuid] {
		return true
	}
	return false
}

func findAgentTranscriptPathInternal(rootDir, topicID, sessionID, agent, hintPath string, allowGlobalGuess bool, minModTime time.Time, claimed map[string]bool) string {
	if hintPath != "" {
		if _, err := os.Stat(hintPath); err == nil {
			return hintPath
		}
	}

	// 1. Dedicated topic and session-ID transcript files
	topicDir := filepath.Dir(resolveSessionsFilePath(rootDir, topicID))
	candidatePaths := []string{
		filepath.Join(topicDir, "transcripts", sessionID+".jsonl"),
		filepath.Join(topicDir, sessionID+".jsonl"),
	}

	if claudeDir, err := GetClaudeProjectTranscriptsDir(rootDir); err == nil {
		candidatePaths = append(candidatePaths, filepath.Join(claudeDir, sessionID+".jsonl"))
	}

	for _, p := range candidatePaths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	// 2. Direct Antigravity brain/<sessionID> match
	agentLower := strings.ToLower(agent)
	if agent == "" || strings.Contains(agentLower, "agy") || strings.Contains(agentLower, "antigravity") {
		for _, agySub := range []string{"antigravity", "antigravity-cli"} {
			directBrain := filepath.Join(home, ".gemini", agySub, "brain", sessionID, ".system_generated", "logs", "transcript.jsonl")
			if _, err := os.Stat(directBrain); err == nil {
				return directBrain
			}
		}

		agyDir := filepath.Join(home, ".gemini", "antigravity-cli")

		if allowGlobalGuess {
			// Check ~/.gemini/antigravity-cli/cache/last_conversations.json only when no other session competes
			lastConvFile := filepath.Join(agyDir, "cache", "last_conversations.json")
			if data, err := os.ReadFile(lastConvFile); err == nil {
				var workspaceMap map[string]string
				if json.Unmarshal(data, &workspaceMap) == nil {
					cleanRoot := strings.ToLower(filepath.Clean(rootDir))
					for wsPath, convID := range workspaceMap {
						if strings.ToLower(filepath.Clean(wsPath)) == cleanRoot && convID != "" {
							tFile := filepath.Join(agyDir, "brain", convID, ".system_generated", "logs", "transcript.jsonl")
							if isTranscriptClaimed(tFile, convID, claimed) {
								continue
							}
							if info, err := os.Stat(tFile); err == nil {
								if !minModTime.IsZero() && info.ModTime().Before(minModTime) {
									continue
								}
								return tFile
							}
						}
					}
				}
			}
		}
	}

	// 3. Claude Code (~/.claude/projects/<encoded>/*.jsonl) most recent UNCLAIMED transcript started in this window
	if allowGlobalGuess && strings.Contains(agentLower, "claude") {
		if transcripts, err := FindRecentTranscripts(rootDir); err == nil && len(transcripts) > 0 {
			var newest string
			var newestTime time.Time
			for _, tp := range transcripts {
				if isTranscriptClaimed(tp, "", claimed) {
					continue
				}
				if info, err := os.Stat(tp); err == nil {
					if !minModTime.IsZero() && info.ModTime().Before(minModTime) {
						continue
					}
					if info.ModTime().After(newestTime) {
						newestTime = info.ModTime()
						newest = tp
					}
				}
			}
			if newest != "" {
				return newest
			}
		}
	}

	return ""
}

// parseTranscriptFile parses JSONL lines supporting Claude Code, OpenAI, and Antigravity/Gemini formats.
func parseTranscriptFile(filePath string) ([]SessionMessage, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var msgs []SessionMessage
	scanner := bufio.NewScanner(f)
	// Allow up to 8MB per JSONL line so large tool outputs in agy/claude never abort scanning
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var raw map[string]interface{}
		if err := json.Unmarshal(line, &raw); err != nil {
			continue
		}

		msg := extractMessageFromRaw(raw)
		if msg != nil && msg.Content != "" {
			msgs = append(msgs, *msg)
		}
	}

	return msgs, scanner.Err()
}

func cleanUserRequestContent(raw string) string {
	s := strings.TrimSpace(raw)
	if start := strings.Index(s, "<USER_REQUEST>"); start != -1 {
		after := s[start+len("<USER_REQUEST>"):]
		if end := strings.Index(after, "</USER_REQUEST>"); end != -1 {
			return strings.TrimSpace(after[:end])
		}
	}
	// Strip <ADDITIONAL_METADATA> or <USER_SETTINGS_CHANGE> blocks if present
	if idx := strings.Index(s, "<ADDITIONAL_METADATA>"); idx != -1 {
		s = strings.TrimSpace(s[:idx])
	}
	return s
}

func parseCreatedAtTimestamp(raw map[string]interface{}) string {
	for _, key := range []string{"created_at", "timestamp"} {
		if tsStr, ok := raw[key].(string); ok && tsStr != "" {
			if t, err := time.Parse(time.RFC3339Nano, tsStr); err == nil {
				return t.Local().Format("15:04")
			}
			if t, err := time.Parse(time.RFC3339, tsStr); err == nil {
				return t.Local().Format("15:04")
			}
		}
	}
	return ""
}

func extractMessageFromRaw(raw map[string]interface{}) *SessionMessage {
	ts := parseCreatedAtTimestamp(raw)

	// 1. Generic format: {"role": "user", "content": "..."}
	if roleVal, ok := raw["role"].(string); ok {
		if contentVal, ok := raw["content"].(string); ok {
			cleaned := cleanUserRequestContent(contentVal)
			if cleaned != "" {
				return &SessionMessage{
					Role:      strings.ToLower(roleVal),
					Content:   cleaned,
					Timestamp: ts,
				}
			}
		}
	}

	// 2. Claude Code format: {"type": "user"|"assistant", "message": {"content": ...}}
	if typeVal, ok := raw["type"].(string); ok {
		typeLower := strings.ToLower(typeVal)
		if typeLower == "user" || typeLower == "assistant" {
			if msgMap, ok := raw["message"].(map[string]interface{}); ok {
				if contentStr, ok := msgMap["content"].(string); ok {
					cleaned := cleanUserRequestContent(contentStr)
					if cleaned != "" {
						return &SessionMessage{
							Role:      typeLower,
							Content:   cleaned,
							Timestamp: ts,
						}
					}
				}
				// Content as array of blocks: [{"type": "text", "text": "..."}]
				if blocks, ok := msgMap["content"].([]interface{}); ok {
					var textParts []string
					for _, b := range blocks {
						if bMap, ok := b.(map[string]interface{}); ok {
							if txt, ok := bMap["text"].(string); ok {
								textParts = append(textParts, txt)
							}
						}
					}
					if len(textParts) > 0 {
						return &SessionMessage{
							Role:      typeLower,
							Content:   cleanUserRequestContent(strings.Join(textParts, "\n")),
							Timestamp: ts,
						}
					}
				}
			}
		}

		// 3. Gemini / Antigravity format: {"type": "USER_INPUT"|"PLANNER_RESPONSE", "content": "..."}
		if typeVal == "USER_INPUT" {
			if content, ok := raw["content"].(string); ok {
				cleaned := cleanUserRequestContent(content)
				if cleaned != "" {
					return &SessionMessage{
						Role:      "user",
						Content:   cleaned,
						Timestamp: ts,
					}
				}
			}
		}
		if typeVal == "PLANNER_RESPONSE" {
			if content, ok := raw["content"].(string); ok {
				cleaned := strings.TrimSpace(content)
				if cleaned != "" {
					return &SessionMessage{
						Role:      "assistant",
						Content:   cleaned,
						Timestamp: ts,
					}
				}
			}
		}
	}

	return nil
}

// FormatSessionMarkdown formats a session and its recent messages into rich terminal markdown.
func FormatSessionMarkdown(topicTitle string, rec *SessionRecord, messages []SessionMessage) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("## 🕒 Session: `%s`\n\n", rec.SessionID))

	agentMeta := fmt.Sprintf("%s · `%s`", topicTitle, rec.Agent)
	if rec.Turns > 0 {
		agentMeta += fmt.Sprintf(" · %d turns", rec.Turns)
	}
	sb.WriteString("| Property | Details |\n")
	sb.WriteString("| :--- | :--- |\n")
	sb.WriteString(fmt.Sprintf("| **Topic / Agent** | %s |\n", agentMeta))
	if rec.MuxKind != "" {
		sb.WriteString(fmt.Sprintf("| **Environment** | %s |\n", rec.MuxKind))
	}
	if !rec.StartedAt.IsZero() {
		started := rec.StartedAt.Format("2006-01-02 15:04")
		if rec.ParentID != "" {
			started += fmt.Sprintf(" (parent `%s`)", rec.ParentID)
		}
		sb.WriteString(fmt.Sprintf("| **Started** | %s |\n", started))
	} else if rec.ParentID != "" {
		sb.WriteString(fmt.Sprintf("| **Parent Lineage** | `%s` (/clear ancestor) |\n", rec.ParentID))
	}
	if rec.Summary != "" {
		sb.WriteString(fmt.Sprintf("| **Summary** | %s |\n", rec.Summary))
	}
	if rec.InputTokens > 0 || rec.CacheReadTokens > 0 {
		totalPrompt := rec.InputTokens + rec.CacheReadTokens
		hitPct := 0.0
		if totalPrompt > 0 {
			hitPct = float64(rec.CacheReadTokens) / float64(totalPrompt) * 100.0
		}
		sb.WriteString(fmt.Sprintf("| **Tokens & Cost** | %dk in (%dk cached, %.0f%% hit) · %dk out · ~$%.4f |\n",
			rec.InputTokens/1000, rec.CacheReadTokens/1000, hitPct, rec.OutputTokens/1000, rec.EstimatedCostUSD))
	}
	cmdName, resumeArgs := BuildResumeCommandArgs(rec)
	resumeCmdStr := strings.TrimSpace(cmdName + " " + strings.Join(resumeArgs, " "))
	sb.WriteString(fmt.Sprintf("| **Resume** | `Enter` (`%s`) |\n\n", resumeCmdStr))

	sb.WriteString("### 💬 Recent Messages\n\n")

	if len(messages) == 0 {
		sb.WriteString("*No message transcript recorded for this session yet.*\n")
		return sb.String()
	}

	for _, m := range messages {
		var roleBadge string
		switch strings.ToLower(m.Role) {
		case "user":
			roleBadge = "**👤 User**"
		case "assistant":
			roleBadge = fmt.Sprintf("**🤖 Assistant (%s)**", rec.Agent)
		case "tool":
			roleBadge = "**⚡ Tool**"
		default:
			roleBadge = fmt.Sprintf("**◈ %s**", strings.Title(m.Role))
		}

		if m.Timestamp != "" {
			roleBadge += fmt.Sprintf(" `[%s]`", m.Timestamp)
		}

		sb.WriteString(roleBadge + "\n")
		sb.WriteString(strings.TrimSpace(m.Content) + "\n\n")
	}

	return sb.String()
}
