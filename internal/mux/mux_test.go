package mux_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/adityats2020/watcher/internal/mux"
	"github.com/adityats2020/watcher/internal/topic"
)

type mockRunner struct {
	env      map[string]string
	binaries map[string]bool
	calls    []string
}

func newMockRunner() *mockRunner {
	return &mockRunner{
		env:      make(map[string]string),
		binaries: make(map[string]bool),
	}
}

func (m *mockRunner) Run(name string, args ...string) ([]byte, error) {
	call := name + " " + strings.Join(args, " ")
	m.calls = append(m.calls, call)
	if strings.Contains(call, "cmux list-workspaces --json") {
		return []byte(`[{"id":"workspace:99","name":"Workspace 2"}]`), nil
	}
	if strings.Contains(call, "list-workspaces --json") {
		for _, prev := range m.calls {
			if strings.Contains(prev, "new-workspace --name auth-system") {
				return []byte(`[{"id":"ws-auth-1","name":"auth-system","activePtyId":"daemon-pty-1"}]`), nil
			}
		}
		return []byte(`[]`), nil
	}
	if strings.Contains(call, "new-workspace") {
		return []byte(`{"id":"ws-auth-1","name":"auth-system"}`), nil
	}
	if strings.Contains(call, "new-surface") {
		return []byte(`{"id":"surf-2","ptyId":"daemon-pty-2"}`), nil
	}
	if strings.Contains(call, "tmux new-window") {
		return []byte("%11\n"), nil
	}
	if strings.Contains(call, "tmux display-message") && strings.Contains(call, "#{window_id}") {
		return []byte("@2\n"), nil
	}
	if strings.Contains(call, "tmux list-clients") {
		return []byte("/dev/pts/2\n"), nil
	}
	if strings.Contains(call, "tmux display-message") && strings.Contains(call, "#{session_name}") {
		if strings.Contains(call, "-t %1") {
			return []byte("launchpad-101\n"), nil
		}
		if strings.Contains(call, "-t %2") {
			return []byte("launchpad-102\n"), nil
		}
		if strings.Contains(call, "-t %3") {
			return []byte("launchpad-103\n"), nil
		}
		return []byte("launchpad-100\n"), nil
	}
	if strings.Contains(call, "tmux has-session -t =getting-started") {
		for _, prev := range m.calls[:len(m.calls)-1] {
			if strings.Contains(prev, "rename-session -t launchpad-101 getting-started") {
				return []byte(""), nil
			}
		}
		return nil, fmt.Errorf("session not found")
	}
	if strings.Contains(call, "tmux has-session -t =") {
		return nil, fmt.Errorf("session not found")
	}
	if strings.Contains(call, "tmux list-windows") {
		return []byte("0: cockpit\n"), nil
	}
	if strings.Contains(call, "herdr workspace list") {
		for _, prev := range m.calls[:len(m.calls)-1] {
			if strings.Contains(prev, "herdr workspace rename ws_init core-architecture") {
				return []byte(`{"result":[{"workspace_id":"ws_init","label":"core-architecture","tab_count":1},{"workspace_id":"ws_temp","label":"Workspace 2","tab_count":1}]}`), nil
			}
		}
		return []byte(`{"result":[{"workspace_id":"ws_init","label":"default","tab_count":1}]}`), nil
	}
	if strings.Contains(call, "herdr tab create") {
		return []byte(`{"result":{"workspace_id":"ws_init","tab_id":"tab_2","root_pane":{"pane_id":"pane_2"}}}`), nil
	}
	if strings.Contains(call, "herdr workspace create") {
		return []byte(`{"result":{"workspace_id":"ws_new","active_tab_id":"tab_3","root_pane":{"pane_id":"pane_3"}}}`), nil
	}
	return []byte(`{"id":"workspace:1"}`), nil
}

