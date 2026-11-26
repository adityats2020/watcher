package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/adityats2020/watcher/internal/checkpoint"
	"github.com/adityats2020/watcher/internal/mux"
	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/steering"
	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui"
	"github.com/adityats2020/watcher/internal/ui/theme"
)

// Version is overridden at release build time via -ldflags "-X main.Version=vX.Y.Z".
var Version = "v0.1.0"

func main() {
	if len(os.Args) < 2 {
		// Launch interactive TUI Cockpit
		runTUI()
		return
	}

	switch os.Args[1] {
	case "init":
		cmdInit()
	case "current":
		cmdCurrent()
	case "switch":
		cmdSwitch()
	case "topic":
		cmdTopic()
	case "checkpoint":
		cmdCheckpoint()
	case "status":
		cmdStatus()
	case "statusline":
		cmdStatusline()
	case "install":
		cmdInstall()
	case "launch", "run":
		cmdLaunch()
	case "resume":
		cmdResume()
	case "version", "--version", "-v", "-V":
		fmt.Printf("watcher %s\n", Version)
	case "help", "--help", "-h":
		printHelp()
	default:
		if strings.HasPrefix(os.Args[1], "-") {
			fmt.Printf("Unknown flag: %s\nRun 'watcher --help' for available commands.\n", os.Args[1])
			os.Exit(1)
		}
		fmt.Printf("Unknown command: %s\nRun 'watcher help' for available commands.\n", os.Args[1])
		os.Exit(1)
	}
}

func getRoot() string {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Printf("Error getting working directory: %v\n", err)
		os.Exit(1)
	}

	root, err := topic.FindWatcherRoot(cwd)
	if err != nil {
		return cwd
	}
	return root
}

func runTUI() {
	root := getRoot()
	_ = steering.InitWatcherWorkspace(root)

	m, err := ui.NewModel(root)
	if err != nil {
		fmt.Printf("Error initializing TUI: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Printf("Error running watcher: %v\n", err)
		os.Exit(1)
	}

	if tuiModel, ok := finalModel.(ui.Model); ok && tuiModel.PendingLaunch != nil {
		pl := tuiModel.PendingLaunch
		trigger := "tui-launch"
		if pl.IsResume {
			trigger = "tui-resume"
		}
		launchAgentInTerminal(root, pl.Topic, pl.Agent.Command, trigger, pl.Agent.Args...)
	}
}

func cmdInit() {
	cwd, _ := os.Getwd()
	if err := steering.InitWatcherWorkspace(cwd); err != nil {
		fmt.Printf("Error initializing workspace: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Initialized Watcher workspace in %s\n", cwd)
	fmt.Println("  - Created .watcher/ structure")
	fmt.Println("  - Scaffolding AGENTS.md, CLAUDE.md, and .gemini/rules/watcher.md")
}

func cmdCurrent() {
	root := getRoot()
	t, err := steering.GetActiveTopic(root)
	if err != nil {
		fmt.Println("No active topic")
		os.Exit(1)
	}

	if len(os.Args) > 2 && os.Args[2] == "--path" {
		fmt.Println(t.FilePath)
	} else {
		fmt.Println(t.ID)
	}
}

func cmdSwitch() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: watcher switch <topic-id>")
		os.Exit(1)
	}
	targetID := os.Args[2]
	root := getRoot()

	topics, err := topic.ListTopics(root)
	if err != nil {
		fmt.Printf("Error listing topics: %v\n", err)
		os.Exit(1)
	}

	var target *topic.Topic
	for _, top := range topics {
		if top.ID == targetID {
			target = top
			break
		}
		for _, sub := range top.Subtopics {
			if sub.ID == targetID {
				target = sub
				break
			}
		}
	}

	if target == nil {
		fmt.Printf("Topic '%s' not found.\n", targetID)
		os.Exit(1)
	}

	if err := steering.SetActiveTopic(root, target); err != nil {
		fmt.Printf("Error setting active topic: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Switched active topic to: %s (%s)\n", target.ID, target.DisplayTitle())
}

func cmdTopic() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: watcher topic new <name> [--title \"Title\"] [--parent <id>]")
		return
	}

	sub := os.Args[2]
	switch sub {
	case "new":
		fs := flag.NewFlagSet("topic new", flag.ExitOnError)
		title := fs.String("title", "", "Topic title (defaults to topic name)")
		parent := fs.String("parent", "", "Parent topic ID for subtopics")
		tagsStr := fs.String("tags", "", "Comma-separated tags")

		args := os.Args[3:]
		var flagArgs []string
		var positional []string
		for i := 0; i < len(args); i++ {
			arg := args[i]
			if strings.HasPrefix(arg, "-") {
				flagArgs = append(flagArgs, arg)
				if !strings.Contains(arg, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					flagArgs = append(flagArgs, args[i+1])
					i++
				}
			} else {
				positional = append(positional, arg)
			}
		}

		_ = fs.Parse(flagArgs)
		if len(positional) < 1 {
			fmt.Println("Usage: watcher topic new <name> [--title \"Title\"] [--parent <id>]")
			os.Exit(1)
		}
		name := positional[0]
		titleStr := *title
		if titleStr == "" {
			titleStr = name
		}

		var tags []string
		if *tagsStr != "" {
			for _, tag := range strings.Split(*tagsStr, ",") {
				tags = append(tags, strings.TrimSpace(tag))
			}
		}

		root := getRoot()
		top, err := topic.CreateTopic(root, name, titleStr, tags, *parent)
		if err != nil {
			fmt.Printf("Error creating topic: %v\n", err)
			os.Exit(1)
		}

		_ = steering.SetActiveTopic(root, top)
		fmt.Printf("Created topic '%s' at %s\n", top.ID, top.FilePath)
		fmt.Printf("Active topic set to '%s'\n", top.ID)
	}
}

