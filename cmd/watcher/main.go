package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/adityats2020/watcher/internal/checkpoint"
	"github.com/adityats2020/watcher/internal/mux"
	"github.com/adityats2020/watcher/internal/policy"
	"github.com/adityats2020/watcher/internal/session"
	"github.com/adityats2020/watcher/internal/steering"
	wtelemetry "github.com/adityats2020/watcher/internal/telemetry"
	"github.com/adityats2020/watcher/internal/topic"
	"github.com/adityats2020/watcher/internal/ui"
	"github.com/adityats2020/watcher/internal/ui/theme"
)

// Version is overridden at release build time via -ldflags "-X main.Version=vX.Y.Z".
var Version = "v0.1.0"

// forceLocal switches Watcher from Global Hub (~/.watcher) to repo-local .watcher/.
var forceLocal bool

func main() {
	// Strip global --local / -l flag before subcommand dispatch
	filtered := make([]string, 0, len(os.Args))
	filtered = append(filtered, os.Args[0])
	for _, a := range os.Args[1:] {
		if a == "--local" || a == "-l" {
			forceLocal = true
			continue
		}
		filtered = append(filtered, a)
	}
	os.Args = filtered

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
	case "hub":
		cmdHub()
	case "statusline":
		cmdStatusline()
	case "stats":
		cmdStats()
	case "hook":
		cmdHook()
	case "install":
		cmdInstall()
	case "launch", "run":
		cmdLaunch()
	case "resume":
		cmdResume()
	case "demo", "try":
		cmdDemo()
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

	if forceLocal || os.Getenv("WATCHER_LOCAL") == "1" {
		if root, err := topic.FindWatcherRoot(cwd); err == nil {
			return root
		}
		return cwd
	}

	// Inside a Watcher-launched session, always resolve to the hub owning WATCHER_TOPIC_PATH.
	if tp := strings.TrimSpace(os.Getenv("WATCHER_TOPIC_PATH")); tp != "" {
		if root, err := topic.FindWatcherRoot(filepath.Dir(tp)); err == nil {
			return root
		}
	}

	// Global-First Hub: prefer ~/.watcher so topics are accessible from any directory.
	if home, herr := os.UserHomeDir(); herr == nil && home != "" {
		if info, serr := os.Stat(filepath.Join(home, ".watcher")); serr == nil && info.IsDir() {
			return home
		}
	}

	// Fallback to local repo .watcher if present (e.g., isolated repos or CI).
	if root, err := topic.FindWatcherRoot(cwd); err == nil {
		return root
	}

	if home, herr := os.UserHomeDir(); herr == nil && home != "" {
		return home
	}
	return cwd
}

func runTUI() {
	runTUIAt(getRoot())
}

func runTUIAt(root string) {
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
		resumeSessionID := ""
		if pl.IsResume {
			trigger = "tui-resume"
			if pl.SessionRec != nil {
				resumeSessionID = pl.SessionRec.SessionID
			}
		}
		launchAgentInTerminal(root, pl.Topic, pl.Agent.Command, trigger, resumeSessionID, pl.Agent.Args...)
	}
}

func cmdDemo() {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	keep := fs.Bool("keep", false, "Keep the temporary demo directory after exiting")
	noTUI := fs.Bool("no-tui", false, "Initialize the demo workspace and print its path without launching the TUI")
	_ = fs.Parse(os.Args[2:])

	demoDir, err := os.MkdirTemp("", "watcher-demo-*")
	if err != nil {
		fmt.Printf("Error creating demo workspace: %v\n", err)
		os.Exit(1)
	}

	// Best-effort git init so zero-diff checks and `git status` work inside the playground
	gitInit := exec.Command("git", "init", "-q")
	gitInit.Dir = demoDir
	_ = gitInit.Run()

	if err := steering.InitWatcherWorkspace(demoDir); err != nil {
		fmt.Printf("Error initializing demo workspace: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Created isolated demo workspace: %s\n", demoDir)
	fmt.Println("Zero changes were made to your existing repositories or global ~/.claude / ~/.gemini / ~/.codex configs.")

	if *noTUI {
		fmt.Println("\nTry it out:")
		fmt.Printf("  cd %s\n", demoDir)
		fmt.Println("  watcher                  # Open interactive TUI")
		fmt.Println("  watcher status           # Inspect selected topic")
		fmt.Println("  watcher switch core-architecture")
		return
	}

	if !*keep {
		defer func() {
			if live := session.LiveSessionCounts(demoDir); len(live) > 0 {
				fmt.Printf("Demo workspace preserved while %d live session(s) remain running: %s\n", len(live), demoDir)
				return
			}
			_ = filepath.Walk(filepath.Join(demoDir, ".git"), func(p string, info os.FileInfo, err error) error {
				if err == nil && info != nil {
					_ = os.Chmod(p, 0700)
				}
				return nil
			})
			_ = os.RemoveAll(demoDir)
			fmt.Printf("Cleaned up temporary demo workspace: %s\n", demoDir)
		}()
	} else {
		fmt.Printf("Demo workspace preserved (--keep): %s\n", demoDir)
	}

	if err := os.Chdir(demoDir); err != nil {
		fmt.Printf("Error entering demo workspace: %v\n", err)
		os.Exit(1)
	}
	runTUIAt(demoDir)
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
		fmt.Println("No topic selected")
		os.Exit(1)
	}

	if len(os.Args) > 2 && os.Args[2] == "--path" {
		fmt.Println(t.FilePath)
	} else {
		fmt.Println(t.ID)
	}
}

