package hub

import (
	"path/filepath"
	"strings"
)

// ProcessInfo describes a single OS process in a point-in-time snapshot.
type ProcessInfo struct {
	PID         int
	PPID        int
	Name        string
	CommandLine string
	Cwd         string
}

// ProcessSnapshot holds an indexed view of running OS processes.
type ProcessSnapshot struct {
	ByPID      map[int]ProcessInfo
	ChildrenOf map[int][]ProcessInfo
}

// BuildProcessSnapshot indexes a flat slice of ProcessInfo into parent/child maps.
func BuildProcessSnapshot(procs []ProcessInfo) *ProcessSnapshot {
	snap := &ProcessSnapshot{
		ByPID:      make(map[int]ProcessInfo, len(procs)),
		ChildrenOf: make(map[int][]ProcessInfo, len(procs)),
	}
	for _, p := range procs {
		if p.PID <= 0 {
			continue
		}
		snap.ByPID[p.PID] = p
		snap.ChildrenOf[p.PPID] = append(snap.ChildrenOf[p.PPID], p)
	}
	return snap
}

// SnapshotProcesses captures the current OS process table.
func SnapshotProcesses() *ProcessSnapshot {
	procs := listOSProcesses()
	return BuildProcessSnapshot(procs)
}

// FindChildShellProcesses returns active shell/tool descendant processes spawned by rootPID,
// filtering out the agent process itself and background infrastructure helpers (like conhost).
func (s *ProcessSnapshot) FindChildShellProcesses(rootPID int, agent string) []ChildProcess {
	if s == nil || rootPID <= 0 {
		return nil
	}

	var result []ChildProcess
	visited := map[int]bool{rootPID: true}
	queue := []int{rootPID}
	agentBase := normalizeProcessName(agent)

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for _, child := range s.ChildrenOf[curr] {
			if visited[child.PID] {
				continue
			}
			visited[child.PID] = true
			queue = append(queue, child.PID)

			nameLower := normalizeProcessName(child.Name)
			if isIgnoredHelperProcess(nameLower) {
				continue
			}
			// Skip the agent binary itself (even when launched through a .cmd/.sh shim)
			if nameLower == agentBase || isKnownAgentBinary(nameLower, child.CommandLine) {
				continue
			}
			// Skip bare interactive shells if they have an active non-ignored child process we will report instead
			if isShellWrapper(nameLower) && s.hasActiveNonHelperChild(child.PID) {
				continue
			}

			result = append(result, ChildProcess{
				PID:         child.PID,
				PPID:        child.PPID,
				Name:        child.Name,
				CommandLine: child.CommandLine,
			})
		}
	}

	// Enrich command lines for matched child processes on OSes that defer cmdline lookup (Windows)
	if len(result) > 0 {
		enrichChildCommandLines(result)
	}

	// Re-filter watcher hook self-invocations, agent binaries (post-cmdline enrichment), and persistent background MCP/LSP servers
	filtered := result[:0]
	for _, cp := range result {
		nameLower := normalizeProcessName(cp.Name)
		cmdLower := strings.ToLower(cp.CommandLine)
		if isKnownAgentBinary(nameLower, cp.CommandLine) {
			continue
		}
		if strings.Contains(cmdLower, "watcher hook ") || strings.Contains(cmdLower, "watcher statusline") {
			continue
		}
		if isBackgroundServerCommand(cmdLower) {
			continue
		}
		filtered = append(filtered, cp)
	}
	return filtered
}