func cmdCheckpoint() {
	fs := flag.NewFlagSet("checkpoint", flag.ExitOnError)
	msg := fs.String("m", "", "Checkpoint summary message")
	completed := fs.String("completed", "", "Comma-separated completed tasks")
	agent := fs.String("agent", "cli", "Agent name")

	_ = fs.Parse(os.Args[2:])

	root := getRoot()
	t, err := steering.GetActiveTopic(root)
	if err != nil {
		fmt.Println("Error: No active topic selected to checkpoint.")
		os.Exit(1)
	}

	mut := checkpoint.NewMutator()
	if *completed != "" {
		tasks := strings.Split(*completed, ",")
		mut.CompleteTasks(t, tasks)
	}

	chkID, err := mut.AppendCheckpoint(t, *agent, *msg)
	if err != nil {
		fmt.Printf("Error appending checkpoint: %v\n", err)
		os.Exit(1)
	}

	if os.Getenv("WATCHER_TOPIC_PATH") == "" {
		_ = steering.SetActiveTopic(root, t)
	}

	// Sync latest session turns and recent messages from transcript
	_ = session.SyncLatestSessionFromTranscript(root, t.ID, *agent, "")

	fmt.Printf("Checkpointed '%s' to %s: %s\n", t.ID, chkID, *msg)
}

func cmdStatus() {
	root := getRoot()
	theme.LoadThemePreference(root)
	fmt.Println(theme.RenderBannerLogo())
	fmt.Println()
	t, err := steering.GetActiveTopic(root)
	if err != nil {
		fmt.Println("No active topic")
		return
	}

	stateLabel := string(t.Status)
	if t.Status == topic.StatusActive {
		stateLabel = "open"
	}
	liveCount := session.LiveSessionCounts(root)[t.ID]

	fmt.Printf("Selected Topic: %s (%s)\n", t.ID, t.DisplayTitle())
	fmt.Printf("Topic State:    %s\n", stateLabel)
	fmt.Printf("Live Sessions:  %d running\n", liveCount)
	fmt.Printf("Checkpoints:    %d\n", len(t.Checkpoints))
	fmt.Printf("File:           %s\n", t.FilePath)
}

type statuslineTelemetry struct {
	Cwd            string `json:"cwd"`
	ConversationID string `json:"conversation_id"`
	SessionID      string `json:"session_id"`
	TranscriptPath string `json:"transcript_path"`
	Workspace      struct {
		CurrentDir string `json:"current_dir"`
		ProjectDir string `json:"project_dir"`
	} `json:"workspace"`
	ContextWindow struct {
		UsedPercentage float64 `json:"used_percentage"`
	} `json:"context_window"`
}

