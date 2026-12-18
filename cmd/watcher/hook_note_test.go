package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adityats2020/watcher/internal/topic"
)

func TestHookCheckpointNoteOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "topic.md")
	content := "---\r\nid: demo\r\ntitle: Demo\r\n---\r\n# Demo\r\n\r\n## 1. Goal & Requirements\r\n- Never add dependencies.\r\n\r\n## 5. Checkpoint History\r\n| chk-01 | x |\r\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	tp := &topic.Topic{FilePath: path}

	note := checkpointNote(tp)
	if strings.Contains(note, "id: demo") || strings.Contains(note, "Checkpoint History") {
		t.Fatalf("note should drop front matter and history, got:\n%s", note)
	}
	if !strings.HasPrefix(note, "# Demo") || !strings.Contains(note, "Never add dependencies.") {
		t.Fatalf("note lost its body, got:\n%s", note)
	}

	if got := sessionStartContext(tp, "compact"); !strings.Contains(got, "Never add dependencies.") {
		t.Fatalf("session-start output missing note:\n%s", got)
	}

	long := "---\nid: x\n---\n" + strings.Repeat("a", hookNoteLimit+500)
	if err := os.WriteFile(path, []byte(long), 0644); err != nil {
		t.Fatal(err)
	}
	if n := len(sessionStartContext(tp, "compact")); n >= 10000 {
		t.Fatalf("session-start output is %d chars; Claude Code cuts hook text at 10,000", n)
	}

	if got := sessionStartContext(&topic.Topic{FilePath: filepath.Join(dir, "missing.md")}, "compact"); got != "" {
		t.Fatalf("missing topic should print nothing, got %q", got)
	}
}

func TestHookCheckpointNotePreservesNextStepsOnTruncation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "topic.md")
	content := strings.Join([]string{
		"---",
		"id: long-session",
		"title: Long Session",
		"---",
		"# Long Session",
		"",
		"## 1. Goal & Requirements",
		"### User instructions (verbatim)",
		`- "Keep the CLI flags backwards compatible."`,
		"",
		"## 2. Architectural Decisions (MADR)",
		strings.Repeat("- ADR detail line with lots of history.\n", 260),
		"## 4. Next Steps",
		"- [ ] Finish wiring Retry-After header for HTTP 429 in internal/upload/client.go.",
		"",
		"## 5. Checkpoint History",
		"| chk-01 | 2026-12-11 | claude | init |",
	}, "\n")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	tp := &topic.Topic{FilePath: path}

	note := checkpointNote(tp)
	if !strings.Contains(note, `Keep the CLI flags backwards compatible.`) {
		t.Fatalf("expected verbatim user instructions to survive truncation")
	}
	if !strings.Contains(note, "Finish wiring Retry-After header for HTTP 429") {
		t.Fatalf("expected Section 4 Next Steps to survive truncation, got tail:\n%s", note[max(0, len(note)-400):])
	}
	if !strings.Contains(note, "middle truncated") && !strings.Contains(note, "section truncated") {
		t.Fatalf("expected a truncation marker")
	}
	if n := len(sessionStartContext(tp, "compact")); n >= 10000 {
		t.Fatalf("session-start output is %d chars; must stay under 10,000", n)
	}
}

