package hub

import (
	"fmt"
	"strings"

	"github.com/adityats2020/watcher/internal/mux"
)

// JumpToSession focuses the target session in whichever multiplexer (wmux, cmux, herdr, tmux),
// IDE (VS Code, Cursor, Antigravity), or OS terminal window it is running in.
func JumpToSession(sess ActiveSession, runner mux.CommandRunner) (bool, string) {
	if runner == nil {
		runner = mux.DefaultRunner
	}

	// 1. If session lives in a supported terminal multiplexer, focus its exact workspace/tab/pane first.
	if sess.MuxKind != "" {
		topicGroup := sess.TopicID
		if ok, msg := mux.FocusSession(
			mux.Kind(sess.MuxKind),
			sess.MuxWorkspaceID,
			sess.MuxTabID,
			sess.MuxPaneID,
			topicGroup,
			runner,
		); ok {
			// Best-effort OS window foreground bring-to-front for multiplexers hosted inside an OS terminal
			if sess.HostAppPID > 0 || sess.EffectivePID() > 0 {
				_, _ = focusOSWindowForSession(sess)
			}
			return true, fmt.Sprintf("%s (%s)", msg, sess.DisplayName())
		}
	}

	// 2. Fall back to OS-level window focusing by walking the process ancestor chain / host app PID.
	if ok, msg := focusOSWindowForSession(sess); ok {
		return true, fmt.Sprintf("%s (%s)", msg, sess.DisplayName())
	}

	if sess.EffectivePID() > 0 {
		return false, fmt.Sprintf("Could not locate window for %s (PID %d) — switch to %s manually",
			sess.DisplayName(), sess.EffectivePID(), fallbackWindowName(sess))
	}
	return false, fmt.Sprintf("No live window target recorded for %s", sess.DisplayName())
}

func fallbackWindowName(sess ActiveSession) string {
	if sess.WindowHint != "" {
		return sess.WindowHint
	}
	if sess.TermProgram != "" {
		return sess.TermProgram
	}
	if sess.MuxKind != "" {
		return sess.MuxKind
	}
	return "its terminal window"
}

// BuildWindowHint produces a concise human-readable label for where a session lives.
func BuildWindowHint(sess ActiveSession) string {
	switch strings.ToLower(sess.MuxKind) {
	case "wmux":
		if sess.TopicID != "" {
			return "wmux · " + sess.TopicID
		}
		return "wmux"
	case "cmux":
		if sess.TopicID != "" {
			return "cmux · " + sess.TopicID
		}
		return "cmux"
	case "herdr":
		if sess.TopicID != "" {
			return "herdr · " + sess.TopicID
		}
		return "herdr"
	case "tmux":
		if sess.MuxPaneID != "" {
			return "tmux · " + sess.MuxPaneID
		}
		return "tmux"
	}
	if sess.TermProgram != "" {
		return sess.TermProgram
	}
	if sess.WTSession != "" {
		return "Windows Terminal"
	}
	return "terminal"
}
