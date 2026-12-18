package main_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/adityats2020/watcher/internal/checkpoint"
	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/steering"
	"github.com/adityats2020/watcher/internal/topic"
)

func TestMain(m *testing.M) {
	// Preserve Go toolchain caches before isolating HOME/USERPROFILE so subprocess `go build` stays fast.
	if origHome, err := os.UserHomeDir(); err == nil && origHome != "" {
		if os.Getenv("GOPATH") == "" {
			_ = os.Setenv("GOPATH", filepath.Join(origHome, "go"))
		}
		if os.Getenv("GOMODCACHE") == "" {
			_ = os.Setenv("GOMODCACHE", filepath.Join(os.Getenv("GOPATH"), "pkg", "mod"))
		}
		if os.Getenv("GOCACHE") == "" && runtime.GOOS != "windows" {
			_ = os.Setenv("GOCACHE", filepath.Join(origHome, ".cache", "go-build"))
		}
	}
	tmpHome, err := os.MkdirTemp("", "watcher-cmd-test-home-*")
	if err == nil {
		defer os.RemoveAll(tmpHome)
		_ = os.Setenv("HOME", tmpHome)
		_ = os.Setenv("USERPROFILE", tmpHome)
	}
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, "WATCHER_") {
			_ = os.Unsetenv(k)
		}
	}
	os.Exit(m.Run())
}

func TestEndToEndWorkflowAndZeroDiff(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "watcher-e2e-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// 1. Initialize Git in the test repo
	gitInitCmd := exec.Command("git", "init")
	gitInitCmd.Dir = tempDir
	if err := gitInitCmd.Run(); err != nil {
		t.Fatalf("git init failed: %v", err)
	}
	for _, kv := range [][2]string{{"user.email", "ci@watcher.dev"}, {"user.name", "Watcher CI"}} {
		cfgCmd := exec.Command("git", "config", kv[0], kv[1])
		cfgCmd.Dir = tempDir
		_ = cfgCmd.Run()
	}

	// 2. Initialize Watcher workspace (must create self-contained .watcher/.gitignore)
	if err := steering.InitWatcherWorkspace(tempDir); err != nil {
		t.Fatalf("InitWatcherWorkspace failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tempDir, ".watcher", ".gitignore")); err != nil {
		t.Fatalf("expected InitWatcherWorkspace to create .watcher/.gitignore: %v", err)
	}

	// Verify AGENTS.md, CLAUDE.md, and .gemini/rules/watcher.md exist
	for _, f := range []string{"AGENTS.md", "CLAUDE.md", filepath.Join(".gemini", "rules", "watcher.md")} {
		if _, err := os.Stat(filepath.Join(tempDir, f)); err != nil {
			t.Errorf("expected %s to be created: %v", f, err)
		}
	}

	// 3. Create initial topic A
	topA, err := topic.CreateTopic(tempDir, "auth-system", "Authentication Overhaul", []string{"security"}, "")
	if err != nil {
		t.Fatalf("creating topic A: %v", err)
	}

	// 4. Set topic A active
	if err := steering.SetActiveTopic(tempDir, topA); err != nil {
		t.Fatalf("setting topic A active: %v", err)
	}

	// Commit initial state to git
	gitAddCmd := exec.Command("git", "add", ".")
	gitAddCmd.Dir = tempDir
	_ = gitAddCmd.Run()

	gitCommitCmd := exec.Command("git", "commit", "-m", "initial state")
	gitCommitCmd.Dir = tempDir
	_ = gitCommitCmd.Run()

	// 5. Create topic B
	topB, err := topic.CreateTopic(tempDir, "ui-redesign", "UI Redesign", []string{"tui"}, "")
	if err != nil {
		t.Fatalf("creating topic B: %v", err)
	}

	// 6. Switch active topic to B
	if err := steering.SetActiveTopic(tempDir, topB); err != nil {
		t.Fatalf("switching to topic B: %v", err)
	}

	// Read active topic -> should be topic B
	active, err := steering.GetActiveTopic(tempDir)
	if err != nil {
		t.Fatalf("getting active topic: %v", err)
	}
	if active.ID != "ui-redesign" {
		t.Errorf("expected active topic to be ui-redesign, got %s", active.ID)
	}

	// 7. Perform a checkpoint on topic B
	mut := checkpoint.NewMutator()
	chkID, err := mut.AppendCheckpoint(active, "claude-code", "Added responsive split-pane layout")
	if err != nil {
		t.Fatalf("appending checkpoint: %v", err)
	}
	if chkID != "chk-02" {
		t.Errorf("expected checkpoint chk-02, got %s", chkID)
	}

	// Simulate ephemeral lock & mux state files
	_ = os.WriteFile(filepath.Join(tempDir, ".watcher", "locks", "live-test.json"), []byte("{}"), 0644)
	_ = os.WriteFile(filepath.Join(tempDir, ".watcher", "mux_groups.json"), []byte("{}"), 0644)

	// 8. CRITICAL: Verify ZERO-DIFF on AGENTS.md/steering files and ephemeral .watcher state
	gitStatusCmd := exec.Command("git", "status", "--porcelain")
	gitStatusCmd.Dir = tempDir
	out, err := gitStatusCmd.Output()
	if err != nil {
		t.Fatalf("git status failed: %v", err)
	}

	// AGENTS.md, CLAUDE.md, and .gemini rules should NOT be marked modified (M),
	// and ephemeral .watcher state (active, active.target, locks, mux_groups.json) must remain gitignored.
	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "M AGENTS.md") || strings.HasPrefix(line, "M CLAUDE.md") {
			t.Errorf("CRITICAL FAILURE: Zero-diff violated! Steering file modified: %s", line)
		}
		for _, ephemeral := range []string{".watcher/active", ".watcher/active.target", ".watcher/locks", ".watcher/mux_groups.json"} {
			if strings.Contains(line, ephemeral) {
				t.Errorf("CRITICAL FAILURE: Ephemeral watcher state not gitignored by .watcher/.gitignore: %s", line)
			}
		}
	}
}

