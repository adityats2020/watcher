//go:build !windows

package hub

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

func focusOSWindowForSession(sess ActiveSession) (bool, string) {
	pid := sess.HostAppPID
	if pid <= 0 {
		pid = sess.EffectivePID()
	}

	if runtime.GOOS == "darwin" {
		if pid > 0 {
			snap := SnapshotProcesses()
			for _, anc := range snap.AncestorChain(pid) {
				script := fmt.Sprintf(`tell application "System Events" to set frontmost of first process whose unix id is %d to true`, anc.PID)
				if err := exec.Command("osascript", "-e", script).Run(); err == nil {
					label := anc.Name
					if sess.TermProgram != "" {
						label = sess.TermProgram
					}
					return true, fmt.Sprintf("Focused %s", label)
				}
			}
		}
		if app := macOSAppName(sess.TermProgram); app != "" {
			if err := exec.Command("osascript", "-e", fmt.Sprintf(`tell application "%s" to activate`, app)).Run(); err == nil {
				return true, fmt.Sprintf("Focused %s", app)
			}
		}
		return false, ""
	}

	// Linux (X11 / EWMH via xdotool or wmctrl)
	if pid > 0 {
		snap := SnapshotProcesses()
		if xdo, err := exec.LookPath("xdotool"); err == nil {
			for _, anc := range snap.AncestorChain(pid) {
				out, err := exec.Command(xdo, "search", "--pid", strconv.Itoa(anc.PID)).Output()
				if err == nil {
					for _, wid := range strings.Fields(string(out)) {
						if exec.Command(xdo, "windowactivate", wid).Run() == nil {
							return true, fmt.Sprintf("Focused %s", anc.Name)
						}
					}
				}
			}
		}
	}
	if wmctrl, err := exec.LookPath("wmctrl"); err == nil {
		for _, hint := range []string{sess.TopicID, lastPathSegment(sess.Cwd), sess.TermProgram} {
			if hint != "" && exec.Command(wmctrl, "-a", hint).Run() == nil {
				return true, fmt.Sprintf("Focused window '%s'", hint)
			}
		}
	}
	return false, ""
}

func macOSAppName(termProg string) string {
	switch strings.ToLower(strings.TrimSpace(termProg)) {
	case "iterm.app", "iterm2":
		return "iTerm"
	case "apple_terminal", "terminal":
		return "Terminal"
	case "vscode", "vs code":
		return "Visual Studio Code"
	case "cursor":
		return "Cursor"
	case "wezterm":
		return "WezTerm"
	case "ghostty":
		return "Ghostty"
	case "cmux":
		return "cmux"
	case "alacritty":
		return "Alacritty"
	}
	return ""
}