func isBackgroundServerCommand(cmdLower string) bool {
	if cmdLower == "" {
		return false
	}
	for _, marker := range []string{
		`\mcp\`, "/mcp/", "mcp-server", "mcp_server", "modelcontextprotocol",
		"language_server", "language-server", "tsserver", "pyright-langserver",
	} {
		if strings.Contains(cmdLower, marker) {
			return true
		}
	}
	return false
}

func (s *ProcessSnapshot) hasActiveNonHelperChild(pid int) bool {
	for _, ch := range s.ChildrenOf[pid] {
		if !isIgnoredHelperProcess(normalizeProcessName(ch.Name)) {
			return true
		}
	}
	return false
}

// FindAgentChildPID finds the direct child agent process PID when rootPID is a `watcher` wrapper process.
func (s *ProcessSnapshot) FindAgentChildPID(rootPID int, agent string) int {
	if s == nil || rootPID <= 0 {
		return 0
	}
	agentBase := normalizeProcessName(agent)
	for _, ch := range s.ChildrenOf[rootPID] {
		nameLower := normalizeProcessName(ch.Name)
		if nameLower == agentBase || isKnownAgentBinary(nameLower, ch.CommandLine) {
			return ch.PID
		}
	}
	return 0
}

// FindStandaloneAgentProcesses discovers running AI CLI processes that may not have been launched via `watcher`.
func (s *ProcessSnapshot) FindStandaloneAgentProcesses() []ProcessInfo {
	if s == nil {
		return nil
	}
	var out []ProcessInfo
	for _, p := range s.ByPID {
		if detectAgentFromProcess(p) != "" {
			out = append(out, p)
		}
	}
	return out
}

// AncestorChain walks upward from pid returning [pid, ppid, pppid, ...], capped at 24 hops.
func (s *ProcessSnapshot) AncestorChain(pid int) []ProcessInfo {
	if s == nil || pid <= 0 {
		return nil
	}
	var chain []ProcessInfo
	seen := make(map[int]bool)
	curr := pid
	for i := 0; i < 24 && curr > 0 && !seen[curr]; i++ {
		seen[curr] = true
		info, ok := s.ByPID[curr]
		if !ok {
			break
		}
		chain = append(chain, info)
		if info.PPID <= 0 || info.PPID == curr {
			break
		}
		curr = info.PPID
	}
	return chain
}

// InferHostAppFromAncestors inspects the ancestor process chain to identify the hosting terminal/IDE app.
func (s *ProcessSnapshot) InferHostAppFromAncestors(pid int) (appName string, appPID int) {
	for _, p := range s.AncestorChain(pid) {
		n := normalizeProcessName(p.Name)
		switch n {
		case "wmux":
			return "wmux", p.PID
		case "cmux":
			return "cmux", p.PID
		case "herdr":
			return "herdr", p.PID
		case "windowsterminal":
			return "Windows Terminal", p.PID
		case "wezterm-gui", "wezterm":
			return "WezTerm", p.PID
		case "alacritty":
			return "Alacritty", p.PID
		case "kitty":
			return "Kitty", p.PID
		case "ghostty":
			return "Ghostty", p.PID
		case "iterm2":
			return "iTerm2", p.PID
		case "terminal":
			return "Terminal", p.PID
		case "code", "code - insiders":
			return "VS Code", p.PID
		case "cursor":
			return "Cursor", p.PID
		case "antigravity":
			return "Antigravity", p.PID
		case "windsurf":
			return "Windsurf", p.PID
		case "mintty":
			return "Git Bash", p.PID
		case "hyper":
			return "Hyper", p.PID
		case "konsole":
			return "Konsole", p.PID
		case "gnome-terminal-server", "gnome-terminal":
			return "GNOME Terminal", p.PID
		}
	}
	return "", 0
}

func normalizeProcessName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	lower := strings.ToLower(base)
	lower = strings.TrimSuffix(lower, ".exe")
	lower = strings.TrimSuffix(lower, ".cmd")
	lower = strings.TrimSuffix(lower, ".bat")
	return lower
}

func isIgnoredHelperProcess(nameLower string) bool {
	switch nameLower {
	case "", "conhost", "openconsole", "watcher", "crashpad_handler", "esbuild", "ssh-agent":
		return true
	}
	return false
}

func isShellWrapper(nameLower string) bool {
	switch nameLower {
	case "cmd", "powershell", "pwsh", "sh", "bash", "zsh", "fish", "dash", "wsl", "wslhost":
		return true
	}
	return false
}

func isKnownAgentBinary(nameLower, cmdLine string) bool {
	switch nameLower {
	case "claude", "agy", "codex", "copilot":
		return true
	case "gemini":
		return true
	case "node":
		cl := strings.ToLower(cmdLine)
		return strings.Contains(cl, "@anthropic-ai/claude-code") ||
			strings.Contains(cl, "claude-code") ||
			strings.Contains(cl, "@google/gemini-cli") ||
			strings.Contains(cl, "@openai/codex") ||
			strings.Contains(cl, "@github/copilot")
	}
	return false
}

func detectAgentFromProcess(p ProcessInfo) string {
	n := normalizeProcessName(p.Name)
	switch n {
	case "claude":
		return "claude"
	case "agy":
		return "agy"
	case "codex":
		return "codex"
	case "copilot":
		return "copilot"
	case "gemini":
		return "gemini"
	case "node":
		cl := strings.ToLower(p.CommandLine)
		switch {
		case strings.Contains(cl, "@anthropic-ai/claude-code") || strings.Contains(cl, "claude-code"):
			return "claude"
		case strings.Contains(cl, "@google/gemini-cli"):
			return "gemini"
		case strings.Contains(cl, "@openai/codex"):
			return "codex"
		case strings.Contains(cl, "@github/copilot"):
			return "copilot"
		}
	}
	return ""
}
