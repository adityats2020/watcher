package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// TranscriptStatus summarizes the live state inferred from the tail of an agent transcript.
type TranscriptStatus struct {
	State      SessionState
	ToolName   string
	Detail     string
	FullDetail string
	UpdatedAt  time.Time
	Valid      bool
}

const tailReadBytes = 96 * 1024

// InspectTranscriptTail reads the last ~96KB of a JSONL transcript to infer live state
// (pending permission, pending question, working tool, or last idle summary).
func InspectTranscriptTail(transcriptPath string, now time.Time) TranscriptStatus {
	if strings.TrimSpace(transcriptPath) == "" {
		return TranscriptStatus{}
	}
	info, err := os.Stat(transcriptPath)
	if err != nil || info.IsDir() {
		return TranscriptStatus{}
	}
	f, err := os.Open(transcriptPath)
	if err != nil {
		return TranscriptStatus{}
	}
	defer f.Close()

	size := info.Size()
	start := int64(0)
	if size > tailReadBytes {
		start = size - tailReadBytes
		_, _ = f.Seek(start, io.SeekStart)
	}
	data, err := io.ReadAll(f)
	if err != nil || len(data) == 0 {
		return TranscriptStatus{}
	}

	lines := strings.Split(string(data), "\n")
	if start > 0 && len(lines) > 1 {
		// Drop potentially partial first line after seek
		lines = lines[1:]
	}

	var parsed []map[string]any
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var raw map[string]any
		if json.Unmarshal([]byte(line), &raw) == nil {
			parsed = append(parsed, raw)
		}
	}
	if len(parsed) == 0 {
		return TranscriptStatus{}
	}

	modTime := info.ModTime().UTC()
	return classifyParsedTranscriptTail(parsed, modTime, now)
}