func (m *mockRunner) LookPath(file string) (string, error) {
	if m.binaries[file] {
		return "/usr/bin/" + file, nil
	}
	return "", fmt.Errorf("not found")
}

func (m *mockRunner) Getenv(key string) string {
	return m.env[key]
}

func TestCMUXGroupsMultipleSessionsAndSubtopicsUnderParentTopic(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mux-cmux-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	runner := newMockRunner()
	runner.binaries["cmux"] = true

	rootTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:    "core-architecture",
			Title: "Core Architecture",
		},
	}
	subTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:          "zero-diff-symlinks",
			Title:       "Zero Diff Symlinks",
			ParentTopic: "core-architecture",
		},
	}

	// 1. First session in root topic 'core-architecture' (workspace:1)
	runner.env["CMUX_WORKSPACE_ID"] = "workspace:1"
	entry1, err := mux.SyncCurrentTabToTopicGroup(tempDir, rootTopic, "claude", runner)
	if err != nil {
		t.Fatalf("session 1 sync failed: %v", err)
	}
	if entry1.GroupID != "core-architecture" {
		t.Errorf("expected group ID 'core-architecture', got '%s'", entry1.GroupID)
	}

	// 2. Second session in same topic 'core-architecture' (workspace:2)
	runner.env["CMUX_WORKSPACE_ID"] = "workspace:2"
	entry2, err := mux.SyncCurrentTabToTopicGroup(tempDir, rootTopic, "agy", runner)
	if err != nil {
		t.Fatalf("session 2 sync failed: %v", err)
	}
	if len(entry2.WorkspaceIDs) != 2 {
		t.Errorf("expected 2 workspaces in topic group, got %d", len(entry2.WorkspaceIDs))
	}

	// 3. Third session in SUBTOPIC 'zero-diff-symlinks' (workspace:3) -> MUST group under 'core-architecture'!
	runner.env["CMUX_WORKSPACE_ID"] = "workspace:3"
	entry3, err := mux.SyncCurrentTabToTopicGroup(tempDir, subTopic, "claude", runner)
	if err != nil {
		t.Fatalf("subtopic session sync failed: %v", err)
	}
	if entry3.GroupID != "core-architecture" {
		t.Errorf("expected subtopic to group under 'core-architecture', got '%s'", entry3.GroupID)
	}
	if len(entry3.WorkspaceIDs) != 3 {
		t.Errorf("expected 3 workspaces grouped under 'core-architecture', got %d", len(entry3.WorkspaceIDs))
	}

	joinedCalls := strings.Join(runner.calls, "\n")
	// Verify 1st session created the workspace-group and renamed with compact logo-free title
	if !strings.Contains(joinedCalls, "cmux rename-workspace --workspace workspace:1 core-architecture • claude") {
		t.Errorf("expected compact logo-free tab rename for 1st session, got:\n%s", joinedCalls)
	}
	if !strings.Contains(joinedCalls, "cmux workspace-group create --name core-architecture --from workspace:1") {
		t.Errorf("expected cmux workspace-group create for 1st session, got:\n%s", joinedCalls)
	}
	// Verify 2nd session added workspace:2 to core-architecture group
	if !strings.Contains(joinedCalls, "cmux workspace-group add --group core-architecture --workspace workspace:2") {
		t.Errorf("expected cmux workspace-group add for 2nd session, got:\n%s", joinedCalls)
	}
	// Verify subtopic session added workspace:3 to parent core-architecture group with subtopic indicator
	if !strings.Contains(joinedCalls, "cmux rename-workspace --workspace workspace:3 ↳ zero-diff-symlinks • claude") {
		t.Errorf("expected subtopic tab rename, got:\n%s", joinedCalls)
	}
	if !strings.Contains(joinedCalls, "cmux workspace-group add --group core-architecture --workspace workspace:3") {
		t.Errorf("expected subtopic session to be added to parent 'core-architecture' group, got:\n%s", joinedCalls)
	}

	// 4. Verify starting a session from another cmux window/workspace ("workspace:99") redirects into existing group
	//    and closes the transient "Workspace 2" launchpad!
	runner.env["CMUX_WORKSPACE_ID"] = "workspace:99"
	if !mux.ShouldRedirectToTopicGroup(tempDir, subTopic, runner, false) {
		t.Errorf("expected ShouldRedirectToTopicGroup=true when starting session from another cmux window")
	}
	if _, err := mux.SpawnGroupedTab(tempDir, subTopic, "claude", runner); err != nil {
		t.Fatalf("cmux cross-window SpawnGroupedTab failed: %v", err)
	}
	joinedAfterSpawn := strings.Join(runner.calls, "\n")
	if !strings.Contains(joinedAfterSpawn, "cmux close-workspace --workspace workspace:99") {
		t.Errorf("expected transient 'Workspace 2' (workspace:99) to be closed after redirecting to topic group, got:\n%s", joinedAfterSpawn)
	}
}