func TestFormatHookOutputAllAgents(t *testing.T) {
	const sample = "Watcher checkpoint note"

	// Claude: plain text on session-start, empty on pre-compact (soft mode)
	if got := formatHookOutput("claude", "session-start", sample); got != sample {
		t.Errorf("claude session-start: got %q, want %q", got, sample)
	}
	if got := formatHookOutput("claude", "pre-compact", sample); got != "" {
		t.Errorf("claude pre-compact should be empty, got %q", got)
	}

	// Antigravity (agy): JSON injectSteps.systemMessage.systemMessage
	agyOut := formatHookOutput("agy", "session-start", sample)
	var agyParsed struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal([]byte(agyOut), &agyParsed); err != nil {
		t.Fatalf("agy session-start invalid JSON: %v (%q)", err, agyOut)
	}
	if len(agyParsed.InjectSteps) != 1 || agyParsed.InjectSteps[0].SystemMessage.SystemMessage != sample {
		t.Errorf("unexpected agy payload: %+v", agyParsed)
	}
	if got := strings.TrimSpace(formatHookOutput("agy", "session-start", "")); got != "{}" {
		t.Errorf("agy empty session-start should be {}, got %q", got)
	}

	// Gemini CLI & Codex CLI: JSON hookSpecificOutput.additionalContext
	for _, agent := range []string{"gemini", "codex"} {
		out := formatHookOutput(agent, "session-start", sample)
		var parsed struct {
			HookSpecificOutput struct {
				HookEventName     string `json:"hookEventName"`
				AdditionalContext string `json:"additionalContext"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(out), &parsed); err != nil {
			t.Fatalf("%s session-start invalid JSON: %v (%q)", agent, err, out)
		}
		if parsed.HookSpecificOutput.HookEventName != "SessionStart" || parsed.HookSpecificOutput.AdditionalContext != sample {
			t.Errorf("unexpected %s payload: %+v", agent, parsed)
		}
		if got := strings.TrimSpace(formatHookOutput(agent, "pre-compact", sample)); got != "{}" {
			t.Errorf("%s pre-compact should be {}, got %q", agent, got)
		}
	}

	// GitHub Copilot CLI: JSON {"additionalContext": ...}
	copOut := formatHookOutput("copilot", "session-start", sample)
	var copParsed struct {
		AdditionalContext string `json:"additionalContext"`
	}
	if err := json.Unmarshal([]byte(copOut), &copParsed); err != nil {
		t.Fatalf("copilot session-start invalid JSON: %v (%q)", err, copOut)
	}
	if copParsed.AdditionalContext != sample {
		t.Errorf("unexpected copilot payload: %+v", copParsed)
	}
	if got := strings.TrimSpace(formatHookOutput("copilot", "session-end", sample)); got != "{}" {
		t.Errorf("copilot session-end should be {}, got %q", got)
	}
}

// When the note is too long, the newest decisions must survive and the older ones be listed by heading.
func TestHookCheckpointNoteKeepsNewestDecisions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "topic.md")
	var adrs []string
	for i := 1; i <= 12; i++ {
		adrs = append(adrs, fmt.Sprintf("### ADR-%03d: Decision %d\n%s", i, i, strings.Repeat("- context line for this decision.\n", 25)))
	}
	content := "---\nid: x\n---\n# X\n\n## 1. Goal & Requirements\n### User instructions (verbatim)\n- \"never touch prod\"\n\n## 2. Architectural Decisions (MADR)\n" +
		strings.Join(adrs, "\n") + "\n## 3. Current State & Discoveries\n- [x] state line\n\n## 4. Next Steps\n- [ ] the exact next step\n\n## 5. Checkpoint History\n| chk-01 | x | y | z |\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	tp := &topic.Topic{FilePath: path}
	note := checkpointNote(tp)
	for _, want := range []string{"never touch prod", "### ADR-012: Decision 12", "state line", "the exact next step", "- ### ADR-001: Decision 1"} {
		if !strings.Contains(note, want) {
			t.Errorf("note missing %q", want)
		}
	}
	if strings.Contains(note, "context line for this decision.\n### ADR-002") {
		t.Errorf("oldest ADR bodies should be omitted, not kept")
	}
	if n := len([]rune(note)); n > hookNoteLimit+200 {
		t.Errorf("note is %d runes, over the cap", n)
	}

	start := sessionStartContext(tp, "startup")
	if !strings.Contains(start, "never touch prod") || !strings.Contains(start, "the exact next step") {
		t.Errorf("startup note must keep user instructions and next steps:\n%s", start)
	}
	if strings.Contains(start, "ADR-012") || len([]rune(start)) > startupNoteLimit+400 {
		t.Errorf("startup note should be short and skip the decisions (%d runes)", len([]rune(start)))
	}
}