func cmdSwitch() {
	var targetID, checkpointMsg, completedStr, sessionFlag string
	agentName := "cli"
	globalSwitch := false
	clearNone := false

	args := os.Args[2:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--global" || arg == "-g":
			globalSwitch = true
		case arg == "--none":
			clearNone = true
		case arg == "--session" && i+1 < len(args):
			sessionFlag = args[i+1]
			i++
		case strings.HasPrefix(arg, "--session="):
			sessionFlag = strings.TrimPrefix(arg, "--session=")
		case (arg == "-m" || arg == "--checkpoint") && i+1 < len(args):
			checkpointMsg = args[i+1]
			i++
		case strings.HasPrefix(arg, "-m="):
			checkpointMsg = strings.TrimPrefix(arg, "-m=")
		case strings.HasPrefix(arg, "--checkpoint="):
			checkpointMsg = strings.TrimPrefix(arg, "--checkpoint=")
		case arg == "--completed" && i+1 < len(args):
			completedStr = args[i+1]
			i++
		case strings.HasPrefix(arg, "--completed="):
			completedStr = strings.TrimPrefix(arg, "--completed=")
		case arg == "--agent" && i+1 < len(args):
			agentName = args[i+1]
			i++
		case strings.HasPrefix(arg, "--agent="):
			agentName = strings.TrimPrefix(arg, "--agent=")
		case !strings.HasPrefix(arg, "-") && targetID == "":
			targetID = arg
		}
	}

	if clearNone {
		root := getRoot()
		if err := steering.ClearActiveTopic(root); err != nil {
			fmt.Printf("Error clearing active topic: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Cleared workspace active topic (.watcher/active). Plain sessions are now untagged.")
		return
	}

	if targetID == "" {
		fmt.Println("Usage: watcher switch [--session <id> | --global | --none] [-m \"checkpoint summary\"] [--completed \"task\"] <topic-id>")
		os.Exit(1)
	}
	root := getRoot()

	watcherSessID := sessionFlag
	if watcherSessID == "" {
		watcherSessID = os.Getenv("WATCHER_SESSION_ID")
	}
	if watcherSessID == "" && !globalSwitch {
		fmt.Printf("Error: No active Watcher session ($WATCHER_SESSION_ID).\n")
		fmt.Printf("Pass --session <id>, --global (to set workspace-wide .watcher/active), or launch via 'watcher launch --topic %s <agent>'.\n", targetID)
		os.Exit(1)
	}

	target, err := topic.FindTopicByID(root, targetID)
	if err != nil || target == nil {
		fmt.Printf("Topic '%s' not found.\n", targetID)
		os.Exit(1)
	}

	if strings.TrimSpace(checkpointMsg) != "" {
		if prev, prevErr := steering.GetActiveTopic(root); prevErr == nil && prev != nil {
			mut := checkpoint.NewMutator()
			if completedStr != "" {
				mut.CompleteTasks(prev, strings.Split(completedStr, ","))
			}
			if chkID, chkErr := mut.AppendCheckpoint(prev, agentName, checkpointMsg); chkErr != nil {
				fmt.Printf("Warning: could not checkpoint '%s': %v\n", prev.ID, chkErr)
			} else {
				_ = session.SyncSessionFromTranscript(session.SyncOptions{
					RootDir:          root,
					TopicID:          prev.ID,
					Agent:            agentName,
					WatcherSessionID: watcherSessID,
					AllowHeuristic:   true,
				})
				fmt.Printf("Checkpointed '%s' to %s: %s\n", prev.ID, chkID, checkpointMsg)
			}
		}
	}

	if watcherSessID != "" && !globalSwitch {
		switchedBinding, err := session.SwitchSessionBinding(root, watcherSessID, target.ID, target.FilePath)
		if err != nil {
			fmt.Printf("Error switching session topic: %v\n", err)
			os.Exit(1)
		}
		tabAgent := agentName
		if (tabAgent == "" || tabAgent == "cli") && switchedBinding != nil && switchedBinding.Agent != "" {
			tabAgent = switchedBinding.Agent
		}
		if switchedBinding != nil {
			if switchedBinding.PrevTranscriptPath != "" {
				_ = session.SyncSessionFromTranscript(session.SyncOptions{
					RootDir:           root,
					TopicID:           target.ID,
					Agent:             tabAgent,
					TranscriptPath:    switchedBinding.PrevTranscriptPath,
					WatcherSessionID:  watcherSessID,
					AllowSharedSwitch: true,
				})
			} else {
				_ = session.RecordSession(root, target.ID, session.SessionRecord{
					SessionID: switchedBinding.SessionID,
					ParentID:  switchedBinding.ParentSessionID,
					TopicID:   target.ID,
					Agent:     tabAgent,
					Trigger:   "switch",
					StartedAt: time.Now().UTC(),
				})
			}
		}
		_, _, muxMsg := mux.MoveCurrentTabToTopicGroup(root, target, tabAgent, nil)
		fmt.Printf("Switched THIS session (%s) to topic: %s (%s)\n", watcherSessID, target.ID, target.DisplayTitle())
		fmt.Printf("  Workspace:  %s\n", root)
		fmt.Printf("  Topic File: %s\n", target.FilePath)
		if muxMsg != "" {
			fmt.Printf("  Mux Group:  %s\n", muxMsg)
		}
		fmt.Printf("  Sessions:   Previous topic keeps its existing session history.\n")
		fmt.Printf("              Run /clear for a fresh transcript on '%s', or keep chatting here to also tag this session under '%s'.\n", target.ID, target.ID)
		if strings.TrimSpace(checkpointMsg) == "" {
			fmt.Println("  Tip:        Pass -m \"<summary>\" next time to checkpoint the previous topic before switching.")
		}
		return
	}

	if err := steering.SetActiveTopic(root, target); err != nil {
		fmt.Printf("Error setting selected topic: %v\n", err)
		os.Exit(1)
	}
	if watcherSessID != "" {
		_, _ = session.SwitchSessionBinding(root, watcherSessID, target.ID, target.FilePath)
	}

	fmt.Printf("Selected topic: %s (%s)\n", target.ID, target.DisplayTitle())
	fmt.Printf("  Workspace:  %s\n", root)
	fmt.Printf("  Topic File: %s\n", target.FilePath)
	if watcherSessID == "" && os.Getenv("WATCHER_TOPIC_PATH") != "" {
		fmt.Println("  Note: $WATCHER_TOPIC_PATH is pinned in this shell and continues to override .watcher/active here.")
	}
}