func TestWMUXWindowsEquivalentGrouping(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mux-wmux-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	runner := newMockRunner()
	runner.binaries["wmux"] = true

	rootTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:    "auth-system",
			Title: "Auth System",
		},
	}
	subTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:          "oauth-pkce",
			Title:       "OAuth PKCE",
			ParentTopic: "auth-system",
		},
	}

	// 1st session in root topic 'auth-system' -> creates 'auth-system' sidebar workspace in wmux
	if _, err := mux.SpawnGroupedTab(tempDir, rootTopic, "claude", runner); err != nil {
		t.Fatalf("1st wmux spawn failed: %v", err)
	}

	// 2nd session in subtopic 'oauth-pkce' -> reuses 'auth-system' workspace and opens a 2nd surface (tab) inside it!
	if _, err := mux.SpawnGroupedTab(tempDir, subTopic, "agy", runner); err != nil {
		t.Fatalf("2nd wmux subtopic spawn failed: %v", err)
	}

	joinedCalls := strings.Join(runner.calls, "\n")
	if !strings.Contains(joinedCalls, "new-workspace --name auth-system --json") {
		t.Errorf("expected 1st session to create 'auth-system' workspace in wmux, got:\n%s", joinedCalls)
	}
	if !strings.Contains(joinedCalls, "new-surface --json") {
		t.Errorf("expected 2nd (subtopic) session to open a new surface inside 'auth-system' workspace, got:\n%s", joinedCalls)
	}
	if !strings.Contains(joinedCalls, "focus-surface surf-2") {
		t.Errorf("expected 2nd (subtopic) session to focus newly created surface 'surf-2', got:\n%s", joinedCalls)
	}
	if !strings.Contains(joinedCalls, "set-status ↳ oauth-pkce • agy (2 sessions) --pane daemon-pty-2") {
		t.Errorf("expected subtopic status badge on 2nd surface, got:\n%s", joinedCalls)
	}

	// Verify ShouldRedirectToTopicGroup:
	// 1. When user starts a session from ANY OTHER window ("ws-other-window") for the same topic or subtopic,
	//    ShouldRedirectToTopicGroup returns true so it opens inside the already-opened 'auth-system' sidebar group!
	runner.env["WMUX_WORKSPACE_ID"] = "ws-other-window"
	if !mux.ShouldRedirectToTopicGroup(tempDir, subTopic, runner, false) {
		t.Errorf("expected ShouldRedirectToTopicGroup=true when starting session from another wmux window")
	}
	// 2. When already inside the spawned grouped tab (--in-grouped-tab), ShouldRedirectToTopicGroup returns false
	if mux.ShouldRedirectToTopicGroup(tempDir, subTopic, runner, true) {
		t.Errorf("expected ShouldRedirectToTopicGroup=false when --in-grouped-tab is true")
	}
}

