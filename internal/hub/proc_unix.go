//go:build !windows

package hub

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func listOSProcesses() []ProcessInfo {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ps", "-eo", "pid=,ppid=,comm=,args=")
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return nil
	}

	var procs []ProcessInfo
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		comm := fields[2]
		cmdLine := comm
		if len(fields) > 3 {
			cmdLine = strings.Join(fields[3:], " ")
		}
		cwd := ""
		if runtime.GOOS == "linux" {
			if link, err := os.Readlink("/proc/" + fields[0] + "/cwd"); err == nil {
				cwd = link
			}
		}
		procs = append(procs, ProcessInfo{
			PID:         pid,
			PPID:        ppid,
			Name:        comm,
			CommandLine: cmdLine,
			Cwd:         cwd,
		})
	}
	return procs
}

func enrichChildCommandLines(children []ChildProcess) {
	// Unix `ps -eo pid=,ppid=,comm=,args=` already includes full command lines.
}
