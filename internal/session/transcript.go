package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GetRecentMessages retrieves the last N conversational messages from disk or sessions.jsonl.
func GetRecentMessages(rootDir, topicID, sessionID string, maxCount int) ([]SessionMessage, error) {
	if maxCount <= 0 {
		maxCount = 6
	}

	// 1. Check for dedicated transcript files
	candidatePaths := []string{
		filepath.Join(rootDir, ".watcher", "topics", topicID, "transcripts", sessionID+".jsonl"),
		filepath.Join(rootDir, ".watcher", "topics", topicID, sessionID+".jsonl"),
	}

	if claudeDir, err := GetClaudeProjectTranscriptsDir(rootDir); err == nil {
		candidatePaths = append(candidatePaths, filepath.Join(claudeDir, sessionID+".jsonl"))
	}

	for _, path := range candidatePaths {
		if _, err := os.Stat(path); err == nil {
			msgs, err := parseTranscriptFile(path)
			if err == nil && len(msgs) > 0 {
				if len(msgs) > maxCount {
					return msgs[len(msgs)-maxCount:], nil
				}
				return msgs, nil
			}
		}
	}

	// 2. Check embedded messages in sessions.jsonl
	records, err := ListSessions(rootDir, topicID)
	if err == nil {
		for _, r := range records {
			if r.SessionID == sessionID {
				if len(r.Messages) > 0 {
					msgs := r.Messages
					if len(msgs) > maxCount {
						return msgs[len(msgs)-maxCount:], nil
					}
					return msgs, nil
				}

				// If no raw messages but summary exists, synthesize dialogue turn
				if r.Summary != "" {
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
	}

	return nil, nil
}

// parseTranscriptFile parses JSONL lines supporting Claude Code, OpenAI, and Gemini formats.
func parseTranscriptFile(filePath string) ([]SessionMessage, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var msgs []SessionMessage
	scanner := bufio.NewScanner(f)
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

func extractMessageFromRaw(raw map[string]interface{}) *SessionMessage {
	// 1. Generic format: {"role": "user", "content": "..."}
	if roleVal, ok := raw["role"].(string); ok {
		if contentVal, ok := raw["content"].(string); ok {
			return &SessionMessage{
				Role:    strings.ToLower(roleVal),
				Content: strings.TrimSpace(contentVal),
			}
		}
	}

	// 2. Claude Code format: {"type": "user"|"assistant", "message": {"content": ...}}
	if typeVal, ok := raw["type"].(string); ok {
		typeLower := strings.ToLower(typeVal)
		if typeLower == "user" || typeLower == "assistant" {
			if msgMap, ok := raw["message"].(map[string]interface{}); ok {
				if contentStr, ok := msgMap["content"].(string); ok {
					return &SessionMessage{
						Role:    typeLower,
						Content: strings.TrimSpace(contentStr),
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
							Role:    typeLower,
							Content: strings.TrimSpace(strings.Join(textParts, "\n")),
						}
					}
				}
			}
		}

		// 3. Gemini / Antigravity format: {"type": "USER_INPUT"|"PLANNER_RESPONSE", "content": "..."}
		if typeVal == "USER_INPUT" {
			if content, ok := raw["content"].(string); ok {
				return &SessionMessage{
					Role:    "user",
					Content: strings.TrimSpace(content),
				}
			}
		}
		if typeVal == "PLANNER_RESPONSE" {
			if content, ok := raw["content"].(string); ok {
				return &SessionMessage{
					Role:    "assistant",
					Content: strings.TrimSpace(content),
				}
			}
		}
	}

	return nil
}

// FormatSessionMarkdown formats a session and its recent messages into rich terminal markdown.
func FormatSessionMarkdown(topicTitle string, rec *SessionRecord, messages []SessionMessage) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("# 🕒 Session: `%s`\n\n", rec.SessionID))

	sb.WriteString("| Property | Details |\n")
	sb.WriteString("| :--- | :--- |\n")
	sb.WriteString(fmt.Sprintf("| **Topic** | %s |\n", topicTitle))
	sb.WriteString(fmt.Sprintf("| **Agent** | `%s` |\n", rec.Agent))
	if !rec.StartedAt.IsZero() {
		sb.WriteString(fmt.Sprintf("| **Started** | %s |\n", rec.StartedAt.Format("2006-01-02 15:04:05")))
	}
	if rec.Turns > 0 {
		sb.WriteString(fmt.Sprintf("| **Turns** | %d turns |\n", rec.Turns))
	}
	if rec.ParentID != "" {
		sb.WriteString(fmt.Sprintf("| **Parent Lineage** | `%s` (/clear ancestor) |\n", rec.ParentID))
	}
	if rec.Summary != "" {
		sb.WriteString(fmt.Sprintf("| **Summary** | %s |\n", rec.Summary))
	}
	sb.WriteString("\n---\n\n")

	sb.WriteString("## 💬 Recent Conversation Messages\n\n")

	if len(messages) == 0 {
		sb.WriteString("*No message transcript recorded for this session yet.*\n\n")
		sb.WriteString("When an AI agent runs in this topic, its prompt and response turns will be displayed here.\n")
		return sb.String()
	}

	for _, m := range messages {
		var roleBadge string
		switch strings.ToLower(m.Role) {
		case "user":
			roleBadge = "### 👤 User"
		case "assistant":
			roleBadge = fmt.Sprintf("### 🤖 Assistant (%s)", rec.Agent)
		case "tool":
			roleBadge = "### ⚡ Tool Action"
		default:
			roleBadge = fmt.Sprintf("### ◈ %s", strings.Title(m.Role))
		}

		if m.Timestamp != "" {
			roleBadge += fmt.Sprintf(" `[%s]`", m.Timestamp)
		}

		sb.WriteString(roleBadge + "\n\n")
		sb.WriteString(m.Content + "\n\n")
		sb.WriteString("---\n\n")
	}

	return sb.String()
}