func classifyParsedTranscriptTail(entries []map[string]any, modTime, now time.Time) TranscriptStatus {
	// Walk from the end to find the latest meaningful conversational or tool event.
	for i := len(entries) - 1; i >= 0; i-- {
		raw := entries[i]
		ts := extractEntryTime(raw, modTime)

		// 1. Antigravity / Gemini format: {"type": "PLANNER_RESPONSE"|"USER_INPUT"|"TOOL_RESULT", ...}
		if typ, ok := raw["type"].(string); ok {
			switch typ {
			case "USER_INPUT":
				content := firstNonEmptyLine(cleanTagNoise(stringField(raw, "content")))
				detail := "Thinking..."
				if content != "" {
					detail = "Working on: " + truncateOneLine(content, 72)
				}
				return TranscriptStatus{
					State:      StateWorking,
					Detail:     detail,
					FullDetail: content,
					UpdatedAt:  ts,
					Valid:      true,
				}

			case "PLANNER_RESPONSE":
				statusStr := strings.ToUpper(stringField(raw, "status"))
				if toolCalls, ok := raw["tool_calls"].([]any); ok && len(toolCalls) > 0 {
					lastTC, _ := toolCalls[len(toolCalls)-1].(map[string]any)
					tName := stringField(lastTC, "name")
					tArgs := formatToolInputSummary(lastTC["arguments"])
					if isQuestionTool(tName) {
						q := extractQuestionFromInput(lastTC["arguments"])
						if q == "" {
							q = tArgs
						}
						return TranscriptStatus{
							State:      StateQuestion,
							ToolName:   tName,
							Detail:     fmt.Sprintf("Question: %s", truncateOneLine(q, 76)),
							FullDetail: q,
							UpdatedAt:  ts,
							Valid:      true,
						}
					}
					if statusStr == "WAITING_FOR_USER" || statusStr == "PENDING_APPROVAL" {
						return TranscriptStatus{
							State:      StatePermission,
							ToolName:   tName,
							Detail:     formatToolBadge(tName, tArgs),
							FullDetail: tArgs,
							UpdatedAt:  ts,
							Valid:      true,
						}
					}
					if statusStr == "RUNNING" || statusStr == "IN_PROGRESS" || now.Sub(ts) < 10*time.Second {
						return TranscriptStatus{
							State:      StateWorking,
							ToolName:   tName,
							Detail:     formatToolBadge(tName, tArgs),
							FullDetail: tArgs,
							UpdatedAt:  ts,
							Valid:      true,
						}
					}
				}
				content := strings.TrimSpace(stringField(raw, "content"))
				if content != "" {
					return classifyAssistantText(content, ts, now)
				}

			case "assistant":
				msgMap, _ := raw["message"].(map[string]any)
				if msgMap == nil {
					continue
				}
				if blocks, ok := msgMap["content"].([]any); ok && len(blocks) > 0 {
					// Check for pending tool_use in the last assistant message
					for j := len(blocks) - 1; j >= 0; j-- {
						bm, _ := blocks[j].(map[string]any)
						bType := stringField(bm, "type")
						if bType == "tool_use" {
							tName := stringField(bm, "name")
							tArgs := formatToolInputSummary(bm["input"])
							if isQuestionTool(tName) {
								q := extractQuestionFromInput(bm["input"])
								if q == "" {
									q = tArgs
								}
								return TranscriptStatus{
									State:      StateQuestion,
									ToolName:   tName,
									Detail:     fmt.Sprintf("Question: %s", truncateOneLine(q, 76)),
									FullDetail: q,
									UpdatedAt:  ts,
									Valid:      true,
								}
							}
							// Unanswered tool_use: working if very recent, or possibly awaiting permission if stalled
							if now.Sub(ts) >= 8*time.Second && isApprovalLikelyTool(tName) {
								return TranscriptStatus{
									State:      StatePermission,
									ToolName:   tName,
									Detail:     formatToolBadge(tName, tArgs),
									FullDetail: tArgs,
									UpdatedAt:  ts,
									Valid:      true,
								}
							}
							return TranscriptStatus{
								State:      StateWorking,
								ToolName:   tName,
								Detail:     formatToolBadge(tName, tArgs),
								FullDetail: tArgs,
								UpdatedAt:  ts,
								Valid:      true,
							}
						}
						if bType == "text" {
							txt := strings.TrimSpace(stringField(bm, "text"))
							if txt != "" {
								return classifyAssistantText(txt, ts, now)
							}
						}
					}
				} else if txt, ok := msgMap["content"].(string); ok && strings.TrimSpace(txt) != "" {
					return classifyAssistantText(strings.TrimSpace(txt), ts, now)
				}

			case "user":
				msgMap, _ := raw["message"].(map[string]any)
				if msgMap != nil {
					if blocks, ok := msgMap["content"].([]any); ok && len(blocks) > 0 {
						// tool_result means assistant is processing the result right now
						for _, b := range blocks {
							if bm, ok := b.(map[string]any); ok && stringField(bm, "type") == "tool_result" {
								if now.Sub(ts) < 2*time.Minute {
									return TranscriptStatus{
										State:     StateWorking,
										Detail:    "Processing tool output...",
										UpdatedAt: ts,
										Valid:     true,
									}
								}
							}
						}
					}
					if txt, ok := msgMap["content"].(string); ok && strings.TrimSpace(txt) != "" {
						if now.Sub(ts) < 2*time.Minute {
							return TranscriptStatus{
								State:      StateWorking,
								Detail:     "Working on: " + truncateOneLine(cleanTagNoise(txt), 68),
								FullDetail: cleanTagNoise(txt),
								UpdatedAt:  ts,
								Valid:      true,
							}
						}
					}
				}
			}
		}

		// 2. Generic {"role": "user"|"assistant", "content": "..."}
		if role, ok := raw["role"].(string); ok {
			content := strings.TrimSpace(stringField(raw, "content"))
			if content == "" {
				continue
			}
			switch strings.ToLower(role) {
			case "assistant":
				return classifyAssistantText(content, ts, now)
			case "user":
				if now.Sub(ts) < 2*time.Minute {
					return TranscriptStatus{
						State:      StateWorking,
						Detail:     "Working on: " + truncateOneLine(cleanTagNoise(content), 68),
						FullDetail: cleanTagNoise(content),
						UpdatedAt:  ts,
						Valid:      true,
					}
				}
			}
		}
	}

	return TranscriptStatus{}
}

func classifyAssistantText(text string, ts, now time.Time) TranscriptStatus {
	if q := ExtractPendingQuestion(text); q != "" {
		return TranscriptStatus{
			State:      StateQuestion,
			Detail:     truncateOneLine(q, 84),
			FullDetail: text,
			UpdatedAt:  ts,
			Valid:      true,
		}
	}
	summary := summarizeLastIdleStatus(text)
	age := FormatAge(ts, now)
	detail := summary
	if age != "" && summary != "" {
		detail = fmt.Sprintf("Idle %s • %s", age, summary)
	} else if age != "" {
		detail = fmt.Sprintf("Idle %s • Waiting for prompt", age)
	}
	return TranscriptStatus{
		State:      StateIdle,
		Detail:     truncateOneLine(detail, 84),
		FullDetail: text,
		UpdatedAt:  ts,
		Valid:      true,
	}
}

