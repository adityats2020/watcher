package telemetry

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// ParseTranscriptMetrics auto-detects the transcript format (Antigravity vs Claude Code)
// and returns normalized token, cache, compaction, and cost metrics.
func ParseTranscriptMetrics(filePath, agentHint string, pricing map[string]ModelPricing) (*SessionMetrics, error) {
	if pricing == nil {
		pricing = DefaultPricingTable()
	}

	format := detectTranscriptFormat(filePath, agentHint)
	switch format {
	case "claude":
		return ParseClaudeTranscript(filePath, agentHint, pricing)
	default:
		return ParseAgyTranscript(filePath, agentHint, pricing)
	}
}

func detectTranscriptFormat(filePath, agentHint string) string {
	hintLower := strings.ToLower(agentHint)
	if strings.Contains(hintLower, "claude") {
		return "claude"
	}
	if strings.Contains(hintLower, "agy") || strings.Contains(hintLower, "antigravity") {
		return "agy"
	}

	normPath := strings.ToLower(filepath.ToSlash(filePath))
	if strings.Contains(normPath, "/.claude/") {
		return "claude"
	}
	if strings.Contains(normPath, "antigravity") {
		return "agy"
	}

	// Sniff first few lines of the file
	f, err := os.Open(filePath)
	if err != nil {
		return "agy"
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 16*1024), 4*1024*1024)
	for i := 0; i < 20 && scanner.Scan(); i++ {
		var raw map[string]interface{}
		if err := json.Unmarshal(scanner.Bytes(), &raw); err != nil {
			continue
		}
		if t, ok := raw["type"].(string); ok {
			if t == "PLANNER_RESPONSE" || t == "USER_INPUT" {
				return "agy"
			}
			if t == "assistant" || t == "user" {
				if _, hasMsg := raw["message"]; hasMsg {
					return "claude"
				}
			}
		}
		if _, hasUsage := raw["usage"]; hasUsage {
			return "claude"
		}
	}

	return "agy"
}