func TestSpawnGroupedTabSubtopicInCMUX(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mux-spawn-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	runner := newMockRunner()
	runner.env["CMUX_SOCKET"] = "/tmp/cmux.sock"

	subTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:          "jwt-refresh",
			Title:       "JWT Refresh",
			ParentTopic: "auth-system",
		},
	}

	kind, err := mux.SpawnGroupedTab(tempDir, subTopic, "claude", runner)
	if err != nil {
		t.Fatalf("SpawnGroupedTab failed: %v", err)
	}
	if kind != mux.KindCMUX {
		t.Errorf("expected KindCMUX, got %s", kind)
	}

	joinedCalls := strings.Join(runner.calls, "\n")
	if !strings.Contains(joinedCalls, "cmux new-workspace --name ↳ jwt-refresh • claude") {
		t.Errorf("expected subtopic workspace to be created with title '↳ jwt-refresh • claude', got:\n%s", joinedCalls)
	}
	if !strings.Contains(joinedCalls, "cmux workspace-group create --name auth-system --from ws-auth-1") {
		t.Errorf("expected subtopic tab to create/join parent 'auth-system' workspace-group --from ws-auth-1, got:\n%s", joinedCalls)
	}
}

func TestHerdrLinuxGrouping(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mux-herdr-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	runner := newMockRunner()
	runner.env["HC_TERMINAL_ID"] = "term-101"
	runner.binaries["hc"] = true

	rootTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:    "auth-system",
			Title: "Auth System",
		},
	}
	subTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:          "oauth-pkce",
			Title:       "OAuth PKCE",
			ParentTopic: "auth-system",
		},
	}

	// 1st session in root topic 'auth-system'
	if _, err := mux.SyncCurrentTabToTopicGroup(tempDir, rootTopic, "claude", runner); err != nil {
		t.Fatalf("herdr sync failed: %v", err)
	}

	// 2nd session in subtopic 'oauth-pkce' from another terminal -> redirects and spawns via hc run --bg --name
	runner.env["HC_TERMINAL_ID"] = "term-202"
	if !mux.ShouldRedirectToTopicGroup(tempDir, subTopic, runner, false) {
		t.Errorf("expected ShouldRedirectToTopicGroup=true when starting 2nd session in Herdr from another terminal")
	}

	kind, err := mux.SpawnGroupedTab(tempDir, subTopic, "agy", runner)
	if err != nil {
		t.Fatalf("Herdr SpawnGroupedTab failed: %v", err)
	}
	if kind != mux.KindHerdr {
		t.Errorf("expected KindHerdr, got %s", kind)
	}

	joinedCalls := strings.Join(runner.calls, "\n")
	if !strings.Contains(joinedCalls, "/usr/bin/hc run --bg --name auth-system/↳oauth-pkce•agy") {
		t.Errorf("expected Herdr hc run with grouped topic/subtopic name, got:\n%s", joinedCalls)
	}
}