// ExtractPendingQuestion inspects an assistant message and returns the question/prompt line
// if the assistant is clearly waiting for a user decision, confirmation, or next-step answer.
func ExtractPendingQuestion(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	// Inspect the last 4 non-empty lines for an explicit question.
	var tail []string
	for i := len(lines) - 1; i >= 0 && len(tail) < 4; i-- {
		l := strings.TrimSpace(lines[i])
		if l == "" || strings.HasPrefix(l, "```") {
			continue
		}
		tail = append(tail, l)
	}
	for _, l := range tail {
		clean := strings.TrimLeft(l, "-*•>0123456789.) ")
		if strings.HasSuffix(clean, "?") {
			return clean
		}
		low := strings.ToLower(clean)
		if strings.Contains(low, "would you like") ||
			strings.Contains(low, "should i ") ||
			strings.Contains(low, "do you want") ||
			strings.Contains(low, "which option") ||
			strings.Contains(low, "please confirm") ||
			strings.Contains(low, "let me know if you want") {
			return clean
		}
	}
	return ""
}

func summarizeLastIdleStatus(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "```") || strings.HasPrefix(l, "---") {
			continue
		}
		l = strings.TrimLeft(l, "#-*•> ")
		if l != "" {
			return truncateOneLine(l, 64)
		}
	}
	return "Ready"
}

func isQuestionTool(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return n == "askuserquestion" || n == "ask_question" || n == "ask_user" || strings.Contains(n, "elicitation")
}

func isApprovalLikelyTool(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	switch n {
	case "bash", "run_command", "shell", "edit", "write", "write_file", "edit_file", "multi_edit", "delete_file":
		return true
	}
	return strings.Contains(n, "bash") || strings.Contains(n, "command") || strings.Contains(n, "exec")
}

// FormatToolDetail builds a compact one-line summary for a tool invocation (used by hooks & transcript tail).
func FormatToolDetail(toolName string, toolInput any) string {
	summary := formatToolInputSummary(toolInput)
	return formatToolBadge(toolName, summary)
}

func formatToolBadge(toolName, argsSummary string) string {
	t := strings.TrimSpace(toolName)
	a := truncateOneLine(strings.TrimSpace(argsSummary), 70)
	if t != "" && a != "" {
		return fmt.Sprintf("%s: %s", t, a)
	}
	if t != "" {
		return t
	}
	return a
}

func formatToolInputSummary(input any) string {
	if input == nil {
		return ""
	}
	switch v := input.(type) {
	case string:
		var m map[string]any
		if json.Unmarshal([]byte(v), &m) == nil {
			return formatToolInputMap(m)
		}
		return truncateOneLine(v, 72)
	case map[string]any:
		return formatToolInputMap(v)
	}
	if b, err := json.Marshal(input); err == nil {
		return truncateOneLine(string(b), 72)
	}
	return ""
}

func formatToolInputMap(m map[string]any) string {
	for _, key := range []string{"command", "CommandLine", "cmd", "file_path", "path", "Path", "TargetFile", "question", "prompt", "query", "url", "description"} {
		if val, ok := m[key].(string); ok && strings.TrimSpace(val) != "" {
			return truncateOneLine(val, 72)
		}
	}
	if qs, ok := m["questions"].([]any); ok && len(qs) > 0 {
		if qm, ok := qs[0].(map[string]any); ok {
			if q := stringField(qm, "question"); q != "" {
				return truncateOneLine(q, 72)
			}
		}
	}
	return ""
}

func extractQuestionFromInput(input any) string {
	switch v := input.(type) {
	case string:
		var m map[string]any
		if json.Unmarshal([]byte(v), &m) == nil {
			return extractQuestionFromInput(m)
		}
		return strings.TrimSpace(v)
	case map[string]any:
		if q := stringField(v, "question"); q != "" {
			return q
		}
		if qs, ok := v["questions"].([]any); ok && len(qs) > 0 {
			if qm, ok := qs[0].(map[string]any); ok {
				if q := stringField(qm, "question"); q != "" {
					return q
				}
			}
		}
		if p := stringField(v, "prompt"); p != "" {
			return p
		}
	}
	return ""
}

func extractEntryTime(raw map[string]any, fallback time.Time) time.Time {
	for _, k := range []string{"created_at", "timestamp"} {
		if s, ok := raw[k].(string); ok && s != "" {
			if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return t.UTC()
			}
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t.UTC()
			}
		}
	}
	return fallback
}

func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

func cleanTagNoise(s string) string {
	if start := strings.Index(s, "<USER_REQUEST>"); start != -1 {
		after := s[start+len("<USER_REQUEST>"):]
		if end := strings.Index(after, "</USER_REQUEST>"); end != -1 {
			return strings.TrimSpace(after[:end])
		}
	}
	return strings.TrimSpace(s)
}

func firstNonEmptyLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			return t
		}
	}
	return ""
}

func truncateOneLine(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if maxRunes <= 3 {
		return s
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-3]) + "..."
}
