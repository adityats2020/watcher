//go:build windows

package hub

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	procEnumWindows          = user32.NewProc("EnumWindows")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procGetWindowThreadPID   = user32.NewProc("GetWindowThreadProcessId")
	procGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
	procShowWindow           = user32.NewProc("ShowWindow")
	procIsIconic             = user32.NewProc("IsIconic")
	procBringWindowToTop     = user32.NewProc("BringWindowToTop")
	procSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	procAttachThreadInput    = user32.NewProc("AttachThreadInput")
	procKeybdEvent           = user32.NewProc("keybd_event")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
)

type winMatch struct {
	hwnd  uintptr
	pid   int
	title string
}

func enumVisibleWindows() []winMatch {
	var results []winMatch
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		var pid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == 0 {
			return 1
		}
		titleLen, _, _ := procGetWindowTextLengthW.Call(hwnd)
		title := ""
		if titleLen > 0 && titleLen < 512 {
			buf := make([]uint16, titleLen+1)
			procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), titleLen+1)
			title = syscall.UTF16ToString(buf)
		}
		results = append(results, winMatch{hwnd: hwnd, pid: int(pid), title: title})
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
	return results
}

func forceForegroundHWND(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	const swRestore = 9
	iconic, _, _ := procIsIconic.Call(hwnd)
	if iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	}

	fg, _, _ := procGetForegroundWindow.Call()
	var dummy uint32
	var fgThread uintptr
	if fg != 0 {
		fgThread, _, _ = procGetWindowThreadPID.Call(fg, uintptr(unsafe.Pointer(&dummy)))
	}
	targetThread, _, _ := procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&dummy)))

	attached := false
	if fgThread != 0 && targetThread != 0 && fgThread != targetThread {
		ret, _, _ := procAttachThreadInput.Call(fgThread, targetThread, 1)
		attached = ret != 0
	}
	// Tap Alt key (VK_MENU=0x12) to satisfy Windows foreground lock heuristic
	_, _, _ = procKeybdEvent.Call(0x12, 0, 0, 0)
	_, _, _ = procKeybdEvent.Call(0x12, 0, 2, 0)
	_, _, _ = procBringWindowToTop.Call(hwnd)
	ok, _, _ := procSetForegroundWindow.Call(hwnd)
	if attached {
		_, _, _ = procAttachThreadInput.Call(fgThread, targetThread, 0)
	}
	return ok != 0
}

func focusOSWindowForSession(sess ActiveSession) (bool, string) {
	windows := enumVisibleWindows()
	if len(windows) == 0 {
		return false, ""
	}
	byPID := make(map[int][]winMatch)
	for _, w := range windows {
		byPID[w.pid] = append(byPID[w.pid], w)
	}

	pickBest := func(list []winMatch) *winMatch {
		if len(list) == 0 {
			return nil
		}
		// Prefer a window whose title mentions the topic or cwd folder
		hints := []string{}
		if sess.TopicID != "" {
			hints = append(hints, strings.ToLower(sess.TopicID))
		}
		if base := lastPathSegment(sess.Cwd); base != "" {
			hints = append(hints, strings.ToLower(base))
		}
		for _, hint := range hints {
			for i := range list {
				if strings.Contains(strings.ToLower(list[i].title), hint) {
					return &list[i]
				}
			}
		}
		// Otherwise prefer a non-empty titled window
		for i := range list {
			if strings.TrimSpace(list[i].title) != "" {
				return &list[i]
			}
		}
		return &list[0]
	}

	// 1. Direct match on HostAppPID
	if sess.HostAppPID > 0 {
		if m := pickBest(byPID[sess.HostAppPID]); m != nil && forceForegroundHWND(m.hwnd) {
			return true, fmt.Sprintf("Focused %s window", fallbackWindowName(sess))
		}
	}

	// 2. Walk ancestor chain from session PID to find its hosting console/GUI window
	pid := sess.EffectivePID()
	if pid > 0 {
		snap := SnapshotProcesses()
		for _, anc := range snap.AncestorChain(pid) {
			if m := pickBest(byPID[anc.PID]); m != nil {
				if forceForegroundHWND(m.hwnd) {
					label := anc.Name
					if sess.TermProgram != "" {
						label = sess.TermProgram
					}
					return true, fmt.Sprintf("Focused %s", label)
				}
			}
		}
	}

	// 3. Fallback: match visible window by title hint (topic or workspace folder) or TermProgram
	if sess.TopicID != "" {
		want := strings.ToLower(sess.TopicID)
		for _, w := range windows {
			if strings.Contains(strings.ToLower(w.title), want) && forceForegroundHWND(w.hwnd) {
				return true, fmt.Sprintf("Focused window '%s'", truncateOneLine(w.title, 40))
			}
		}
	}
	if sess.TermProgram != "" {
		want := strings.ToLower(sess.TermProgram)
		for _, w := range windows {
			if strings.Contains(strings.ToLower(w.title), want) && forceForegroundHWND(w.hwnd) {
				return true, fmt.Sprintf("Focused %s", sess.TermProgram)
			}
		}
	}

	return false, ""
}
