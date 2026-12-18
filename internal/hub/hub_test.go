package hub_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adityats2020/watcher/internal/hub"
)

type mockMuxRunner struct {
	calls [][]string
	env   map[string]string
}

func (m *mockMuxRunner) Run(name string, args ...string) ([]byte, error) {
	m.calls = append(m.calls, append([]string{name}, args...))
	return []byte(`{"ok":true}`), nil
}

func (m *mockMuxRunner) LookPath(file string) (string, error) {
	return file, nil
}

func (m *mockMuxRunner) Getenv(key string) string {
	return m.env[key]
}

func TestSortActiveSessionsPriorityOrder(t *testing.T) {
	now := time.Now().UTC()
	sessions := []hub.ActiveSession{
		{ID: "idle-1", Agent: "claude", State: hub.StateIdle, UpdatedAt: now},
		{ID: "work-1", Agent: "agy", State: hub.StateWorking, UpdatedAt: now.Add(-10 * time.Second)},
		{ID: "ask-1", Agent: "gemini", State: hub.StateQuestion, UpdatedAt: now.Add(-20 * time.Second)},
		{ID: "perm-old", Agent: "claude", State: hub.StatePermission, UpdatedAt: now.Add(-30 * time.Second)},
		{ID: "perm-new", Agent: "codex", State: hub.StatePermission, UpdatedAt: now.Add(-5 * time.Second)},
	}

	hub.SortActiveSessions(sessions)

	wantOrder := []string{"perm-new", "perm-old", "ask-1", "work-1", "idle-1"}
	for i, want := range wantOrder {
		if sessions[i].ID != want {
			t.Fatalf("index %d: got %q (%s), want %q", i, sessions[i].ID, sessions[i].State, want)
		}
	}
}

func TestGroupSessionsByStateAndTopic(t *testing.T) {
	now := time.Now().UTC()
	sessions := []hub.ActiveSession{
		{ID: "w-auth-old", TopicID: "auth-system", Agent: "claude", State: hub.StateWorking, UpdatedAt: now.Add(-40 * time.Second)},
		{ID: "w-ui", TopicID: "ui-redesign", Agent: "agy", State: hub.StateWorking, UpdatedAt: now.Add(-15 * time.Second)},
		{ID: "w-auth-new", TopicID: "auth-system", Agent: "gemini", State: hub.StateWorking, UpdatedAt: now.Add(-5 * time.Second)},
		{ID: "i-untagged", TopicID: "", Agent: "codex", State: hub.StateIdle, UpdatedAt: now},
		{ID: "i-docs-1", TopicID: "docs", Agent: "claude", State: hub.StateIdle, UpdatedAt: now.Add(-2 * time.Minute)},
		{ID: "i-docs-2", TopicID: "docs", Agent: "agy", State: hub.StateIdle, UpdatedAt: now.Add(-4 * time.Minute)},
	}

	hub.SortActiveSessions(sessions)

	// Within Working: auth-system has the freshest session (-5s), so both auth-system sessions stay grouped together before ui-redesign (-15s)
	wantOrder := []string{"w-auth-new", "w-auth-old", "w-ui", "i-docs-1", "i-docs-2", "i-untagged"}
	for i, want := range wantOrder {
		if sessions[i].ID != want {
			t.Fatalf("index %d: got %q (state=%s topic=%s), want %q", i, sessions[i].ID, sessions[i].State, sessions[i].TopicID, want)
		}
	}

	groups := hub.GroupSessionsByStateAndTopic(sessions)
	if len(groups) != 2 {
		t.Fatalf("expected 2 state groups (working, idle), got %d", len(groups))
	}
	if groups[0].State != hub.StateWorking || len(groups[0].Topics) != 2 {
		t.Fatalf("expected working group with 2 topics, got %+v", groups[0])
	}
	if groups[0].Topics[0].TopicID != "auth-system" || len(groups[0].Topics[0].Sessions) != 2 {
		t.Errorf("expected first working topic to be auth-system with 2 sessions, got %+v", groups[0].Topics[0])
	}
	if groups[1].State != hub.StateIdle || len(groups[1].Topics) != 2 {
		t.Fatalf("expected idle group with 2 topic groups (docs + untagged), got %+v", groups[1])
	}
	if groups[1].Topics[0].TopicID != "docs" || groups[1].Topics[1].TopicID != "" {
		t.Errorf("expected docs before untagged in idle group, got %+v", groups[1].Topics)
	}
}