func TestHerdrFullWorkspaceAndTabGrouping(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mux-herdr-full-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	runner := newMockRunner()
	runner.binaries["herdr"] = true
	runner.env["HERDR_ENV"] = "1"
	runner.env["HERDR_WORKSPACE_ID"] = "ws_init"
	runner.env["HERDR_TAB_ID"] = "tab_1"
	runner.env["HERDR_PANE_ID"] = "pane_1"

	rootTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:    "core-architecture",
			Title: "Core Architecture",
		},
	}
	subTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:          "zero-diff-symlinks",
			Title:       "Zero Diff Symlinks",
			ParentTopic: "core-architecture",
		},
	}

	// 1. 1st session in ws_init on core-architecture -> stays in ws_init and renames workspace & tab
	if mux.ShouldRedirectToTopicGroup(tempDir, rootTopic, runner, false) {
		t.Errorf("expected ShouldRedirectToTopicGroup=false for 1st session in fresh Herdr workspace")
	}
	if _, err := mux.SyncCurrentTabToTopicGroup(tempDir, rootTopic, "claude", runner); err != nil {
		t.Fatalf("Herdr sync 1 failed: %v", err)
	}

	// 2. 2nd session from transient "Workspace 2" (ws_temp) on subtopic 'zero-diff-symlinks' ->
	//    redirects into ws_init, creates a new tab + runs pane command, and closes ws_temp!
	runner.env["HERDR_WORKSPACE_ID"] = "ws_temp"
	runner.env["HERDR_TAB_ID"] = "tab_temp"
	runner.env["HERDR_PANE_ID"] = "pane_temp"
	if !mux.ShouldRedirectToTopicGroup(tempDir, subTopic, runner, false) {
		t.Errorf("expected ShouldRedirectToTopicGroup=true when starting subtopic from another Herdr workspace")
	}

	kind, err := mux.SpawnGroupedTab(tempDir, subTopic, "agy", runner)
	if err != nil {
		t.Fatalf("Herdr SpawnGroupedTab failed: %v", err)
	}
	if kind != mux.KindHerdr {
		t.Errorf("expected KindHerdr, got %s", kind)
	}

	joinedCalls := strings.Join(runner.calls, "\n")
	for _, want := range []string{
		"/usr/bin/herdr workspace rename ws_init core-architecture",
		"/usr/bin/herdr tab rename tab_1 core-architecture • claude",
		"/usr/bin/herdr workspace focus ws_init",
		"/usr/bin/herdr tab create --workspace ws_init --cwd",
		"--label ↳ zero-diff-symlinks • agy --focus",
		"/usr/bin/herdr pane run pane_2",
		"/usr/bin/herdr workspace close ws_temp",
	} {
		if !strings.Contains(joinedCalls, want) {
			t.Errorf("expected Herdr call containing %q, got:\n%s", want, joinedCalls)
		}
	}
}

func TestTMUXWindowLabelingAndAdjacentGrouping(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mux-tmux-test-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	runner := newMockRunner()
	runner.env["TMUX"] = "/tmp/tmux-1000/default,123,0"
	runner.env["TMUX_PANE"] = "%1"

	rootTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:    "getting-started",
			Title: "Getting Started",
		},
	}
	subTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:          "workflow-guide",
			Title:       "Workflow Guide",
			ParentTopic: "getting-started",
		},
	}
	otherTopic := &topic.Topic{
		Frontmatter: topic.Frontmatter{
			ID:    "multiplexer-integrations",
			Title: "Multiplexer Integrations",
		},
	}

	// 1. Tab 1 (%1 in launchpad-101) starts 'getting-started' -> renames session to 'getting-started'
	if mux.ShouldRedirectToTopicGroup(tempDir, rootTopic, runner, false) {
		t.Errorf("expected ShouldRedirectToTopicGroup=false for 1st session of getting-started")
	}
	if _, err := mux.SyncCurrentTabToTopicGroup(tempDir, rootTopic, "agy", runner); err != nil {
		t.Fatalf("tmux sync 1 failed: %v", err)
	}

	// 2. Tab 2 (%2 in launchpad-102) starts subtopic 'workflow-guide' ->
	//    ShouldRedirectToTopicGroup=true! Spawns window directly inside Tab 1's 'getting-started'
	//    tmux session and closes Tab 2's temporary 'launchpad-102' session (just like wmux)!
	runner.env["TMUX_PANE"] = "%2"
	if !mux.ShouldRedirectToTopicGroup(tempDir, subTopic, runner, false) {
		t.Errorf("expected ShouldRedirectToTopicGroup=true when starting subtopic from Tab 2 while getting-started is open in Tab 1")
	}
	if _, err := mux.SpawnGroupedTab(tempDir, subTopic, "claude", runner); err != nil {
		t.Fatalf("tmux SpawnGroupedTab failed: %v", err)
	}

	// 3. Tab 3 (%3 in launchpad-103) starts a DIFFERENT topic 'multiplexer-integrations' ->
	//    ShouldRedirectToTopicGroup=false! Stays open as its own isolated 'multiplexer-integrations' tmux session!
	runner.env["TMUX_PANE"] = "%3"
	if mux.ShouldRedirectToTopicGroup(tempDir, otherTopic, runner, false) {
		t.Errorf("expected ShouldRedirectToTopicGroup=false for 1st session of multiplexer-integrations")
	}
	if _, err := mux.SyncCurrentTabToTopicGroup(tempDir, otherTopic, "claude", runner); err != nil {
		t.Fatalf("tmux sync 3 failed: %v", err)
	}

	joinedCalls := strings.Join(runner.calls, "\n")
	if !strings.Contains(joinedCalls, "tmux rename-session -t launchpad-101 getting-started") {
		t.Errorf("expected Tab 1 session to be renamed to 'getting-started', got:\n%s", joinedCalls)
	}
	if !strings.Contains(joinedCalls, "tmux rename-window -t %1 getting-started • agy") {
		t.Errorf("expected Tab 1 window rename 'getting-started • agy', got:\n%s", joinedCalls)
	}
	if !strings.Contains(joinedCalls, "tmux new-window -P -F #{pane_id} -n ↳ workflow-guide • claude") ||
		!strings.Contains(joinedCalls, "-t =getting-started:") ||
		!strings.Contains(joinedCalls, "tmux select-window -t %11") ||
		!strings.Contains(joinedCalls, "tmux kill-session -t launchpad-102") {
		t.Errorf("expected Tab 2 (subtopic) to move into '=getting-started:', focus window %%11 in Tab 1, and close 'launchpad-102' to quit watcher in Tab 2, got:\n%s", joinedCalls)
	}
	if !strings.Contains(joinedCalls, "tmux rename-session -t launchpad-103 multiplexer-integrations") {
		t.Errorf("expected Tab 3 (different topic) to get its own isolated tmux session 'multiplexer-integrations', got:\n%s", joinedCalls)
	}
}

