package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/adityats2020/watcher/internal/hub"
	"github.com/adityats2020/watcher/internal/steering"
	"github.com/adityats2020/watcher/internal/ui"
)

func cmdHub() {
	fs := flag.NewFlagSet("hub", flag.ExitOnError)
	once := fs.Bool("once", false, "Print active sessions sorted by priority once and exit")
	jsonOut := fs.Bool("json", false, "Output active sessions as JSON and exit")
	_ = fs.Parse(os.Args[2:])

	root := getRoot()

	if *jsonOut || *once {
		sessions := hub.CollectActiveSessions(root, hub.CollectOptions{
			IncludeGlobalHomeStates: true,
		})
		if *jsonOut {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(sessions)
			return
		}
		printHubSnapshot(sessions)
		return
	}

	runHubTUIAt(root)
}

func runHubTUIAt(root string) {
	_ = steering.InitWatcherWorkspace(root)

	m, err := ui.NewHubModel(root)
	if err != nil {
		fmt.Printf("Error initializing Session Hub: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Printf("Error running watcher hub: %v\n", err)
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

func printHubSnapshot(sessions []hub.ActiveSession) {
	if len(sessions) == 0 {
		fmt.Println("No active AI sessions detected.")
		return
	}

	fmt.Printf("Watcher Active Sessions Hub (%d active)\n", len(sessions))
	fmt.Println(strings.Repeat("─", 96))

	groups := hub.GroupSessionsByStateAndTopic(sessions)
	idx := 1
	for gIdx, sg := range groups {
		if gIdx > 0 {
			fmt.Println()
		}
		stateCount := 0
		for _, tg := range sg.Topics {
			stateCount += len(tg.Sessions)
		}
		fmt.Printf("%s %s (%d)\n", sg.State.Icon(), strings.ToUpper(sg.State.LongLabel()), stateCount)
		for _, tg := range sg.Topics {
			glyph := "📁"
			if tg.TopicID == "" {
				glyph = "💬"
			}
			fmt.Printf("  %s %s (%d)\n", glyph, tg.Label, len(tg.Sessions))
			for _, s := range tg.Sessions {
				pidStr := ""
				if s.EffectivePID() > 0 {
					pidStr = fmt.Sprintf("PID %d", s.EffectivePID())
				}
				win := s.WindowHint
				if win == "" {
					win = "terminal"
				}
				fmt.Printf("    %d. [%s]  %-24s  %-18s  %s\n",
					idx,
					s.State.Label(),
					s.DisplayName(),
					win,
					pidStr,
				)
				fmt.Printf("       ↳ %s\n", s.Detail)
				if len(s.ChildProcs) > 0 {
					for _, cp := range s.ChildProcs {
						fmt.Printf("         ⚙ child PID %d: %s\n", cp.PID, cp.Summary())
					}
				}
				idx++
			}
		}
	}
}