func cmdStatusline() {
	compact := len(os.Args) > 2 && os.Args[2] == "--compact"

	var telemetry statuslineTelemetry
	isPiped := false
	if stat, err := os.Stdin.Stat(); err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
		isPiped = true
		data, err := io.ReadAll(io.LimitReader(os.Stdin, 65536))
		if err == nil && len(data) > 0 {
			_ = json.Unmarshal(data, &telemetry)
		}
	}

	// Determine target directory from telemetry payload or current working directory
	searchDir := ""
	if telemetry.Workspace.ProjectDir != "" {
		searchDir = telemetry.Workspace.ProjectDir
	} else if telemetry.Workspace.CurrentDir != "" {
		searchDir = telemetry.Workspace.CurrentDir
	} else if telemetry.Cwd != "" {
		searchDir = telemetry.Cwd
	} else {
		searchDir, _ = os.Getwd()
	}

	root, rootErr := topic.FindWatcherRoot(searchDir)
	if rootErr != nil && os.Getenv("WATCHER_TOPIC_PATH") == "" {
		// Not in a Watcher workspace: keep agy/claude statusbar completely clean when piped
		if !isPiped {
			fmt.Print("[watcher: none]")
		}
		return
	}
	if root == "" {
		root = searchDir
	}

	t, err := steering.GetActiveTopic(root)
	if err != nil || t == nil {
		if !isPiped {
			fmt.Print("[watcher: none]")
		}
		return
	}

	// If agy or claude supplied transcript_path in telemetry, sync it to sessions.jsonl
	if telemetry.TranscriptPath != "" {
		_ = session.SyncLatestSessionFromTranscript(root, t.ID, "", telemetry.TranscriptPath)
	}

	chkCount := len(t.Checkpoints)
	if compact {
		fmt.Printf("[%s | ⚡ %d]", t.ID, chkCount)
		return
	}

	// Rich ANSI statusline for agy CLI, Claude Code, and terminal status bars
	const (
		ansiReset  = "\x1b[0m"
		ansiBold   = "\x1b[1m"
		ansiViolet = "\x1b[38;2;139;92;246m"
		ansiCyan   = "\x1b[38;2;6;182;212m"
		ansiMint   = "\x1b[38;2;16;185;129m"
		ansiAmber  = "\x1b[38;2;245;158;11m"
		ansiRed    = "\x1b[38;2;239;68;68m"
		ansiMuted  = "\x1b[38;2;148;163;184m"
	)

	topicLabel := t.ID
	if t.ParentTopic != "" {
		topicLabel = t.ParentTopic + "/" + t.ID
	}

	hint := fmt.Sprintf("%s💡 Say %s\"checkpoint\"%s%s to save progress • %s\"subtopic <name>\"%s%s to branch%s",
		ansiMuted, ansiCyan, ansiReset, ansiMuted, ansiCyan, ansiReset, ansiMuted, ansiReset)

	if telemetry.ContextWindow.UsedPercentage >= 65 {
		hint = fmt.Sprintf("%s%s🔥 Ctx %.0f%% — type \"checkpoint\" then /clear to save tokens!%s",
			ansiBold, ansiRed, telemetry.ContextWindow.UsedPercentage, ansiReset)
	} else if telemetry.ContextWindow.UsedPercentage >= 40 {
		hint = fmt.Sprintf("%s⚠️ Ctx %.0f%% — say \"checkpoint\" at your next milestone%s",
			ansiAmber, telemetry.ContextWindow.UsedPercentage, ansiReset)
	}

	theme.LoadThemePreference(root)
	logoBadge := theme.RenderInlineLogo()

	fmt.Printf("%s %s│%s 📌 %s%s%s %s(%s)%s %s│%s %s⚡ %d chk%s %s│%s %s",
		logoBadge,
		ansiMuted, ansiReset,
		ansiBold, ansiCyan+topicLabel, ansiReset,
		ansiMuted, t.DisplayTitle(), ansiReset,
		ansiMuted, ansiReset,
		ansiMint, chkCount, ansiReset,
		ansiMuted, ansiReset,
		hint,
	)
}