func isTopicNewBoolFlag(arg string) bool {
	trimmed := strings.TrimLeft(arg, "-")
	if idx := strings.IndexByte(trimmed, '='); idx != -1 {
		trimmed = trimmed[:idx]
	}
	return trimmed == "no-switch" || trimmed == "global" || trimmed == "help" || trimmed == "h"
}

func cmdTopic() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: watcher topic new <name> [--title \"Title\"] [--parent <id>] [--no-switch] [--global]")
		return
	}

	sub := os.Args[2]
	switch sub {
	case "new":
		fs := flag.NewFlagSet("topic new", flag.ExitOnError)
		title := fs.String("title", "", "Topic title (defaults to topic name)")
		parent := fs.String("parent", "", "Parent topic ID for subtopics")
		tagsStr := fs.String("tags", "", "Comma-separated tags")
		noSwitch := fs.Bool("no-switch", false, "Create topic without switching active topic")
		globalFlag := fs.Bool("global", false, "Update global .watcher/active even inside a running session")

		args := os.Args[3:]
		var flagArgs []string
		var positional []string
		for i := 0; i < len(args); i++ {
			arg := args[i]
			if strings.HasPrefix(arg, "-") {
				flagArgs = append(flagArgs, arg)
				if !strings.Contains(arg, "=") && !isTopicNewBoolFlag(arg) && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					flagArgs = append(flagArgs, args[i+1])
					i++
				}
			} else {
				positional = append(positional, arg)
			}
		}

		_ = fs.Parse(flagArgs)
		if len(positional) < 1 {
			fmt.Println("Usage: watcher topic new <name> [--title \"Title\"] [--parent <id>] [--no-switch] [--global]")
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

		fmt.Printf("Created topic '%s' at %s\n", top.ID, top.FilePath)
		fmt.Printf("Workspace: %s\n", root)
		if *noSwitch {
			return
		}
		if watcherSessID := os.Getenv("WATCHER_SESSION_ID"); watcherSessID != "" && !*globalFlag {
			_, _ = session.SwitchSessionBinding(root, watcherSessID, top.ID, top.FilePath)
			fmt.Printf("Session (%s) now targets '%s' (other sessions unchanged)\n", watcherSessID, top.ID)
			return
		}
		if *globalFlag {
			_ = steering.SetActiveTopic(root, top)
			if watcherSessID := os.Getenv("WATCHER_SESSION_ID"); watcherSessID != "" {
				_, _ = session.SwitchSessionBinding(root, watcherSessID, top.ID, top.FilePath)
			}
			fmt.Printf("Selected global topic: '%s'\n", top.ID)
			return
		}
		fmt.Printf("Use 'watcher launch --topic %s <agent>' or 'watcher switch --global %s' to activate it.\n", top.ID, top.ID)
	}
}