func runWatcherCLI(t *testing.T, binPath, workDir, stdinData string, envOverrides map[string]string, args ...string) string {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = workDir
	if stdinData != "" {
		cmd.Stdin = strings.NewReader(stdinData)
	}

	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "WATCHER_SESSION_ID=") ||
			strings.HasPrefix(entry, "WATCHER_TOPIC_PATH=") ||
			strings.HasPrefix(entry, "WATCHER_TOPIC_ID=") {
			continue
		}
		env = append(env, entry)
	}
	for k, v := range envOverrides {
		if v != "" {
			env = append(env, k+"="+v)
		}
	}
	cmd.Env = env

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("watcher %v failed (%v):\n%s", args, err, out.String())
	}
	return strings.TrimSpace(out.String())
}

func writeCLITranscript(t *testing.T, path, prompt, reply string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	payload := strings.Join([]string{
		fmt.Sprintf(`{"role":"user","content":%q}`, prompt),
		fmt.Sprintf(`{"role":"assistant","content":%q}`, reply),
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(payload), 0644); err != nil {
		t.Fatalf("writing transcript %s: %v", path, err)
	}
}

func TestMultiSessionIsolationSwitchClearAndStickyUnpinnedCLI(t *testing.T) {
	binDir := t.TempDir()
	binName := "watcher"
	if runtime.GOOS == "windows" {
		binName = "watcher.exe"
	}
	binPath := filepath.Join(binDir, binName)

	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if buildOut, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("building watcher binary failed (%v):\n%s", err, string(buildOut))
	}

	repoDir := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.Walk(filepath.Join(repoDir, ".git"), func(p string, info os.FileInfo, err error) error {
			if err == nil && info != nil {
				_ = os.Chmod(p, 0700)
			}
			return nil
		})
	})
	runGit := func(args ...string) string {
		c := exec.Command("git", args...)
		c.Dir = repoDir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed (%v):\n%s", args, err, string(out))
		}
		return string(out)
	}
	runGit("init")
	runGit("config", "user.email", "ci@watcher.dev")
	runGit("config", "user.name", "Watcher CI")

	if err := steering.InitWatcherWorkspace(repoDir); err != nil {
		t.Fatalf("InitWatcherWorkspace: %v", err)
	}
	topA, err := topic.CreateTopic(repoDir, "topic-a", "Topic Alpha", nil, "")
	if err != nil {
		t.Fatalf("CreateTopic A: %v", err)
	}
	topB, err := topic.CreateTopic(repoDir, "topic-b", "Topic Beta", nil, "")
	if err != nil {
		t.Fatalf("CreateTopic B: %v", err)
	}
	subA, err := topic.CreateTopic(repoDir, "sub-a", "Subtopic Alpha", nil, "topic-a")
	if err != nil {
		t.Fatalf("CreateTopic sub-a: %v", err)
	}
	if err := steering.SetActiveTopic(repoDir, topA); err != nil {
		t.Fatalf("SetActiveTopic A: %v", err)
	}

	runGit("add", ".")
	runGit("commit", "-m", "initial multi-topic workspace")

	// Prepare two active Watcher-launched sessions starting on topic-a
	sess1 := "session-1795002001-101-1111"
	sess2 := "session-1795002002-102-2222"
	for _, s := range []string{sess1, sess2} {
		_ = session.RecordSession(repoDir, topA.ID, session.SessionRecord{
			SessionID: s,
			TopicID:   topA.ID,
			Agent:     "claude",
			Trigger:   "cli-launch",
			StartedAt: time.Now().UTC(),
		})
		_ = session.SaveSessionBinding(repoDir, session.SessionBinding{
			RootSessionID: s,
			SessionID:     s,
			TopicID:       topA.ID,
			TopicPath:     topA.FilePath,
			Agent:         "claude",
			PID:           os.Getpid(),
		})
	}

	tA1 := filepath.Join(repoDir, ".claude-sim", "11111111-1111-1111-1111-000000000001.jsonl")
	tB1 := filepath.Join(repoDir, ".claude-sim", "22222222-2222-2222-2222-000000000002.jsonl")
	writeCLITranscript(t, tA1, "Alpha turn", "Alpha done")
	writeCLITranscript(t, tB1, "Beta turn", "Beta done")

	makeTelemetry := func(tp string) string {
		b, _ := json.Marshal(map[string]interface{}{
			"cwd":             repoDir,
			"transcript_path": tp,
		})
		return string(b)
	}

	// 1. Session 1 syncs tA1 via piped statusline
	out := runWatcherCLI(t, binPath, repoDir, makeTelemetry(tA1), map[string]string{
		"WATCHER_SESSION_ID": sess1,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "statusline", "--compact")
	if !strings.Contains(out, "[topic-a") {
		t.Fatalf("expected statusline on topic-a, got %q", out)
	}

	// 2. Session 1 runs `watcher switch topic-b` in-session -> isolated from Session 2 & global .watcher/active
	switchOut := runWatcherCLI(t, binPath, repoDir, "", map[string]string{
		"WATCHER_SESSION_ID": sess1,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "switch", "topic-b")
	if !strings.Contains(switchOut, "Switched THIS session") {
		t.Errorf("expected session-scoped switch confirmation, got %q", switchOut)
	}

	if cur1 := runWatcherCLI(t, binPath, repoDir, "", map[string]string{
		"WATCHER_SESSION_ID": sess1,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "current"); cur1 != "topic-b" {
		t.Errorf("expected sess1 current topic 'topic-b', got %q", cur1)
	}
	if cur2 := runWatcherCLI(t, binPath, repoDir, "", map[string]string{
		"WATCHER_SESSION_ID": sess2,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "current"); cur2 != "topic-a" {
		t.Errorf("expected sess2 current topic to stay 'topic-a', got %q", cur2)
	}
	if curGlobal := runWatcherCLI(t, binPath, repoDir, "", nil, "current"); curGlobal != "topic-a" {
		t.Errorf("expected global .watcher/active to stay 'topic-a', got %q", curGlobal)
	}

	// 3. Immediately after switch (without needing /clear): sess1's session is already tagged under topic-b
	//    while topic-a retains its original record; statusline cleanly shows topic-b.
	postSwitchOut := runWatcherCLI(t, binPath, repoDir, makeTelemetry(tA1), map[string]string{
		"WATCHER_SESSION_ID": sess1,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "statusline", "--compact")
	if !strings.Contains(postSwitchOut, "[topic-b |") {
		t.Errorf("expected clean topic-b statusline immediately after switch, got %q", postSwitchOut)
	}
	if recsB, _ := session.ListSessions(repoDir, "topic-b"); len(recsB) != 1 || recsB[0].TranscriptPath != tA1 {
		t.Errorf("expected topic-b to immediately show sess1's switched session, got %+v", recsB)
	}

	// 4. Checkpoint in sess1 targets topic-b, leaving topic-a untouched
	_ = runWatcherCLI(t, binPath, repoDir, "", map[string]string{
		"WATCHER_SESSION_ID": sess1,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "checkpoint", "-m", "Switched cleanly to B", "--agent", "claude")

	parsedA, _ := topic.ParseTopicFile(topA.FilePath)
	parsedB, _ := topic.ParseTopicFile(topB.FilePath)
	if len(parsedA.Checkpoints) != 1 || len(parsedB.Checkpoints) != 2 {
		t.Errorf("expected checkpoint only in topic-b (got topic-a=%d, topic-b=%d)", len(parsedA.Checkpoints), len(parsedB.Checkpoints))
	}

	// 5. If user later runs /clear in sess1: new tB1 branches as a child session on topic-b
	postClearOut := runWatcherCLI(t, binPath, repoDir, makeTelemetry(tB1), map[string]string{
		"WATCHER_SESSION_ID": sess1,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "statusline", "--compact")
	if strings.Contains(postClearOut, "run /clear") || !strings.Contains(postClearOut, "[topic-b |") {
		t.Errorf("expected clean topic-b statusline after /clear, got %q", postClearOut)
	}
	recsB, _ := session.ListSessions(repoDir, "topic-b")
	if len(recsB) != 2 || recsB[1].TranscriptPath != tB1 || recsB[1].Trigger != "clear" || recsB[1].ParentID != recsB[0].SessionID {
		t.Errorf("expected topic-b /clear child linking ParentID=%s and tB1, got %+v", recsB[0].SessionID, recsB)
	}
	recsA, _ := session.ListSessions(repoDir, "topic-a")
	var foundOrig bool
	for _, r := range recsA {
		if r.SessionID == sess1 && r.TranscriptPath == tA1 {
			foundOrig = true
		}
	}
	if !foundOrig {
		t.Errorf("expected topic-a to keep sess1 with tA1, got %+v", recsA)
	}

	// 6. Unpinned session (no WATCHER_SESSION_ID): starts on topic-a, stays sticky on topic-a
	// even after another terminal switches global .watcher/active to sub-a, until /clear starts a new transcript.
	tU1 := filepath.Join(repoDir, ".claude-sim", "33333333-3333-3333-3333-000000000003.jsonl")
	tU2 := filepath.Join(repoDir, ".claude-sim", "44444444-4444-4444-4444-000000000004.jsonl")
	writeCLITranscript(t, tU1, "Unpinned on A", "Reply A")
	writeCLITranscript(t, tU2, "Unpinned cleared on sub-a", "Reply sub-a")

	_ = runWatcherCLI(t, binPath, repoDir, makeTelemetry(tU1), nil, "statusline", "--compact")
	_ = runWatcherCLI(t, binPath, repoDir, "", nil, "switch", "--global", subA.ID)

	stickyOut := runWatcherCLI(t, binPath, repoDir, makeTelemetry(tU1), nil, "statusline", "--compact")
	if !strings.Contains(stickyOut, "[topic-a |") {
		t.Errorf("expected unpinned session with owned tU1 to stay sticky on topic-a after global switch, got %q", stickyOut)
	}
	if recsSub, _ := session.ListSessions(repoDir, subA.ID); len(recsSub) != 0 {
		t.Errorf("expected sub-a not to steal tU1, got %+v", recsSub)
	}

	// Unpinned /clear starts tU2 -> now binds to new global topic sub-a
	clearedUnpinnedOut := runWatcherCLI(t, binPath, repoDir, makeTelemetry(tU2), nil, "statusline", "--compact")
	if !strings.Contains(clearedUnpinnedOut, "[sub-a |") {
		t.Errorf("expected unpinned session post-/clear with fresh tU2 to bind to sub-a, got %q", clearedUnpinnedOut)
	}
	if recsSub, _ := session.ListSessions(repoDir, subA.ID); len(recsSub) != 1 || recsSub[0].TranscriptPath != tU2 {
		t.Errorf("expected sub-a to record tU2 post-/clear, got %+v", recsSub)
	}

	// 7. `topic new --no-switch` leaves active topic untouched & git keeps steering zero-diff
	_ = runWatcherCLI(t, binPath, repoDir, "", nil, "topic", "new", "Side Track", "--parent", "topic-a", "--no-switch")
	if curAfter := runWatcherCLI(t, binPath, repoDir, "", nil, "current"); curAfter != subA.ID {
		t.Errorf("expected active topic to stay %q after --no-switch, got %q", subA.ID, curAfter)
	}

	statusOut := runGit("status", "--porcelain")
	for _, line := range strings.Split(statusOut, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "M AGENTS.md") || strings.HasPrefix(trimmed, "M CLAUDE.md") || strings.HasPrefix(trimmed, "M GEMINI.md") {
			t.Errorf("CRITICAL FAILURE: Zero-diff violated on steering file: %s", trimmed)
		}
		for _, ephemeral := range []string{".watcher/active", ".watcher/active.target", ".watcher/locks"} {
			if strings.Contains(trimmed, ephemeral) {
				t.Errorf("CRITICAL FAILURE: Ephemeral file leaked to git status: %s", trimmed)
			}
		}
	}

	// 8. Checkpoint-before-switch (-m), accurate terminology, and multi-topic continuation without /clear
	tA2 := filepath.Join(repoDir, ".claude-sim", "55555555-5555-5555-5555-000000000005.jsonl")
	writeCLITranscript(t, tA2, "Sess2 alpha prompt", "Sess2 alpha reply")
	_ = runWatcherCLI(t, binPath, repoDir, makeTelemetry(tA2), map[string]string{
		"WATCHER_SESSION_ID": sess2,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "statusline", "--compact")

	switchChkOut := runWatcherCLI(t, binPath, repoDir, "", map[string]string{
		"WATCHER_SESSION_ID": sess2,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "switch", "topic-b", "-m", "Wrapped up alpha via switch", "--agent", "claude")
	if strings.Contains(switchChkOut, "Active topic") {
		t.Errorf("expected updated terminology without 'Active topic', got:\n%s", switchChkOut)
	}
	if !strings.Contains(switchChkOut, "Checkpointed 'topic-a'") || !strings.Contains(switchChkOut, "also tag this session") {
		t.Errorf("expected checkpoint confirmation and continuation hint, got:\n%s", switchChkOut)
	}
	parsedA2, _ := topic.ParseTopicFile(topA.FilePath)
	if len(parsedA2.Checkpoints) != 2 || !strings.Contains(parsedA2.Checkpoints[1].Summary, "Wrapped up alpha via switch") {
		t.Errorf("expected switch -m to checkpoint topic-a before switching, got %+v", parsedA2.Checkpoints)
	}

	// Immediately after switch (even before adding new turns), statusline is clean and tA2 is tagged under BOTH topic-a and topic-b
	contOut := runWatcherCLI(t, binPath, repoDir, makeTelemetry(tA2), map[string]string{
		"WATCHER_SESSION_ID": sess2,
		"WATCHER_TOPIC_PATH": topA.FilePath,
	}, "statusline", "--compact")
	if strings.Contains(contOut, "run /clear") || !strings.Contains(contOut, "[topic-b |") {
		t.Errorf("expected clean '[topic-b |' statusline immediately after switch on tA2, got %q", contOut)
	}
	if !session.TopicOwnsTranscript(repoDir, "topic-a", tA2) || !session.TopicOwnsTranscript(repoDir, "topic-b", tA2) {
		t.Errorf("expected switched transcript tA2 to be tagged under BOTH topic-a and topic-b")
	}

	newGammaOut := runWatcherCLI(t, binPath, repoDir, "", nil, "topic", "new", "Gamma Topic")
	if strings.Contains(newGammaOut, "Selected global topic:") || !strings.Contains(newGammaOut, "Workspace:") {
		t.Errorf("expected plain 'topic new' not to auto-activate global topic, got:\n%s", newGammaOut)
	}
	if curAfterGamma := runWatcherCLI(t, binPath, repoDir, "", nil, "current"); curAfterGamma != subA.ID {
		t.Errorf("expected global active topic to stay %q after plain 'topic new', got %q", subA.ID, curAfterGamma)
	}

	newDeltaOut := runWatcherCLI(t, binPath, repoDir, "", nil, "topic", "new", "--global", "Delta Topic")
	if !strings.Contains(newDeltaOut, "Selected global topic:") || !strings.Contains(newDeltaOut, "Workspace:") {
		t.Errorf("expected 'Selected global topic:' and 'Workspace:' with --global, got:\n%s", newDeltaOut)
	}

	// 9. Option B: switch without session or --global fails cleanly; switch --none clears .watcher/active
	noSessCmd := exec.Command(binPath, "switch", "topic-a")
	noSessCmd.Dir = repoDir
	if noSessOut, err := noSessCmd.CombinedOutput(); err == nil {
		t.Errorf("expected 'watcher switch' without session or --global to fail, got:\n%s", string(noSessOut))
	}
	clearOut := runWatcherCLI(t, binPath, repoDir, "", nil, "switch", "--none")
	if !strings.Contains(clearOut, "untagged") {
		t.Errorf("expected 'switch --none' confirmation, got:\n%s", clearOut)
	}
	if _, err := steering.GetActiveTopic(repoDir); err == nil {
		t.Errorf("expected no active topic after 'switch --none'")
	}
}

func TestStatuslineResolvesAgyConversationIDWithoutTranscriptPath(t *testing.T) {
	binDir := t.TempDir()
	binName := "watcher"
	if runtime.GOOS == "windows" {
		binName = "watcher.exe"
	}
	binPath := filepath.Join(binDir, binName)
	if buildOut, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput(); err != nil {
		t.Fatalf("building watcher binary failed (%v):\n%s", err, string(buildOut))
	}

	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)

	repoDir := t.TempDir()
	if err := steering.InitWatcherWorkspace(repoDir); err != nil {
		t.Fatalf("InitWatcherWorkspace: %v", err)
	}
	topAlpha, err := topic.CreateTopic(repoDir, "alpha", "Alpha", nil, "")
	if err != nil {
		t.Fatalf("CreateTopic alpha: %v", err)
	}
	if err := steering.SetActiveTopic(repoDir, topAlpha); err != nil {
		t.Fatalf("SetActiveTopic: %v", err)
	}

	convID := "1cf397ef-6adc-4878-ada8-d503b5dcb20a"
	agyTranscript := filepath.Join(fakeHome, ".gemini", "antigravity", "brain", convID, ".system_generated", "logs", "transcript.jsonl")
	_ = os.MkdirAll(filepath.Dir(agyTranscript), 0755)
	_ = os.WriteFile(agyTranscript, []byte(strings.Join([]string{
		`{"step_index":0,"type":"USER_INPUT","content":"<USER_REQUEST>\nHello agy\n</USER_REQUEST>"}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","content":"Hi there!"}`,
	}, "\n")+"\n"), 0644)

	// Telemetry provides ONLY conversation_id (no transcript_path)
	payload := fmt.Sprintf(`{"cwd":%q,"conversation_id":%q}`, repoDir, convID)
	out := runWatcherCLI(t, binPath, repoDir, payload, nil, "statusline", "--compact")
	if !strings.Contains(out, "[alpha |") {
		t.Fatalf("expected statusline on alpha, got %q", out)
	}

	if !session.TopicOwnsTranscript(repoDir, "alpha", agyTranscript) {
		t.Errorf("expected statusline to resolve conversation_id %s to %s and attach to alpha", convID, agyTranscript)
	}
}

func TestDemoCommandNoTUIScaffoldsIsolatedWorkspace(t *testing.T) {
	binDir := t.TempDir()
	binName := "watcher"
	if runtime.GOOS == "windows" {
		binName = "watcher.exe"
	}
	binPath := filepath.Join(binDir, binName)
	if buildOut, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput(); err != nil {
		t.Fatalf("building watcher binary failed (%v):\n%s", err, string(buildOut))
	}

	isolatedTemp := t.TempDir()
	cmd := exec.Command(binPath, "demo", "--no-tui")
	cmd.Dir = isolatedTemp
	cmd.Env = append(os.Environ(), "TMPDIR="+isolatedTemp, "TMP="+isolatedTemp, "TEMP="+isolatedTemp)
	outBytes, err := cmd.CombinedOutput()
	out := string(outBytes)
	if err != nil {
		t.Fatalf("watcher demo --no-tui failed (%v):\n%s", err, out)
	}

	if !strings.Contains(out, "Created isolated demo workspace:") || !strings.Contains(out, "Zero changes were made") {
		t.Errorf("expected isolated demo banner, got:\n%s", out)
	}

	matches, globErr := filepath.Glob(filepath.Join(isolatedTemp, "watcher-demo-*"))
	if globErr != nil || len(matches) != 1 {
		t.Fatalf("expected 1 watcher-demo-* dir in %s, got %v (err=%v)", isolatedTemp, matches, globErr)
	}
	demoDir := matches[0]
	t.Cleanup(func() {
		_ = filepath.Walk(filepath.Join(demoDir, ".git"), func(p string, info os.FileInfo, err error) error {
			if err == nil && info != nil {
				_ = os.Chmod(p, 0700)
			}
			return nil
		})
	})

	for _, rel := range []string{".watcher/.gitignore", ".watcher/topics/getting-started/topic.md", "AGENTS.md", "CLAUDE.md"} {
		if _, statErr := os.Stat(filepath.Join(demoDir, rel)); statErr != nil {
			t.Errorf("expected demo workspace file %s: %v", rel, statErr)
		}
	}
}