func cmdInstall() {
	if len(os.Args) > 2 && os.Args[2] == "--global" {
		paths, err := steering.InstallGlobalRules()
		if err != nil {
			fmt.Printf("Error installing global rules: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Installed global Watcher steering rules:")
		for _, p := range paths {
			fmt.Printf("  ✓ %s\n", p)
		}
	} else {
		fmt.Println("Usage: watcher install --global")
	}
}

func cmdLaunch() {
	agent := "claude"
	spawnTab := false
	topicOverride := ""
	var extraArgs []string

	args := os.Args[2:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--tab" || arg == "--grouped-tab" || arg == "-g":
			spawnTab = true
		case arg == "--topic" && i+1 < len(args):
			topicOverride = args[i+1]
			i++
		case strings.HasPrefix(arg, "--topic="):
			topicOverride = strings.TrimPrefix(arg, "--topic=")
		case i == 0 && !strings.HasPrefix(arg, "-"):
			agent = arg
		default:
			extraArgs = append(extraArgs, arg)
		}
	}

	root := getRoot()
	var t *topic.Topic
	if topicOverride != "" {
		topics, _ := topic.ListTopics(root)
		for _, top := range topics {
			if top.ID == topicOverride {
				t = top
				break
			}
			for _, sub := range top.Subtopics {
				if sub.ID == topicOverride {
					t = sub
					break
				}
			}
		}
		if t == nil {
			fmt.Printf("Error: Topic '%s' not found.\n", topicOverride)
			os.Exit(1)
		}
	} else {
		var err error
		t, err = steering.GetActiveTopic(root)
		if err != nil || t == nil {
			fmt.Println("Error: No active topic selected. Run 'watcher switch <topic>' or create one first.")
			os.Exit(1)
		}
	}

	if spawnTab {
		kind, err := mux.SpawnGroupedTab(root, t, agent, nil, extraArgs...)
		if err != nil {
			fmt.Printf("Error spawning grouped tab: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Spawned '%s' inside %s sidebar group '%s' (topic: %s)\n", agent, kind, t.GroupID(), t.ID)
		return
	}

	launchAgentInTerminal(root, t, agent, "cli-launch", extraArgs...)
}

func cmdResume() {
	root := getRoot()
	t, err := steering.GetActiveTopic(root)
	if err != nil || t == nil {
		fmt.Println("Error: No active topic selected. Run 'watcher switch <topic>' first.")
		os.Exit(1)
	}

	records, _ := session.ListSessions(root, t.ID)
	var target *session.SessionRecord
	if len(os.Args) > 2 {
		wantID := os.Args[2]
		for i := range records {
			if records[i].SessionID == wantID || records[i].NativeConversationID() == wantID {
				target = &records[i]
				break
			}
		}
	} else if len(records) > 0 {
		target = &records[len(records)-1]
	}

	cmdName, args := session.BuildResumeCommandArgs(target)
	launchAgentInTerminal(root, t, cmdName, "cli-resume", args...)
}

func launchAgentInTerminal(root string, t *topic.Topic, agent string, trigger string, args ...string) {
	inGroupedTab := false
	var cleanArgs []string
	for _, a := range args {
		if a == "--in-grouped-tab" {
			inGroupedTab = true
			continue
		}
		cleanArgs = append(cleanArgs, a)
	}
	args = cleanArgs

	execPath, err := exec.LookPath(agent)
	if err != nil {
		fmt.Printf("Error: Command '%s' is not installed or not in PATH.\n", agent)
		switch agent {
		case "claude":
			fmt.Println("To install Claude Code, run: npm install -g @anthropic-ai/claude-code")
		case "gemini":
			fmt.Println("To install Gemini CLI, run: npm install -g @google/gemini-cli")
		case "codex":
			fmt.Println("To install OpenAI Codex CLI, run: npm install -g @openai/codex")
		case "copilot":
			fmt.Println("To install GitHub Copilot CLI, run: npm install -g @github/copilot")
		}
		os.Exit(1)
	}

	// If running in wmux or cmux and this session was initiated from another window/workspace
	// (or no sidebar workspace named after the topic group exists yet), automatically open the
	// session inside the topic's sidebar group so all sessions for a topic/subtopic stay grouped!
	if mux.ShouldRedirectToTopicGroup(root, t, nil, inGroupedTab) {
		if kind, spawnErr := mux.SpawnGroupedTab(root, t, agent, nil, args...); spawnErr == nil {
			theme.LoadThemePreference(root)
			logoBadge := theme.RenderInlineLogo()
			fmt.Printf("\n%s: Opened '%s' inside %s sidebar group '%s' (topic: %s)\n", logoBadge, agent, kind, t.GroupID(), t.ID)
			return
		}
	}

	// Snapshot topic before session
	mut := checkpoint.NewMutator()
	_, _ = mut.CreateSnapshot(root, t)

	isResume := strings.Contains(trigger, "resume")
	if !isResume {
		// Record new session in JSONL lineage ledger
		_ = session.RecordSession(root, t.ID, session.SessionRecord{
			SessionID: fmt.Sprintf("session-%d", time.Now().Unix()),
			TopicID:   t.ID,
			Agent:     agent,
			Trigger:   trigger,
			StartedAt: time.Now().UTC(),
		})
	}

	theme.LoadThemePreference(root)
	logoBadge := theme.RenderInlineLogo()

	// Group current tab under topic's sidebar group in cmux / wmux / tmux (subtopics group under parent topic)
	muxEntry, _ := mux.SyncCurrentTabToTopicGroup(root, t, agent, nil)

	// Set compact terminal window/tab title via OSC 0 escape sequence (no logo to save sidebar space in wmux/cmux)
	fmt.Printf("\x1b]0;%s\x07", t.SidebarTabTitle(agent))
	defer fmt.Print("\x1b]0;\x07")

	cmdDisplay := agent
	if len(args) > 0 {
		cmdDisplay = agent + " " + strings.Join(args, " ")
	}
	if isResume {
		fmt.Printf("\n%s: Resuming session in terminal (%s)...\n", logoBadge, cmdDisplay)
	} else {
		fmt.Printf("\n%s: Handing over terminal to %s...\n", logoBadge, cmdDisplay)
	}
	fmt.Printf("  Active Topic:  %s (%s)\n", t.ID, t.DisplayTitle())
	fmt.Printf("  Sidebar Group: %s", t.GroupID())
	if muxEntry != nil && muxEntry.MuxKind != mux.KindNone {
		fmt.Printf(" (%s sidebar • %d grouped session(s))", muxEntry.MuxKind, len(muxEntry.WorkspaceIDs))
	}
	fmt.Println()
	fmt.Printf("  Topic File:    %s\n", t.FilePath)
	fmt.Printf("  Steering:      AGENTS.md -> .watcher/active/topic.md\n")
	fmt.Printf("  Status Line:   Enabled (📌 %s │ ⚡ %d checkpoints)\n", t.ID, len(t.Checkpoints))
	fmt.Println(strings.Repeat("─", 64))

	cmd := exec.Command(execPath, args...)
	cmd.Dir = root
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("WATCHER_TOPIC_ID=%s", t.ID),
		fmt.Sprintf("WATCHER_TOPIC_PATH=%s", t.FilePath),
	)

	stopLive := session.StartLiveSession(root, t.ID, agent)
	defer stopLive()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	sigDone := make(chan struct{})
	go func() {
		select {
		case <-sigCh:
			stopLive()
		case <-sigDone:
		}
	}()

	runErr := cmd.Run()
	signal.Stop(sigCh)
	close(sigDone)
	stopLive()

	// Sync real conversation turns & messages from agent transcript after session exits
	_ = session.SyncLatestSessionFromTranscript(root, t.ID, agent, "")
	fmt.Println(strings.Repeat("─", 64))
	if runErr != nil {
		fmt.Printf("%s: %s session ended with: %v\n", logoBadge, agent, runErr)
	} else {
		fmt.Printf("%s: %s session completed cleanly. Knowledge base refreshed.\n", logoBadge, agent)
	}
	fmt.Printf("%s: Returned to shell.\n", logoBadge)
}

func printHelp() {
	fmt.Println(theme.RenderBannerLogo())
	fmt.Println(`
USAGE:
  watcher                    Launch interactive TUI Cockpit
  watcher init               Initialize .watcher and static AGENTS.md in current dir
  watcher current            Print active topic ID
  watcher switch <topic-id>  Switch active topic without dirtying Git
  watcher launch [agent]     Launch AI agent in terminal with active topic context (e.g. claude, agy, gemini)
  watcher resume [id]        Resume latest or specified past AI session
  watcher topic new <name>   Create a new topic or subtopic
  watcher checkpoint -m ".." Append a checkpoint to the active topic
  watcher status             Show current topic status
  watcher statusline         Print fast single-line status for tmux/cmux/agy/claude
  watcher install --global   Install steering rules into Claude, Antigravity, and Codex
  watcher version            Print watcher version`)
}