type realCMUXWorkspace struct {
	ID          string `json:"id"`
	Ref         string `json:"ref"`
	CustomTitle string `json:"custom_title"`
	Title       string `json:"title"`
	Selected    bool   `json:"selected"`
}

type realCMUXGroup struct {
	AnchorWorkspaceRef  string   `json:"anchor_workspace_ref"`
	MemberCount         int      `json:"member_count"`
	MemberWorkspaceRefs []string `json:"member_workspace_refs"`
	Name                string   `json:"name"`
	Ref                 string   `json:"ref"`
}

type realCMUXMockRunner struct {
	env        map[string]string
	workspaces []realCMUXWorkspace
	groups     []realCMUXGroup
	calls      []string
	nextWS     int
	nextGrp    int
}

func (m *realCMUXMockRunner) LookPath(file string) (string, error) {
	if file == "cmux" {
		return "/opt/homebrew/bin/cmux", nil
	}
	return "", fmt.Errorf("not found")
}

func (m *realCMUXMockRunner) Getenv(key string) string {
	return m.env[key]
}

func (m *realCMUXMockRunner) Run(name string, args ...string) ([]byte, error) {
	call := name + " " + strings.Join(args, " ")
	m.calls = append(m.calls, call)

	const aliasNotice = "cmux: 'list-workspaces' is now an alias for 'cmux workspace list'. The legacy form keeps working indefinitely; set CMUX_QUIET=1 to silence this notice.\n"

	if name != "cmux" || len(args) == 0 {
		return nil, fmt.Errorf("unexpected command: %s", call)
	}

	switch args[0] {
	case "list-workspaces":
		body, _ := json.Marshal(map[string]any{
			"window_ref": "window:1000000000",
			"workspaces": m.workspaces,
		})
		return append([]byte(aliasNotice), body...), nil

	case "new-workspace":
		title := "Workspace"
		for i := 0; i < len(args)-1; i++ {
			if args[i] == "--name" {
				title = args[i+1]
			}
		}
		m.nextWS++
		ref := fmt.Sprintf("workspace:100000000%d", m.nextWS)
		uuid := fmt.Sprintf("uuid-%d", m.nextWS)
		m.workspaces = append(m.workspaces, realCMUXWorkspace{
			ID:          uuid,
			Ref:         ref,
			CustomTitle: title,
			Title:       title,
		})
		body, _ := json.Marshal(map[string]any{
			"id":            uuid,
			"workspace_ref": ref,
		})
		return body, nil

	case "workspace-group":
		if len(args) < 2 {
			return nil, fmt.Errorf("missing subcommand")
		}
		switch args[1] {
		case "list":
			body, _ := json.Marshal(map[string]any{
				"window_ref": "window:1000000000",
				"groups":     m.groups,
			})
			return body, nil

		case "create":
			var grpName, fromRef string
			for i := 0; i < len(args)-1; i++ {
				switch args[i] {
				case "--name":
					grpName = args[i+1]
				case "--from":
					fromRef = args[i+1]
				}
			}
			grpRef := fmt.Sprintf("workspace_group:100000000%d", m.nextGrp)
			m.nextGrp++
			var members []string
			if fromRef != "" {
				members = strings.Split(fromRef, ",")
			}
			anchor := ""
			if len(members) > 0 {
				anchor = members[0]
			}
			m.groups = append(m.groups, realCMUXGroup{
				Ref:                 grpRef,
				Name:                grpName,
				AnchorWorkspaceRef:  anchor,
				MemberWorkspaceRefs: members,
				MemberCount:         len(members),
			})
			body, _ := json.Marshal(map[string]any{"group_ref": grpRef})
			return body, nil

		case "add":
			var targetGrp, wsRef string
			for i := 0; i < len(args)-1; i++ {
				switch args[i] {
				case "--group":
					targetGrp = args[i+1]
				case "--workspace":
					wsRef = args[i+1]
				}
			}
			for i := range m.groups {
				if m.groups[i].Ref == targetGrp {
					m.groups[i].MemberWorkspaceRefs = append(m.groups[i].MemberWorkspaceRefs, wsRef)
					m.groups[i].MemberCount = len(m.groups[i].MemberWorkspaceRefs)
					return []byte(`{"ok":true}`), nil
				}
			}
			return []byte(`{"error":"group not found by ref"}`), fmt.Errorf("group %q not found", targetGrp)
		}
	}
	return []byte(`{"ok":true}`), nil
}