func cmdCheckpoint() {
	fs := flag.NewFlagSet("checkpoint", flag.ExitOnError)
	msg := fs.String("m", "", "Checkpoint summary message")
	completed := fs.String("completed", "", "Comma-separated completed tasks")
	agent := fs.String("agent", "cli", "Agent name")
	topicFlag := fs.String("topic", "", "Explicit topic ID to checkpoint")

	_ = fs.Parse(os.Args[2:])

	root := getRoot()
	var t *topic.Topic
	var err error
	if *topicFlag != "" {
		t, err = topic.FindTopicByID(root, *topicFlag)
		if err != nil || t == nil {
			fmt.Printf("Error: Topic '%s' not found.\n", *topicFlag)
			os.Exit(1)
		}
	} else {
		t, err = steering.GetActiveTopic(root)
		if err != nil || t == nil {
			fmt.Println("Error: No topic selected to checkpoint.")
			os.Exit(1)
		}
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

	// Sync matching session turns & messages from transcript without stealing other live sessions' transcripts
	_ = session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          root,
		TopicID:          t.ID,
		Agent:            *agent,
		WatcherSessionID: os.Getenv("WATCHER_SESSION_ID"),
		AllowHeuristic:   true,
	})

	fmt.Printf("Checkpointed '%s' to %s: %s\n", t.ID, chkID, *msg)
	fmt.Println("Next step (for AI): Tell the user progress is saved to topic.md—suggest running /clear now to continue fresh (~1.5k tokens) and avoid auto-compaction cost.")
}