func TestCollectActiveSessionsMergesHooksAndChildShellProcesses(t *testing.T) {
	root := t.TempDir()
	now := time.Now().UTC()
	myPID := os.Getpid()

	// Write 3 distinct live hook state records (distinct sessions)
	records := []hub.HookStateRecord{
		{
			SessionKey: "sess-idle",
			TopicID:    "docs",
			Agent:      "claude",
			PID:        0,
			State:      hub.StateIdle,
			Detail:     "Idle 5m • Updated README",
			UpdatedAt:  now.Add(-5 * time.Minute),
		},
		{
			SessionKey: "sess-ask",
			TopicID:    "auth-system",
			Agent:      "claude",
			PID:        0,
			State:      hub.StateQuestion,
			Detail:     "Should we use OAuth2 PKCE or session cookies?",
			UpdatedAt:  now.Add(-20 * time.Second),
		},
		{
			SessionKey:     "sess-perm",
			TopicID:        "deploy",
			Agent:          "claude",
			PID:            myPID,
			State:          hub.StatePermission,
			ToolName:       "Bash",
			Detail:         "Bash: rm -rf dist/ && npm run build",
			MuxKind:        "wmux",
			MuxWorkspaceID: "ws-deploy",
			MuxTabID:       "surf-1",
			UpdatedAt:      now.Add(-5 * time.Second),
		},
	}
	for _, r := range records {
		if err := hub.WriteHookState(root, r); err != nil {
			t.Fatalf("WriteHookState(%s): %v", r.SessionKey, err)
		}
	}

	// Inject a synthetic process snapshot with a standalone `claude` running a child `go test ./...`
	snap := hub.BuildProcessSnapshot([]hub.ProcessInfo{
		{PID: 5000, PPID: 1, Name: "WindowsTerminal.exe"},
		{PID: 5100, PPID: 5000, Name: "claude.exe"},
		{PID: 5101, PPID: 5100, Name: "pwsh.exe", CommandLine: "pwsh -c go test -v ./..."},
		{PID: 5102, PPID: 5101, Name: "go.exe", CommandLine: "go test -v ./..."},
	})

	got := hub.CollectActiveSessions(root, hub.CollectOptions{
		Now:                     now,
		ProcSnapshot:            snap,
		IncludeGlobalHomeStates: false,
	})

	if len(got) != 4 {
		t.Fatalf("expected 4 active sessions, got %d: %+v", len(got), got)
	}

	// Verify strict priority order: Permission -> Question -> Working (child shell) -> Idle
	if got[0].State != hub.StatePermission || !strings.Contains(got[0].Detail, "rm -rf dist/") {
		t.Errorf("expected [0] to be permission with detail, got %+v", got[0])
	}
	if got[1].State != hub.StateQuestion || !strings.Contains(got[1].Detail, "OAuth2 PKCE") {
		t.Errorf("expected [1] to be question with detail, got %+v", got[1])
	}
	if got[2].State != hub.StateWorking || len(got[2].ChildProcs) == 0 || !strings.Contains(got[2].Detail, "go test -v ./...") {
		t.Errorf("expected [2] to be working with child shell process 'go test -v ./...', got %+v", got[2])
	}
	if got[2].TermProgram != "Windows Terminal" {
		t.Errorf("expected [2] ancestor host app 'Windows Terminal', got %q", got[2].TermProgram)
	}
	if got[3].State != hub.StateIdle || !strings.Contains(got[3].Detail, "Updated README") {
		t.Errorf("expected [3] to be idle with last status, got %+v", got[3])
	}
}

func TestInspectTranscriptTailClassifiesStates(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()

	// 1. Pending AskUserQuestion tool_use
	qFile := filepath.Join(dir, "question.jsonl")
	_ = os.WriteFile(qFile, []byte(`{"type":"assistant","timestamp":"`+now.Format(time.RFC3339)+`","message":{"content":[{"type":"tool_use","name":"AskUserQuestion","input":{"question":"Which database driver should I use?"}}]}}`+"\n"), 0644)
	qs := hub.InspectTranscriptTail(qFile, now)
	if !qs.Valid || qs.State != hub.StateQuestion || !strings.Contains(qs.Detail, "Which database driver") {
		t.Errorf("expected StateQuestion from AskUserQuestion, got %+v", qs)
	}

	// 2. Stalled Bash tool_use -> Pending Permission
	pFile := filepath.Join(dir, "perm.jsonl")
	oldTS := now.Add(-20 * time.Second).Format(time.RFC3339)
	_ = os.WriteFile(pFile, []byte(`{"type":"assistant","timestamp":"`+oldTS+`","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"git push --force"}}]}}`+"\n"), 0644)
	ps := hub.InspectTranscriptTail(pFile, now)
	if !ps.Valid || ps.State != hub.StatePermission || !strings.Contains(ps.Detail, "git push --force") {
		t.Errorf("expected StatePermission from stalled Bash tool_use, got %+v", ps)
	}

	// 3. Completed assistant text without question -> Idle with last summary
	iFile := filepath.Join(dir, "idle.jsonl")
	_ = os.WriteFile(iFile, []byte(`{"type":"assistant","timestamp":"`+now.Add(-3*time.Minute).Format(time.RFC3339)+`","message":{"content":[{"type":"text","text":"All 42 unit tests passed cleanly."}]}}`+"\n"), 0644)
	is := hub.InspectTranscriptTail(iFile, now)
	if !is.Valid || is.State != hub.StateIdle || !strings.Contains(is.Detail, "All 42 unit tests passed cleanly.") {
		t.Errorf("expected StateIdle with summary, got %+v", is)
	}
}

func TestJumpToSessionFocusesMuxTarget(t *testing.T) {
	runner := &mockMuxRunner{env: map[string]string{"TMUX": "/tmp/tmux-1000/default,1,0"}}
	sess := hub.ActiveSession{
		ID:        "sess-tmux",
		TopicID:   "core-architecture",
		Agent:     "claude",
		MuxKind:   "tmux",
		MuxPaneID: "%4",
	}

	ok, msg := hub.JumpToSession(sess, runner)
	if !ok {
		t.Fatalf("expected JumpToSession to succeed for tmux, got msg=%q", msg)
	}
	if !strings.Contains(msg, "tmux") {
		t.Errorf("expected tmux confirmation message, got %q", msg)
	}
	if len(runner.calls) == 0 {
		t.Fatalf("expected tmux focus commands to be invoked")
	}
	// Ensure we did not mutate anything on disk and targeted %4
	foundPane := false
	for _, c := range runner.calls {
		if strings.Contains(strings.Join(c, " "), "%4") {
			foundPane = true
		}
	}
	if !foundPane {
		t.Errorf("expected tmux focus call targeting %%4, got %v", runner.calls)
	}
}