func TestCMUXRealMacOSWrappedJSONAndMultiSessionGrouping(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "mux-cmux-real-json-*")
	if err != nil {
		t.Fatalf("creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	runner := &realCMUXMockRunner{
		env: map[string]string{}, // Empty CMUX_WORKSPACE_ID simulates external ttyd shell
		workspaces: []realCMUXWorkspace{
			{ID: "uuid-0", Ref: "workspace:1000000000", CustomTitle: "Initial Shell", Title: "Initial Shell", Selected: true},
		},
	}

	topicCore := &topic.Topic{
		Frontmatter: topic.Frontmatter{ID: "core-architecture", Title: "Core Architecture"},
	}
	topicStart := &topic.Topic{
		Frontmatter: topic.Frontmatter{ID: "getting-started", Title: "Getting Started"},
	}

	// Session 1: core-architecture (copilot) from external ttyd shell -> redirects into cmux
	if !mux.ShouldRedirectToTopicGroup(tempDir, topicCore, runner, false) {
		t.Fatalf("expected ShouldRedirectToTopicGroup=true from external shell when cmux is reachable")
	}
	if _, err := mux.SpawnGroupedTab(tempDir, topicCore, "copilot", runner); err != nil {
		t.Fatalf("session 1 SpawnGroupedTab failed: %v", err)
	}

	// Session 2: core-architecture (claude) from external ttyd shell -> MUST join workspace_group:1000000000, NOT duplicate!
	if !mux.ShouldRedirectToTopicGroup(tempDir, topicCore, runner, false) {
		t.Fatalf("expected ShouldRedirectToTopicGroup=true for session 2")
	}
	if _, err := mux.SpawnGroupedTab(tempDir, topicCore, "claude", runner); err != nil {
		t.Fatalf("session 2 SpawnGroupedTab failed: %v", err)
	}

	// Session 3: getting-started (copilot) -> MUST get its own separate workspace_group:1000000001
	if !mux.ShouldRedirectToTopicGroup(tempDir, topicStart, runner, false) {
		t.Fatalf("expected ShouldRedirectToTopicGroup=true for session 3")
	}
	if _, err := mux.SpawnGroupedTab(tempDir, topicStart, "copilot", runner); err != nil {
		t.Fatalf("session 3 SpawnGroupedTab failed: %v", err)
	}

	// Simulate child session inside workspace:1000000002 (UUID "uuid-2") running SyncCurrentTabToTopicGroup:
	// MUST resolve UUID -> workspace:1000000002, see it's already in core-architecture, and create NO duplicate group!
	runner.env["CMUX_WORKSPACE_ID"] = "uuid-2"
	if _, err := mux.SyncCurrentTabToTopicGroup(tempDir, topicCore, "claude", runner); err != nil {
		t.Fatalf("child SyncCurrentTabToTopicGroup failed: %v", err)
	}

	if len(runner.groups) != 2 {
		t.Fatalf("expected exactly 2 cmux workspace groups (core-architecture & getting-started), got %d: %+v", len(runner.groups), runner.groups)
	}
	if runner.groups[0].Name != "core-architecture" || runner.groups[0].MemberCount != 2 {
		t.Fatalf("expected group 0 'core-architecture' with 2 members, got: %+v", runner.groups[0])
	}
	if len(runner.groups[0].MemberWorkspaceRefs) != 2 ||
		runner.groups[0].MemberWorkspaceRefs[0] != "workspace:1000000001" ||
		runner.groups[0].MemberWorkspaceRefs[1] != "workspace:1000000002" {
		t.Fatalf("unexpected core-architecture member refs: %+v", runner.groups[0].MemberWorkspaceRefs)
	}
	if runner.groups[1].Name != "getting-started" || runner.groups[1].MemberCount != 1 ||
		len(runner.groups[1].MemberWorkspaceRefs) != 1 || runner.groups[1].MemberWorkspaceRefs[0] != "workspace:1000000003" {
		t.Fatalf("expected group 1 'getting-started' with 1 member [workspace:1000000003], got: %+v", runner.groups[1])
	}

	joinedCalls := strings.Join(runner.calls, "\n")
	if !strings.Contains(joinedCalls, "cmux workspace-group add --group workspace_group:1000000000 --workspace workspace:1000000002") {
		t.Errorf("expected session 2 to add workspace:1000000002 to group ref workspace_group:1000000000, got:\n%s", joinedCalls)
	}

	ledger := mux.LoadLedger(tempDir)
	coreEntry := ledger.Groups["core-architecture"]
	if coreEntry == nil || len(coreEntry.WorkspaceIDs) != 2 ||
		coreEntry.WorkspaceIDs[0] != "workspace:1000000001" || coreEntry.WorkspaceIDs[1] != "workspace:1000000002" {
		t.Fatalf("unexpected ledger entry for core-architecture: %+v", coreEntry)
	}
	startEntry := ledger.Groups["getting-started"]
	if startEntry == nil || len(startEntry.WorkspaceIDs) != 1 || startEntry.WorkspaceIDs[0] != "workspace:1000000003" {
		t.Fatalf("unexpected ledger entry for getting-started: %+v", startEntry)
	}
}



