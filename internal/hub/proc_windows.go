//go:build windows

package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const th32csSnapProcess = 0x00000002

// listOSProcesses uses Win32 CreateToolhelp32Snapshot for a fast (<5ms) process tree snapshot.
func listOSProcesses() []ProcessInfo {
	handle, err := syscall.CreateToolhelp32Snapshot(th32csSnapProcess, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(handle)

	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	if err := syscall.Process32First(handle, &entry); err != nil {
		return nil
	}

	var procs []ProcessInfo
	for {
		name := syscall.UTF16ToString(entry.ExeFile[:])
		procs = append(procs, ProcessInfo{
			PID:  int(entry.ProcessID),
			PPID: int(entry.ParentProcessID),
			Name: name,
		})
		if err := syscall.Process32Next(handle, &entry); err != nil {
			break
		}
	}
	return procs
}

// enrichChildCommandLines queries command lines only for the specific small set of matched child PIDs.
func enrichChildCommandLines(children []ChildProcess) {
	if len(children) == 0 {
		return
	}
	var clauses []string
	for _, c := range children {
		if c.PID > 0 {
			clauses = append(clauses, fmt.Sprintf("ProcessId=%d", c.PID))
		}
	}
	if len(clauses) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	filter := strings.Join(clauses, " OR ")
	ps := fmt.Sprintf(`Get-CimInstance Win32_Process -Filter "%s" | Select-Object ProcessId,CommandLine | ConvertTo-Json -Compress`, filter)
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return
	}

	type cimRow struct {
		ProcessId   int    `json:"ProcessId"`
		CommandLine string `json:"CommandLine"`
	}
	cmdByPID := make(map[int]string)
	trimmed := strings.TrimSpace(string(out))
	if strings.HasPrefix(trimmed, "[") {
		var rows []cimRow
		if json.Unmarshal([]byte(trimmed), &rows) == nil {
			for _, r := range rows {
				cmdByPID[r.ProcessId] = strings.TrimSpace(r.CommandLine)
			}
		}
	} else if strings.HasPrefix(trimmed, "{") {
		var row cimRow
		if json.Unmarshal([]byte(trimmed), &row) == nil {
			cmdByPID[row.ProcessId] = strings.TrimSpace(row.CommandLine)
		}
	}

	for i := range children {
		if cl := cmdByPID[children[i].PID]; cl != "" {
			children[i].CommandLine = cl
		}
	}
}
