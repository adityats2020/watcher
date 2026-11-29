package session_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adityats2020/watcher/internal/session"
)

func writeSampleTranscript(t *testing.T, path string, prompt, reply string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("creating transcript dir: %v", err)
	}
	content := strings.Join([]string{
		fmt.Sprintf(`{"type":"user","message":{"content":%q},"timestamp":"2026-11-26T10:00:00Z"}`, prompt),
		fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"text","text":%q}]},"timestamp":"2026-11-26T10:00:05Z"}`, reply),
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("writing transcript %s: %v", path, err)
	}
}

func TestClearCreatesLinkedChildRecord(t *testing.T) {
	tempDir := t.TempDir()
	topicID := "auth-system"
	topicDir := filepath.Join(tempDir, ".watcher", "topics", topicID)
	_ = os.MkdirAll(topicDir, 0755)

	rootSessID := "session-1795000000-100-aa01"
	_ = session.RecordSession(tempDir, topicID, session.SessionRecord{
		SessionID: rootSessID,
		TopicID:   topicID,
		Agent:     "claude",
		Trigger:   "cli-launch",
		StartedAt: time.Now().UTC(),
	})
	_ = session.SaveSessionBinding(tempDir, session.SessionBinding{
		RootSessionID: rootSessID,
		SessionID:     rootSessID,
		TopicID:       topicID,
		TopicPath:     filepath.Join(topicDir, "topic.md"),
		Agent:         "claude",
		PID:           os.Getpid(),
	})

	t1 := filepath.Join(tempDir, "transcripts", "11111111-1111-1111-1111-111111111111.jsonl")
	t2 := filepath.Join(tempDir, "transcripts", "22222222-2222-2222-2222-222222222222.jsonl")
	t3 := filepath.Join(tempDir, "transcripts", "33333333-3333-3333-3333-333333333333.jsonl")
	writeSampleTranscript(t, t1, "Initial session prompt", "Initial reply")
	writeSampleTranscript(t, t2, "Post-clear 1 prompt", "Post-clear 1 reply")
	writeSampleTranscript(t, t3, "Post-clear 2 prompt", "Post-clear 2 reply")

	// 1. Sync first transcript twice -> stays single record
	for i := 0; i < 2; i++ {
		if err := session.SyncSessionFromTranscript(session.SyncOptions{
			RootDir:          tempDir,
			TopicID:          topicID,
			TranscriptPath:   t1,
			WatcherSessionID: rootSessID,
		}); err != nil {
			t.Fatalf("sync t1 (%d): %v", i, err)
		}
	}

	// 2. /clear creates t2 -> appends linked child with ParentID == rootSessID
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          topicID,
		TranscriptPath:   t2,
		WatcherSessionID: rootSessID,
	}); err != nil {
		t.Fatalf("sync t2 after /clear: %v", err)
	}

	// 3. Second /clear creates t3 -> appends grandchild linked to t2's SessionID
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          topicID,
		TranscriptPath:   t3,
		WatcherSessionID: rootSessID,
	}); err != nil {
		t.Fatalf("sync t3 after 2nd /clear: %v", err)
	}

	records, err := session.ListSessions(tempDir, topicID)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 preserved lineage records across /clear transitions, got %d: %+v", len(records), records)
	}
	if records[0].SessionID != rootSessID || records[0].TranscriptPath != t1 || records[0].ParentID != "" {
		t.Errorf("unexpected root record[0]: %+v", records[0])
	}
	if records[1].ParentID != records[0].SessionID || records[1].Trigger != "clear" || records[1].TranscriptPath != t2 {
		t.Errorf("unexpected clear child record[1]: %+v", records[1])
	}
	if records[2].ParentID != records[1].SessionID || records[2].Trigger != "clear" || records[2].TranscriptPath != t3 {
		t.Errorf("unexpected clear grandchild record[2]: %+v", records[2])
	}

	binding, err := session.LoadSessionBinding(tempDir, rootSessID)
	if err != nil {
		t.Fatalf("LoadSessionBinding: %v", err)
	}
	if binding.SessionID != records[2].SessionID || binding.ParentSessionID != records[1].SessionID {
		t.Errorf("expected binding to advance to latest cleared session %s (parent %s), got %+v", records[2].SessionID, records[1].SessionID, binding)
	}
}

func TestParallelSessionsSameTopicDoNotClobber(t *testing.T) {
	tempDir := t.TempDir()
	topicID := "core-architecture"
	topicDir := filepath.Join(tempDir, ".watcher", "topics", topicID)
	_ = os.MkdirAll(topicDir, 0755)

	sess1 := "session-1795000010-200-bb01"
	sess2 := "session-1795000011-201-bb02"
	for _, s := range []string{sess1, sess2} {
		_ = session.RecordSession(tempDir, topicID, session.SessionRecord{
			SessionID: s,
			TopicID:   topicID,
			Agent:     "claude",
			Trigger:   "cli-launch",
			StartedAt: time.Now().UTC(),
		})
		_ = session.SaveSessionBinding(tempDir, session.SessionBinding{
			RootSessionID: s,
			SessionID:     s,
			TopicID:       topicID,
			TopicPath:     filepath.Join(topicDir, "topic.md"),
			Agent:         "claude",
			PID:           os.Getpid(),
		})
	}

	t1 := filepath.Join(tempDir, "transcripts", "aaaa1111-1111-1111-1111-111111111111.jsonl")
	t2 := filepath.Join(tempDir, "transcripts", "bbbb2222-2222-2222-2222-222222222222.jsonl")
	t1Clear := filepath.Join(tempDir, "transcripts", "cccc3333-3333-3333-3333-333333333333.jsonl")
	writeSampleTranscript(t, t1, "Session 1 work", "Reply 1")
	writeSampleTranscript(t, t2, "Session 2 work", "Reply 2")
	writeSampleTranscript(t, t1Clear, "Session 1 after clear", "Reply 1 clear")

	// Interleave telemetry syncs and passive ListSessions calls
	_ = session.SyncSessionFromTranscript(session.SyncOptions{RootDir: tempDir, TopicID: topicID, TranscriptPath: t1, WatcherSessionID: sess1})
	if _, err := session.ListSessions(tempDir, topicID); err != nil {
		t.Fatalf("mid ListSessions: %v", err)
	}
	_ = session.SyncSessionFromTranscript(session.SyncOptions{RootDir: tempDir, TopicID: topicID, TranscriptPath: t2, WatcherSessionID: sess2})
	_ = session.SyncSessionFromTranscript(session.SyncOptions{RootDir: tempDir, TopicID: topicID, TranscriptPath: t1Clear, WatcherSessionID: sess1})
	_ = session.SyncSessionFromTranscript(session.SyncOptions{RootDir: tempDir, TopicID: topicID, TranscriptPath: t2, WatcherSessionID: sess2})

	records, err := session.ListSessions(tempDir, topicID)
	if err != nil {
		t.Fatalf("final ListSessions: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 records (sess1, sess2, sess1-clear), got %d: %+v", len(records), records)
	}

	byTranscript := map[string]session.SessionRecord{}
	for _, r := range records {
		byTranscript[r.TranscriptPath] = r
	}
	if r, ok := byTranscript[t1]; !ok || r.SessionID != sess1 {
		t.Errorf("expected sess1 (%s) to keep t1, got %+v", sess1, r)
	}
	if r, ok := byTranscript[t2]; !ok || r.SessionID != sess2 {
		t.Errorf("expected sess2 (%s) to keep t2 untouched, got %+v", sess2, r)
	}
	if r, ok := byTranscript[t1Clear]; !ok || r.ParentID != sess1 || r.Trigger != "clear" {
		t.Errorf("expected cleared t1Clear to link ParentID=%s with trigger=clear, got %+v", sess1, r)
	}
}

func TestCrossTopicTranscriptTheftPrevented(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)

	tempDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tempDir, ".watcher", "topics", "topic-a"), 0755)
	_ = os.MkdirAll(filepath.Join(tempDir, ".watcher", "topics", "topic-b"), 0755)

	claudeDir, err := session.GetClaudeProjectTranscriptsDir(tempDir)
	if err != nil {
		t.Fatalf("GetClaudeProjectTranscriptsDir: %v", err)
	}
	tB := filepath.Join(claudeDir, "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb.jsonl")
	writeSampleTranscript(t, tB, "Topic B secret conversation", "Topic B reply")

	// Register tB as owned by topic-b
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          "topic-b",
		Agent:            "claude",
		TranscriptPath:   tB,
		WatcherSessionID: "session-1795000020-300-cc01",
	}); err != nil {
		t.Fatalf("registering tB on topic-b: %v", err)
	}

	// Create an empty Claude stub record on topic-a
	sessA := "session-1795000025-301-cc02"
	_ = session.RecordSession(tempDir, "topic-a", session.SessionRecord{
		SessionID: sessA,
		TopicID:   "topic-a",
		Agent:     "claude",
		Trigger:   "cli-launch",
		StartedAt: time.Now().UTC().Add(-10 * time.Second),
	})

	// 1. Passive ListSessions on topic-a must NEVER scrape global Claude dir
	recsA, err := session.ListSessions(tempDir, "topic-a")
	if err != nil {
		t.Fatalf("ListSessions(topic-a): %v", err)
	}
	if len(recsA) != 1 || recsA[0].TranscriptPath != "" {
		t.Fatalf("expected topic-a stub not to steal topic-b transcript on ListSessions, got %+v", recsA)
	}

	// 2. FindAgentTranscriptPath on topic-a must skip tB because topic-b claimed it
	if got := session.FindAgentTranscriptPath(tempDir, "topic-a", sessA, "claude", ""); got != "" {
		t.Errorf("expected FindAgentTranscriptPath not to return topic-b's claimed transcript, got %s", got)
	}

	// 3. Direct SyncSessionFromTranscript targeting topic-a with tB must be rejected silently by ownership guard
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          "topic-a",
		Agent:            "claude",
		TranscriptPath:   tB,
		WatcherSessionID: sessA,
	}); err != nil {
		t.Fatalf("SyncSessionFromTranscript rejected call returned error: %v", err)
	}
	recsA, _ = session.ListSessions(tempDir, "topic-a")
	if recsA[0].TranscriptPath != "" {
		t.Errorf("expected cross-topic ownership guard to prevent stealing tB onto topic-a, got %q", recsA[0].TranscriptPath)
	}

	// 4. Even for an UNCLAIMED transcript tNew, if another same-agent session is currently LIVE,
	//    heuristic exit sync on topic-a must NOT blindly claim tNew
	tNew := filepath.Join(claudeDir, "cccccccc-cccc-cccc-cccc-cccccccccccc.jsonl")
	writeSampleTranscript(t, tNew, "Unclaimed concurrent claude", "Concurrent reply")
	stopLiveB := session.StartLiveSessionWithID(tempDir, "topic-b", "claude", "session-1795000020-300-cc01")
	defer stopLiveB()

	_ = session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          "topic-a",
		Agent:            "claude",
		WatcherSessionID: sessA,
		AllowHeuristic:   true,
	})
	recsA, _ = session.ListSessions(tempDir, "topic-a")
	if recsA[0].TranscriptPath != "" {
		t.Errorf("expected ambiguous heuristic sync to skip claiming %s while topic-b also runs live claude, got %q", tNew, recsA[0].TranscriptPath)
	}
}

func TestResumeOlderSessionDoesNotOverwriteNewerSession(t *testing.T) {
	tempDir := t.TempDir()
	topicID := "auth-system"
	_ = os.MkdirAll(filepath.Join(tempDir, ".watcher", "topics", topicID), 0755)

	t1 := filepath.Join(tempDir, "t", "11111111-0000-0000-0000-000000000001.jsonl")
	t2 := filepath.Join(tempDir, "t", "22222222-0000-0000-0000-000000000002.jsonl")
	t3 := filepath.Join(tempDir, "t", "33333333-0000-0000-0000-000000000003.jsonl")
	writeSampleTranscript(t, t1, "Session 1 prompt", "Session 1 reply")
	writeSampleTranscript(t, t2, "Session 2 prompt", "Session 2 reply")
	writeSampleTranscript(t, t3, "Session 3 prompt", "Session 3 reply")

	now := time.Now().UTC()
	for idx, item := range []struct {
		id   string
		path string
	}{
		{"sess-1", t1},
		{"sess-2", t2},
		{"sess-3", t3},
	} {
		_ = session.RecordSession(tempDir, topicID, session.SessionRecord{
			SessionID:      item.id,
			TopicID:        topicID,
			Agent:          "claude",
			Trigger:        "cli-launch",
			TranscriptPath: item.path,
			StartedAt:      now.Add(time.Duration(idx) * time.Minute),
			Turns:          2,
			Summary:        fmt.Sprintf("Summary %d", idx+1),
		})
	}

	// Simulate resuming sess-1, appending a turn to t1, and syncing with WatcherSessionID="sess-1"
	_ = os.WriteFile(t1, []byte(strings.Join([]string{
		`{"role":"user","content":"Session 1 prompt"}`,
		`{"role":"assistant","content":"Session 1 reply"}`,
		`{"role":"user","content":"Follow-up after resume"}`,
		`{"role":"assistant","content":"Resumed response"}`,
	}, "\n")+"\n"), 0644)

	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          topicID,
		Agent:            "claude",
		TranscriptPath:   t1,
		WatcherSessionID: "sess-1",
	}); err != nil {
		t.Fatalf("sync resumed sess-1: %v", err)
	}

	records, err := session.ListSessions(tempDir, topicID)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("expected all 3 sessions intact, got %d", len(records))
	}
	if records[0].SessionID != "sess-1" || records[0].Turns != 4 {
		t.Errorf("expected sess-1 updated to 4 turns, got %+v", records[0])
	}
	if records[1].SessionID != "sess-2" || records[1].TranscriptPath != t2 {
		t.Errorf("expected sess-2 untouched, got %+v", records[1])
	}
	if records[2].SessionID != "sess-3" || records[2].TranscriptPath != t3 {
		t.Errorf("expected sess-3 untouched, got %+v", records[2])
	}
}

func TestConcurrentSessionsJSONLWriteSafety(t *testing.T) {
	tempDir := t.TempDir()
	topicID := "concurrency-stress"
	_ = os.MkdirAll(filepath.Join(tempDir, ".watcher", "topics", topicID), 0755)

	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			sessID := fmt.Sprintf("session-1795001%03d-%d-%04x", i, os.Getpid(), i)
			tPath := filepath.Join(tempDir, "tx", fmt.Sprintf("00000000-0000-0000-0000-%012d.jsonl", i+1))
			content := fmt.Sprintf("{\"role\":\"user\",\"content\":\"Worker %d\"}\n{\"role\":\"assistant\",\"content\":\"Done %d\"}\n", i, i)
			_ = os.MkdirAll(filepath.Dir(tPath), 0755)
			if err := os.WriteFile(tPath, []byte(content), 0644); err != nil {
				errs <- err
				return
			}
			if err := session.RecordSession(tempDir, topicID, session.SessionRecord{
				SessionID: sessID,
				TopicID:   topicID,
				Agent:     "claude",
				Trigger:   "cli-launch",
				StartedAt: time.Now().UTC(),
			}); err != nil {
				errs <- err
				return
			}
			if err := session.SyncSessionFromTranscript(session.SyncOptions{
				RootDir:          tempDir,
				TopicID:          topicID,
				Agent:            "claude",
				TranscriptPath:   tPath,
				WatcherSessionID: sessID,
			}); err != nil {
				errs <- err
				return
			}
			if _, err := session.ListSessions(tempDir, topicID); err != nil {
				errs <- err
			}
		}()
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent worker error: %v", err)
	}

	records, err := session.ListSessions(tempDir, topicID)
	if err != nil {
		t.Fatalf("final ListSessions: %v", err)
	}
	if len(records) != workers {
		t.Fatalf("expected all %d concurrent sessions preserved without loss/corruption, got %d", workers, len(records))
	}
}

func TestDetectStraySessionsIncludesSubtopicsAndMatchesTranscriptPath(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("USERPROFILE", fakeHome)

	tempDir := t.TempDir()
	rootTopicDir := filepath.Join(tempDir, ".watcher", "topics", "root-top")
	subTopicDir := filepath.Join(rootTopicDir, "subtopics", "sub-top")
	_ = os.MkdirAll(subTopicDir, 0755)

	claudeDir, err := session.GetClaudeProjectTranscriptsDir(tempDir)
	if err != nil {
		t.Fatalf("GetClaudeProjectTranscriptsDir: %v", err)
	}

	uuidRoot := filepath.Join(claudeDir, "11111111-aaaa-bbbb-cccc-000000000001.jsonl")
	uuidSub := filepath.Join(claudeDir, "22222222-aaaa-bbbb-cccc-000000000002.jsonl")
	uuidStray := filepath.Join(claudeDir, "33333333-aaaa-bbbb-cccc-000000000003.jsonl")
	writeSampleTranscript(t, uuidRoot, "Root", "Ok")
	writeSampleTranscript(t, uuidSub, "Sub", "Ok")
	writeSampleTranscript(t, uuidStray, "Stray", "Ok")

	// Register using Watcher session IDs (not matching basename UUIDs) plus TranscriptPath on both root and subtopic
	if err := session.RecordSession(tempDir, "root-top", session.SessionRecord{
		SessionID:      "session-1795000100-10-a001",
		TopicID:        "root-top",
		Agent:          "claude",
		TranscriptPath: uuidRoot,
	}); err != nil {
		t.Fatalf("recording root session: %v", err)
	}
	if err := session.RecordSession(tempDir, "sub-top", session.SessionRecord{
		SessionID:      "session-1795000200-10-b002",
		TopicID:        "sub-top",
		Agent:          "claude",
		TranscriptPath: uuidSub,
	}); err != nil {
		t.Fatalf("recording subtopic session: %v", err)
	}

	strays, err := session.DetectStraySessions(tempDir)
	if err == nil {
		t.Fatalf("expected error reporting 1 stray session")
	}
	if len(strays) != 1 || filepath.Clean(strays[0]) != filepath.Clean(uuidStray) {
		t.Fatalf("expected ONLY %s as stray, got %v", uuidStray, strays)
	}

	// Remove the stray transcript -> no strays and nil error
	_ = os.Remove(uuidStray)
	strays, err = session.DetectStraySessions(tempDir)
	if err != nil || len(strays) != 0 {
		t.Fatalf("expected (nil, nil) once stray removed, got (%v, %v)", strays, err)
	}
}

func TestIntentionalSwitchContinuationTagsBothTopicsWhileBlockingOtherPanes(t *testing.T) {
	tempDir := t.TempDir()
	for _, id := range []string{"topic-a", "topic-b", "topic-c"} {
		_ = os.MkdirAll(filepath.Join(tempDir, ".watcher", "topics", id), 0755)
	}

	sess1 := "session-1795005001-101-aa11"
	sess2 := "session-1795005002-102-bb22"
	_ = session.RecordSession(tempDir, "topic-a", session.SessionRecord{
		SessionID: sess1,
		TopicID:   "topic-a",
		Agent:     "claude",
		Trigger:   "cli-launch",
		StartedAt: time.Now().UTC(),
	})
	_ = session.SaveSessionBinding(tempDir, session.SessionBinding{
		RootSessionID: sess1,
		SessionID:     sess1,
		TopicID:       "topic-a",
		TopicPath:     filepath.Join(tempDir, ".watcher", "topics", "topic-a", "topic.md"),
		Agent:         "claude",
		PID:           os.Getpid(),
	})

	_ = session.RecordSession(tempDir, "topic-c", session.SessionRecord{
		SessionID: sess2,
		TopicID:   "topic-c",
		Agent:     "claude",
		Trigger:   "cli-launch",
		StartedAt: time.Now().UTC(),
	})
	_ = session.SaveSessionBinding(tempDir, session.SessionBinding{
		RootSessionID: sess2,
		SessionID:     sess2,
		TopicID:       "topic-c",
		TopicPath:     filepath.Join(tempDir, ".watcher", "topics", "topic-c", "topic.md"),
		Agent:         "claude",
		PID:           os.Getpid(),
	})

	tA1 := filepath.Join(tempDir, "transcripts", "aaaa0001-0000-0000-0000-000000000001.jsonl")
	tB2 := filepath.Join(tempDir, "transcripts", "bbbb0002-0000-0000-0000-000000000002.jsonl")
	writeSampleTranscript(t, tA1, "Alpha question", "Alpha answer")
	writeSampleTranscript(t, tB2, "Fresh post-clear question", "Fresh post-clear answer")

	// 1. sess1 syncs tA1 on topic-a (2 turns)
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          "topic-a",
		TranscriptPath:   tA1,
		WatcherSessionID: sess1,
	}); err != nil {
		t.Fatalf("sync initial tA1: %v", err)
	}

	// 2. sess1 intentionally switches to topic-b
	if _, err := session.SwitchSessionBinding(tempDir, sess1, "topic-b", filepath.Join(tempDir, ".watcher", "topics", "topic-b", "topic.md")); err != nil {
		t.Fatalf("SwitchSessionBinding: %v", err)
	}

	// 3. Immediately after switching (even before any new turns or /clear):
	//    shared-switch allowance is true for sess1 and topic-b tags tA1 while topic-a retains it
	if !session.ShouldAllowSharedSwitchTranscript(tempDir, "topic-b", sess1, tA1) {
		t.Fatalf("expected ShouldAllowSharedSwitchTranscript=true immediately after intentional switch")
	}
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          "topic-b",
		TranscriptPath:   tA1,
		WatcherSessionID: sess1,
	}); err != nil {
		t.Fatalf("sync tA1 onto topic-b: %v", err)
	}

	// 4. Continuing on tA1 (4 turns > 2) updates topic-b cleanly while topic-a retains its session
	_ = os.WriteFile(tA1, []byte(strings.Join([]string{
		`{"role":"user","content":"Alpha question"}`,
		`{"role":"assistant","content":"Alpha answer"}`,
		`{"role":"user","content":"Continue in beta without clear"}`,
		`{"role":"assistant","content":"Continuing work under beta"}`,
	}, "\n")+"\n"), 0644)

	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          "topic-b",
		TranscriptPath:   tA1,
		WatcherSessionID: sess1,
	}); err != nil {
		t.Fatalf("sync continued tA1 onto topic-b: %v", err)
	}

	recsA, _ := session.ListSessions(tempDir, "topic-a")
	recsB, _ := session.ListSessions(tempDir, "topic-b")
	if len(recsA) != 1 || recsA[0].SessionID != sess1 || recsA[0].TranscriptPath != tA1 {
		t.Fatalf("expected topic-a to KEEP its original session intact, got %+v", recsA)
	}
	if len(recsB) != 1 || recsB[0].TranscriptPath != tA1 || recsB[0].ParentID != sess1 || recsB[0].Trigger != "switch" || recsB[0].Turns != 4 {
		t.Fatalf("expected topic-b to also tag continued tA1 (ParentID=%s, Trigger=switch, Turns=4), got %+v", sess1, recsB)
	}

	// 5. Completely separate pane sess2 on topic-c trying to claim tA1 must still be BLOCKED
	if session.ShouldAllowSharedSwitchTranscript(tempDir, "topic-c", sess2, tA1) {
		t.Fatalf("expected unrelated pane sess2 NOT to qualify for shared-switch")
	}
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          "topic-c",
		TranscriptPath:   tA1,
		WatcherSessionID: sess2,
	}); err != nil {
		t.Fatalf("sync tA1 on unrelated topic-c: %v", err)
	}
	if recsC, _ := session.ListSessions(tempDir, "topic-c"); recsC[0].TranscriptPath != "" {
		t.Fatalf("expected unrelated topic-c NOT to steal tA1, got %+v", recsC)
	}

	// 6. Later /clear in sess1 on topic-b (tB2) branches cleanly on topic-b
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          "topic-b",
		TranscriptPath:   tB2,
		WatcherSessionID: sess1,
	}); err != nil {
		t.Fatalf("sync /clear tB2 on topic-b: %v", err)
	}
	recsB, _ = session.ListSessions(tempDir, "topic-b")
	if len(recsB) != 2 || recsB[1].Trigger != "clear" || recsB[1].ParentID != recsB[0].SessionID || recsB[1].TranscriptPath != tB2 {
		t.Fatalf("expected /clear branch on topic-b after shared switch, got %+v", recsB)
	}
}

func TestAntigravityPlaceholderPathUpdatedInPlaceWithoutClearBranch(t *testing.T) {
	tempDir := t.TempDir()
	topicID := "alpha"
	_ = os.MkdirAll(filepath.Join(tempDir, ".watcher", "topics", topicID), 0755)

	sessID := "session-1795892428-31016-621e"
	_ = session.RecordSession(tempDir, topicID, session.SessionRecord{
		SessionID: sessID,
		TopicID:   topicID,
		Agent:     "agy",
		Trigger:   "cli-launch",
		StartedAt: time.Now().UTC(),
	})

	placeholder := filepath.Join(tempDir, ".gemini", "antigravity", "brain", ".system_generated", "logs", "transcript.jsonl")
	_ = os.MkdirAll(filepath.Dir(placeholder), 0755)
	_ = os.WriteFile(placeholder, []byte(""), 0644)

	realTranscript := filepath.Join(tempDir, ".gemini", "antigravity", "brain", "1cf397ef-6adc-4878-ada8-d503b5dcb20a", ".system_generated", "logs", "transcript.jsonl")
	writeSampleTranscript(t, realTranscript, "Hi alpha", "Hello from agy")

	// 1. Startup emits UUID-less placeholder
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          topicID,
		Agent:            "agy",
		TranscriptPath:   placeholder,
		WatcherSessionID: sessID,
	}); err != nil {
		t.Fatalf("sync placeholder: %v", err)
	}

	// 2. First prompt assigns real UUID path -> must update in-place, NOT branch "clear"
	if err := session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          tempDir,
		TopicID:          topicID,
		Agent:            "agy",
		TranscriptPath:   realTranscript,
		WatcherSessionID: sessID,
	}); err != nil {
		t.Fatalf("sync real transcript: %v", err)
	}

	recs, err := session.ListSessions(tempDir, topicID)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(recs) != 1 || recs[0].TranscriptPath != realTranscript || recs[0].Trigger != "cli-launch" {
		t.Fatalf("expected 1 in-place updated record without phantom clear branch, got %+v", recs)
	}
}

func TestSessionBindingTempDirFallbackWhenPrimaryLocksBlocked(t *testing.T) {
	tempDir := t.TempDir()
	// Block .watcher/locks as a regular file so MkdirAll/atomicWriteFile into .watcher/locks fails
	_ = os.MkdirAll(filepath.Join(tempDir, ".watcher"), 0755)
	if err := os.WriteFile(filepath.Join(tempDir, ".watcher", "locks"), []byte("blocked"), 0644); err != nil {
		t.Fatalf("blocking .watcher/locks: %v", err)
	}

	sessID := fmt.Sprintf("session-sandbox-%d", time.Now().UnixNano())
	defer func() { _ = session.RemoveSessionBinding(tempDir, sessID) }()

	err := session.SaveSessionBinding(tempDir, session.SessionBinding{
		RootSessionID: sessID,
		SessionID:     sessID,
		TopicID:       "beta",
		TopicPath:     filepath.Join(tempDir, ".watcher", "topics", "beta", "topic.md"),
		Agent:         "agy",
		PID:           os.Getpid(),
	})
	if err != nil {
		t.Fatalf("expected SaveSessionBinding to fall back to os.TempDir when .watcher/locks is blocked, got: %v", err)
	}

	loaded, err := session.LoadSessionBinding(tempDir, sessID)
	if err != nil || loaded == nil || loaded.TopicID != "beta" {
		t.Fatalf("expected LoadSessionBinding to read temp fallback binding for beta, got %+v (err=%v)", loaded, err)
	}
}