func cmdStatus() {
	root := getRoot()
	theme.LoadThemePreference(root)
	fmt.Println(theme.RenderBannerLogo())
	fmt.Println()
	t, err := steering.GetActiveTopic(root)
	if err != nil {
		fmt.Printf("Workspace:      %s\n", root)
		fmt.Println("No topic selected")
		return
	}

	stateLabel := string(t.Status)
	if t.Status == topic.StatusActive {
		stateLabel = "open"
	}
	liveCount := session.LiveSessionCounts(root)[t.ID]

	fmt.Printf("Workspace:      %s\n", root)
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

func resolveTelemetryTranscriptPath(rootDir, conversationID, sessionID string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	claudeDir, claudeErr := session.GetClaudeProjectTranscriptsDir(rootDir)
	for _, id := range []string{strings.TrimSpace(conversationID), strings.TrimSpace(sessionID)} {
		if id == "" {
			continue
		}
		for _, agySub := range []string{"antigravity", "antigravity-cli"} {
			agyTranscript := filepath.Join(home, ".gemini", agySub, "brain", id, ".system_generated", "logs", "transcript.jsonl")
			if _, statErr := os.Stat(agyTranscript); statErr == nil {
				return agyTranscript
			}
		}
		if claudeErr == nil {
			claudeTranscript := filepath.Join(claudeDir, id+".jsonl")
			if _, statErr := os.Stat(claudeTranscript); statErr == nil {
				return claudeTranscript
			}
		}
	}
	return ""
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

	watcherSessID := os.Getenv("WATCHER_SESSION_ID")
	watcherTopicPath := os.Getenv("WATCHER_TOPIC_PATH")

	if telemetry.TranscriptPath == "" {
		telemetry.TranscriptPath = resolveTelemetryTranscriptPath(root, telemetry.ConversationID, telemetry.SessionID)
	}

	var t *topic.Topic
	switchedPendingClear := false

	if watcherSessID != "" || watcherTopicPath != "" {
		t, _ = steering.GetActiveTopic(root)
		if t != nil && telemetry.TranscriptPath != "" {
			alreadyInTopic := session.TopicOwnsTranscript(root, t.ID, telemetry.TranscriptPath)
			ownerTopic, _ := session.FindTopicOwningTranscript(root, telemetry.TranscriptPath)
			allowShared := !alreadyInTopic && ownerTopic != "" && ownerTopic != t.ID &&
				session.ShouldAllowSharedSwitchTranscript(root, t.ID, watcherSessID, telemetry.TranscriptPath)
			if !alreadyInTopic && ownerTopic != "" && ownerTopic != t.ID && !allowShared {
				// Pinned/switched session still holds prior topic's transcript until /clear or new turns arrive.
				switchedPendingClear = true
			} else {
				_ = session.SyncSessionFromTranscript(session.SyncOptions{
					RootDir:           root,
					TopicID:           t.ID,
					TranscriptPath:    telemetry.TranscriptPath,
					WatcherSessionID:  watcherSessID,
					AllowHeuristic:    false,
					AllowSharedSwitch: allowShared,
				})
			}
		}
	} else {
		// Unpinned external session: stay sticky to the topic that owns telemetry.TranscriptPath
		// so another terminal running `watcher switch` does not hijack this session's transcript.
		if telemetry.TranscriptPath != "" {
			if ownerTopic, _ := session.FindTopicOwningTranscript(root, telemetry.TranscriptPath); ownerTopic != "" {
				t, _ = topic.FindTopicByID(root, ownerTopic)
			}
		}
		if t == nil {
			t, _ = steering.GetActiveTopic(root)
		}
		if t != nil && telemetry.TranscriptPath != "" {
			_ = session.SyncSessionFromTranscript(session.SyncOptions{
				RootDir:        root,
				TopicID:        t.ID,
				TranscriptPath: telemetry.TranscriptPath,
				AllowHeuristic: false,
			})
		}
	}

	if t == nil {
		if !isPiped {
			fmt.Print("[watcher: none]")
		}
		return
	}

	chkCount := len(t.Checkpoints)
	if compact {
		if switchedPendingClear {
			fmt.Printf("[%s (run /clear) | ⚡ %d]", t.ID, chkCount)
		} else {
			fmt.Printf("[%s | ⚡ %d]", t.ID, chkCount)
		}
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
	if switchedPendingClear {
		hint = fmt.Sprintf("%s🔄 Switched to %s — run /clear for a fresh transcript%s",
			ansiAmber, topicLabel, ansiReset)
	} else if telemetry.TranscriptPath != "" {
		if sm, err := wtelemetry.ParseTranscriptMetrics(telemetry.TranscriptPath, "", wtelemetry.LoadPricingTable(root)); err == nil && sm.TurnCount > 0 {
			rec := policy.Evaluate(sm, time.Now().UTC(), policy.EvalOptions{Preset: policy.PresetBalanced, Config: policy.LoadUserConfig(root)})
			if rec.Decision == policy.DecisionCheckpointAndReset {
				hint = fmt.Sprintf("%s❄️ %s — \"checkpoint\" + /clear saves ~%.0f%%%s",
					ansiAmber, rec.Profile, rec.EstimatedSavingsPct, ansiReset)
			} else if telemetry.ContextWindow.UsedPercentage < 40 {
				hint = fmt.Sprintf("%sctx:%s cache:%.0f%% • \"checkpoint\" at milestone%s",
					ansiMuted, formatTokensCompact(sm.LastContextTokens), sm.CacheHitRatio*100, ansiReset)
			}
		}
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
	hasGlobal := false
	dryRun := false
	uninstall := false
	for _, a := range os.Args[2:] {
		switch a {
		case "--global":
			hasGlobal = true
		case "--dry-run":
			dryRun = true
		case "--uninstall", "--revert":
			uninstall = true
		}
	}

	if !hasGlobal && !dryRun && !uninstall {
		fmt.Println("Usage: watcher install --global [--dry-run | --uninstall]")
		return
	}

	if dryRun {
		plan, err := steering.GlobalInstallPlan()
		if err != nil {
			fmt.Printf("Error building install plan: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Dry-run: 'watcher install --global' would modify:")
		for _, p := range plan {
			fmt.Printf("  • %s\n", p)
		}
		fmt.Println("Run 'watcher install --global --uninstall' at any time to revert.")
		return
	}

	if uninstall {
		reverted, err := steering.UninstallGlobalRules()
		if err != nil {
			fmt.Printf("Error reverting global rules: %v\n", err)
			os.Exit(1)
		}
		if len(reverted) == 0 {
			fmt.Println("No global Watcher rules found to revert.")
			return
		}
		fmt.Println("Reverted global Watcher steering rules:")
		for _, p := range reverted {
			fmt.Printf("  ✓ %s\n", p)
		}
		return
	}

	paths, err := steering.InstallGlobalRules()
	if err != nil {
		fmt.Printf("Error installing global rules: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Installed global Watcher steering rules:")
	for _, p := range paths {
		fmt.Printf("  ✓ %s\n", p)
	}
}

func cmdLaunch() {
	agent := "claude"
	agentSet := false
	spawnTab := false
	topicOverride := ""
	rootOverride := ""
	muxOverride := ""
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
		case arg == "--root" && i+1 < len(args):
			rootOverride = args[i+1]
			i++
		case strings.HasPrefix(arg, "--root="):
			rootOverride = strings.TrimPrefix(arg, "--root=")
		case arg == "--mux" && i+1 < len(args):
			muxOverride = args[i+1]
			i++
		case strings.HasPrefix(arg, "--mux="):
			muxOverride = strings.TrimPrefix(arg, "--mux=")
		case !agentSet && !strings.HasPrefix(arg, "-"):
			agent = arg
			agentSet = true
		default:
			extraArgs = append(extraArgs, arg)
		}
	}

	if muxOverride != "" {
		_ = os.Setenv("WATCHER_MUX", muxOverride)
	}

	var root string
	if rootOverride != "" {
		root = filepath.Clean(rootOverride)
		if err := os.Chdir(root); err != nil {
			fmt.Printf("Error changing to workspace '%s': %v\n", root, err)
			os.Exit(1)
		}
	} else {
		root = getRoot()
	}

	var t *topic.Topic
	if topicOverride != "" {
		var err error
		t, err = topic.FindTopicByID(root, topicOverride)
		if err != nil || t == nil {
			fmt.Printf("Error: Topic '%s' not found in workspace %s.\n", topicOverride, root)
			os.Exit(1)
		}
	} else {
		var err error
		t, err = steering.GetActiveTopic(root)
		if err != nil || t == nil {
			fmt.Println("Error: No topic specified. Pass --topic <id> (e.g. 'watcher launch --topic alpha copilot') or run 'watcher' to pick one in the TUI.")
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

	launchAgentInTerminal(root, t, agent, "cli-launch", "", extraArgs...)
}

func cmdResume() {
	root := getRoot()
	t, err := steering.GetActiveTopic(root)
	if err != nil || t == nil {
		fmt.Println("Error: No topic selected. Run 'watcher switch <topic>' first.")
		os.Exit(1)
	}

	forceResume := false
	wantID := ""
	for _, arg := range os.Args[2:] {
		if arg == "--force" || arg == "-f" {
			forceResume = true
		} else if !strings.HasPrefix(arg, "-") && wantID == "" {
			wantID = arg
		}
	}

	records, _ := session.ListSessions(root, t.ID)
	var target *session.SessionRecord
	if wantID != "" {
		for i := range records {
			if records[i].SessionID == wantID || records[i].NativeConversationID() == wantID {
				target = &records[i]
				break
			}
		}
	} else if len(records) > 0 {
		target = &records[len(records)-1]
	}

	if target != nil && !forceResume {
		if live := session.FindLiveSession(root, target.SessionID); live != nil {
			if live.MuxKind != "" {
				if ok, msg := mux.FocusSession(mux.Kind(live.MuxKind), live.MuxWorkspaceID, live.MuxTabID, live.MuxPaneID, t.GroupID(), nil); ok {
					fmt.Printf("%s (PID %d)\n", msg, live.PID)
					return
				}
			}
			fmt.Printf("Session '%s' is already running (PID %d). Switch to its terminal window (or pass --force to open another copy).\n", target.SessionID, live.PID)
			return
		}
	}

	resumeID := ""
	if target != nil {
		resumeID = target.SessionID
	}
	cmdName, args := session.BuildResumeCommandArgs(target)
	launchAgentInTerminal(root, t, cmdName, "cli-resume", resumeID, args...)
}

func withSessionEnv(base []string, topicID, topicPath, sessionID string) []string {
	out := make([]string, 0, len(base)+3)
	for _, entry := range base {
		if strings.HasPrefix(entry, "WATCHER_TOPIC_ID=") ||
			strings.HasPrefix(entry, "WATCHER_TOPIC_PATH=") ||
			strings.HasPrefix(entry, "WATCHER_SESSION_ID=") {
			continue
		}
		out = append(out, entry)
	}
	return append(out,
		fmt.Sprintf("WATCHER_TOPIC_ID=%s", topicID),
		fmt.Sprintf("WATCHER_TOPIC_PATH=%s", topicPath),
		fmt.Sprintf("WATCHER_SESSION_ID=%s", sessionID),
	)
}

func launchAgentInTerminal(root string, t *topic.Topic, agent string, trigger string, resumeSessionID string, args ...string) {
	inGroupedTab := false
	var cleanArgs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--in-grouped-tab":
			inGroupedTab = true
		case a == "--watcher-session-id" && i+1 < len(args):
			if resumeSessionID == "" {
				resumeSessionID = args[i+1]
			}
			i++
		case strings.HasPrefix(a, "--watcher-session-id="):
			if resumeSessionID == "" {
				resumeSessionID = strings.TrimPrefix(a, "--watcher-session-id=")
			}
		default:
			cleanArgs = append(cleanArgs, a)
		}
	}
	args = injectAgentPermissionArgs(agent, cleanArgs)

	execPath, err := exec.LookPath(agent)
	if err != nil {
		fmt.Printf("Error: Command '%s' is not installed or not in PATH.\n", agent)
		switch agent {
		case "claude":
			fmt.Println("To install Claude Code, run: npm install -g @anthropic-ai/claude-code")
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
		spawnArgs := append([]string{}, args...)
		if resumeSessionID != "" {
			spawnArgs = append(spawnArgs, "--watcher-session-id="+resumeSessionID)
		}
		if kind, spawnErr := mux.SpawnGroupedTab(root, t, agent, nil, spawnArgs...); spawnErr == nil {
			theme.LoadThemePreference(root)
			logoBadge := theme.RenderInlineLogo()
			fmt.Printf("\n%s: Opened '%s' inside %s sidebar group '%s' (topic: %s)\n", logoBadge, agent, kind, t.GroupID(), t.ID)
			return
		}
	}

	// Snapshot topic before session
	mut := checkpoint.NewMutator()
	_, _ = mut.CreateSnapshot(root, t)

	isResume := strings.Contains(trigger, "resume") || resumeSessionID != ""
	watcherSessionID := resumeSessionID
	if watcherSessionID == "" {
		watcherSessionID = session.NewSessionID()
	}

	if !isResume {
		// Record new session in JSONL lineage ledger with unique session ID and runtime environment
		muxKind := string(mux.Detect(nil))
		if muxKind == string(mux.KindNone) {
			muxKind = "terminal"
		}
		_ = session.RecordSession(root, t.ID, session.SessionRecord{
			SessionID: watcherSessionID,
			TopicID:   t.ID,
			Agent:     agent,
			MuxKind:   muxKind,
			Trigger:   trigger,
			StartedAt: time.Now().UTC(),
		})
	}

	_ = session.SaveSessionBinding(root, session.SessionBinding{
		RootSessionID: watcherSessionID,
		SessionID:     watcherSessionID,
		TopicID:       t.ID,
		TopicPath:     t.FilePath,
		Agent:         agent,
		PID:           os.Getpid(),
	})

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
	launchDir := root
	if cwd, cerr := os.Getwd(); cerr == nil && cwd != "" {
		launchDir = cwd
	}
	launchDir = t.ResolvedWorkspace(launchDir)

	fmt.Printf("  Topic Hub:     %s\n", root)
	if launchDir != root {
		fmt.Printf("  Launch Dir:    %s\n", launchDir)
	}
	fmt.Printf("  Topic:         %s (%s)\n", t.ID, t.DisplayTitle())
	fmt.Printf("  Sidebar Group: %s", t.GroupID())
	if muxEntry != nil && muxEntry.MuxKind != mux.KindNone {
		fmt.Printf(" (%s sidebar • %d grouped session(s))", muxEntry.MuxKind, len(muxEntry.WorkspaceIDs))
	}
	fmt.Println()
	fmt.Printf("  Topic File:    %s\n", t.FilePath)
	fmt.Printf("  Steering:      AGENTS.md -> .watcher/active/topic.md\n")
	fmt.Printf("  Status Line:   Enabled (📌 %s │ ⚡ %d checkpoints)\n", t.ID, len(t.Checkpoints))
	fmt.Println(strings.Repeat("─", 64))

	launchArgs := append([]string{}, args...)
	if launchDir != root {
		hubWatcherDir := filepath.Join(root, ".watcher")
		baseAgent := strings.ToLower(strings.TrimSuffix(filepath.Base(agent), filepath.Ext(agent)))
		if baseAgent == "claude" || baseAgent == "agy" || baseAgent == "codex" || baseAgent == "copilot" {
			hasAddDir := false
			for i := 0; i+1 < len(launchArgs); i++ {
				if launchArgs[i] == "--add-dir" && launchArgs[i+1] == hubWatcherDir {
					hasAddDir = true
					break
				}
			}
			if !hasAddDir {
				launchArgs = append([]string{"--add-dir", hubWatcherDir}, launchArgs...)
			}
		}
	}

	cmd := exec.Command(execPath, launchArgs...)
	cmd.Dir = launchDir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = withSessionEnv(os.Environ(), t.ID, t.FilePath, watcherSessionID)

	stopLive := session.StartLiveSessionWithID(root, t.ID, agent, watcherSessionID)
	var cleanupOnce sync.Once
	cleanupSession := func() {
		cleanupOnce.Do(func() {
			stopLive()
			_ = session.RemoveSessionBinding(root, watcherSessionID)
			_ = mux.ClearCurrentTabStatus(nil)
		})
	}
	defer cleanupSession()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	sigDone := make(chan struct{})
	go func() {
		select {
		case <-sigCh:
			cleanupSession()
		case <-sigDone:
		}
	}()

	runErr := cmd.Run()
	signal.Stop(sigCh)
	close(sigDone)
	stopLive()

	finalTopicID := t.ID
	if b, err := session.LoadSessionBinding(root, watcherSessionID); err == nil && b != nil && b.TopicID != "" {
		finalTopicID = b.TopicID
	}

	// Sync real conversation turns & messages from agent transcript after session exits
	_ = session.SyncSessionFromTranscript(session.SyncOptions{
		RootDir:          root,
		TopicID:          finalTopicID,
		Agent:            agent,
		WatcherSessionID: watcherSessionID,
		AllowHeuristic:   true,
	})
	cleanupSession()

	fmt.Println(strings.Repeat("─", 64))
	if runErr != nil {
		fmt.Printf("%s: %s session ended with: %v\n", logoBadge, agent, runErr)
	} else {
		fmt.Printf("%s: %s session completed cleanly. Knowledge base refreshed.\n", logoBadge, agent)
	}
	fmt.Printf("%s: Returned to shell.\n", logoBadge)
}

// injectAgentPermissionArgs pre-approves scoped `watcher` CLI commands for agents
// that support per-command tool-allow flags (e.g. GitHub Copilot CLI) so topic,
// checkpoint, and switch commands do not trigger confirmation prompts.
func injectAgentPermissionArgs(agent string, args []string) []string {
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(agent), filepath.Ext(agent)))
	if base != "copilot" {
		return args
	}
	for _, a := range args {
		if a == "--allow-all" || a == "--allow-all-tools" || a == "--yolo" || strings.Contains(a, "shell(watcher") {
			return args
		}
	}
	out := make([]string, 0, len(args)+2)
	out = append(out, args...)
	out = append(out, "--allow-tool", "shell(watcher:*)")
	return out
}

func printHelp() {
	fmt.Println(theme.RenderBannerLogo())
	fmt.Println(`
USAGE:
  watcher                            Launch interactive TUI Cockpit (Topics + Session Hub)
  watcher hub [--once | --json]      Open Active Sessions Hub (sorted by permission/question/working/idle)
  watcher demo [--keep] [--no-tui]   Test-drive Watcher in an isolated temp playground (zero setup changes)
  watcher init                       Initialize .watcher and static AGENTS.md in current dir
  watcher current                    Print selected topic ID
  watcher switch [--session <id> | --global | --none] [-m "summary"] <id>
                                     Switch topic for current/given session, set global .watcher/active, or clear (--none)
  watcher launch [--topic <id>] [--mux <name>] [agent]
                                     Launch AI agent in terminal with topic context (claude, agy, codex, copilot)
  watcher resume [--force] [id]      Focus running session or resume latest/specified past AI session
  watcher topic new <name>           Create a new topic or subtopic
  watcher checkpoint [--topic <id>]  Append a checkpoint to the selected or specified topic
  watcher status                     Show workspace and selected topic status
  watcher statusline                 Print fast single-line status for tmux/cmux/agy/claude
  watcher stats [--all] [--json]     Show token, cache hit, cost, and policy telemetry
  watcher hook <event>               Run lifecycle hook (pre-compact, session-end, pre-prompt)
  watcher install --global           Install steering rules into Claude, Antigravity, and Codex
  watcher version            Print watcher version`)
}
