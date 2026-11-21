# Launch Interactive Linux (WSL2 + tmux) Test Environment for Watcher
# Usage: .\scripts\start-linux-test.ps1 [-Reset]

param(
    [switch]$Reset
)

$ErrorActionPreference = "Stop"

Write-Host "==> [1/2] Compiling latest Windows & Linux binaries..." -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path "bin" | Out-Null
go build -o bin/watcher.exe ./cmd/watcher
if ($LASTEXITCODE -eq 0) {
    $ts = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()
    foreach ($dest in @("$env:USERPROFILE\go-sdk\go\bin\watcher.exe", "$env:USERPROFILE\go\bin\watcher.exe")) {
        if (Test-Path (Split-Path $dest)) {
            Rename-Item -Path $dest -NewName "watcher.exe.$ts.old" -ErrorAction SilentlyContinue
            Copy-Item -Force "bin\watcher.exe" $dest -ErrorAction SilentlyContinue
            Remove-Item -Force "$(Split-Path $dest)\watcher.exe.*.old" -ErrorAction SilentlyContinue
        }
    }
}

$env:GOOS = "linux"
$env:GOARCH = "amd64"
go build -o bin/watcher-linux-amd64 ./cmd/watcher
$buildCode = $LASTEXITCODE
Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
if ($buildCode -ne 0) { exit $buildCode }

# Ensure LF line endings on scripts/linux-interactive-test.sh
$shPath = Join-Path (Get-Location) "scripts\linux-interactive-test.sh"
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
$lfContent = [System.IO.File]::ReadAllText($shPath, $utf8NoBom) -replace "`r`n", "`n"
[System.IO.File]::WriteAllText($shPath, $lfContent, $utf8NoBom)

Write-Host "==> [2/2] Entering WSL2 Linux + tmux 3.4 interactive test lab..." -ForegroundColor Green

# Load Win32 foreground helper once per PowerShell session so cross-window focus works reliably on Windows 11
if (-not ([System.Management.Automation.PSTypeName]'WatcherWin32').Type) {
    Add-Type -TypeDefinition @"
using System;
using System.Runtime.InteropServices;

public class WatcherWin32 {
    [DllImport("user32.dll")]
    public static extern IntPtr GetForegroundWindow();

    [DllImport("user32.dll")]
    public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);

    [DllImport("user32.dll")]
    public static extern bool IsIconic(IntPtr hWnd);

    [DllImport("user32.dll")]
    public static extern bool BringWindowToTop(IntPtr hWnd);

    [DllImport("user32.dll")]
    public static extern bool SetForegroundWindow(IntPtr hWnd);

    [DllImport("user32.dll")]
    public static extern uint GetWindowThreadProcessId(IntPtr hWnd, out uint lpdwProcessId);

    [DllImport("user32.dll")]
    public static extern bool AttachThreadInput(uint idAttach, uint idAttachTo, bool fAttach);

    [DllImport("user32.dll")]
    public static extern void keybd_event(byte bVk, byte bScan, uint dwFlags, UIntPtr dwExtraInfo);

    public static void ForceForeground(IntPtr targetHwnd) {
        if (targetHwnd == IntPtr.Zero) return;
        if (IsIconic(targetHwnd)) {
            ShowWindow(targetHwnd, 9);
        }
        IntPtr fg = GetForegroundWindow();
        uint dummy;
        uint fgThread = fg != IntPtr.Zero ? GetWindowThreadProcessId(fg, out dummy) : 0;
        uint targetThread = GetWindowThreadProcessId(targetHwnd, out dummy);
        bool attached = false;
        if (fgThread != 0 && targetThread != 0 && fgThread != targetThread) {
            attached = AttachThreadInput(fgThread, targetThread, true);
        }
        try {
            keybd_event(0x12, 0, 0, UIntPtr.Zero);
            keybd_event(0x12, 0, 2, UIntPtr.Zero);
            BringWindowToTop(targetHwnd);
            SetForegroundWindow(targetHwnd);
        } finally {
            if (attached) {
                AttachThreadInput(fgThread, targetThread, false);
            }
        }
    }
}
"@
}

# Detect the exact host window HWND and 0-based active tab index via UIAutomation on the foreground window
function Get-CurrentHostWindowAndTab {
    $result = @{ Hwnd = ""; TabIdx = "" }
    try {
        Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes -ErrorAction SilentlyContinue
        $fgHwnd = [WatcherWin32]::GetForegroundWindow()
        if ($fgHwnd -eq [IntPtr]::Zero) { return $result }
        $result.Hwnd = "$($fgHwnd.ToInt64())"

        $win = [System.Windows.Automation.AutomationElement]::FromHandle($fgHwnd)
        if ($null -eq $win) { return $result }
        $cond = New-Object System.Windows.Automation.PropertyCondition(
            [System.Windows.Automation.AutomationElement]::ControlTypeProperty,
            [System.Windows.Automation.ControlType]::TabItem
        )
        $tabs = $win.FindAll([System.Windows.Automation.TreeScope]::Descendants, $cond)
        for ($i = 0; $i -lt $tabs.Count; $i++) {
            $pat = $null
            if ($tabs[$i].TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern, [ref]$pat)) {
                if ($pat.Current.IsSelected) {
                    $result.TabIdx = "$i"
                    break
                }
            }
        }
    } catch {}
    return $result
}

function Focus-CrossWindowTerminalTab($targetGroup, $targetHwndStr, $fallbackIdx) {
    try {
        Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes -ErrorAction SilentlyContinue
        $root = [System.Windows.Automation.AutomationElement]::RootElement
        $wtCond = New-Object System.Windows.Automation.PropertyCondition(
            [System.Windows.Automation.AutomationElement]::ClassNameProperty,
            "CASCADIA_HOSTING_WINDOW_CLASS"
        )
        $tabCond = New-Object System.Windows.Automation.PropertyCondition(
            [System.Windows.Automation.AutomationElement]::ControlTypeProperty,
            [System.Windows.Automation.ControlType]::TabItem
        )
        $wtWindows = $root.FindAll([System.Windows.Automation.TreeScope]::Children, $wtCond)

        # Pass 1: Search ALL open Windows Terminal windows for a tab matching "<targetGroup>"
        for ($w = 0; $w -lt $wtWindows.Count; $w++) {
            $win = $wtWindows[$w]
            $tabs = $win.FindAll([System.Windows.Automation.TreeScope]::Descendants, $tabCond)
            for ($i = 0; $i -lt $tabs.Count; $i++) {
                $tabName = $tabs[$i].Current.Name
                if ($targetGroup -ne "" -and $tabName -match [regex]::Escape($targetGroup)) {
                    $winHwnd = [IntPtr][int64]$win.Current.NativeWindowHandle
                    [WatcherWin32]::ForceForeground($winHwnd)
                    $pat = $null
                    if ($tabs[$i].TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern, [ref]$pat)) {
                        $pat.Select()
                    }
                    try { $win.SetFocus() } catch {}
                    return
                }
            }
        }

        # Pass 2: Match exact recorded Window HWND + Tab Index across all Windows Terminal windows
        if ($targetHwndStr -ne "") {
            for ($w = 0; $w -lt $wtWindows.Count; $w++) {
                $win = $wtWindows[$w]
                if ("$($win.Current.NativeWindowHandle)" -eq $targetHwndStr) {
                    $winHwnd = [IntPtr][int64]$win.Current.NativeWindowHandle
                    [WatcherWin32]::ForceForeground($winHwnd)
                    $tabs = $win.FindAll([System.Windows.Automation.TreeScope]::Descendants, $tabCond)
                    $idx = 0
                    if ([int]::TryParse($fallbackIdx, [ref]$idx) -and $idx -ge 0 -and $idx -lt $tabs.Count) {
                        $pat = $null
                        if ($tabs[$idx].TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern, [ref]$pat)) {
                            $pat.Select()
                        }
                    }
                    try { $win.SetFocus() } catch {}
                    return
                }
            }
        }
    } catch {}

    # Final fallback: focus recorded non-WT OS window HWND directly if available
    $rawHwnd = [int64]0
    if ([int64]::TryParse($targetHwndStr, [ref]$rawHwnd) -and $rawHwnd -ne 0) {
        [WatcherWin32]::ForceForeground([IntPtr]$rawHwnd)
    }
}

$hostInfo = Get-CurrentHostWindowAndTab
$env:WATCHER_WT_HWND = $hostInfo.Hwnd
$env:WATCHER_WT_TAB_IDX = $hostInfo.TabIdx
$env:WSLENV = "WMUX_WORKSPACE_ID:WMUX_SURFACE_ID:WMUX_PTY_ID:WT_SESSION:WATCHER_WT_TAB_IDX:WATCHER_WT_HWND"
$ErrorActionPreference = "Continue"
if ($Reset) {
    wsl bash "./scripts/linux-interactive-test.sh" "--reset"
} else {
    wsl bash "./scripts/linux-interactive-test.sh"
}
$exitCode = $LASTEXITCODE

if ($exitCode -eq 42) {
    # Session was moved into an existing tmux topic group in another tab/window!
    # Shift OS focus + tab focus to the exact window running that tmux topic group without closing this shell tab.
    $focusInfo = (wsl cat /tmp/watcher-tmux-focus-target 2>$null)
    if ($focusInfo) {
        $parts = $focusInfo.Trim().Split("|")
        $targetGroup = $parts[0]
        $targetWs = if ($parts.Length -gt 1) { $parts[1] } else { "" }
        $targetSurf = if ($parts.Length -gt 2) { $parts[2] } else { "" }
        $targetWtIdx = if ($parts.Length -gt 3 -and $parts[3] -ne "") { $parts[3] } else { "" }
        $targetWtHwnd = if ($parts.Length -gt 4 -and $parts[4] -ne "") { $parts[4] } else { "" }

        $wmuxCmd = "$env:LOCALAPPDATA\wmux\bin\wmux.cmd"
        if (-not (Test-Path $wmuxCmd)) { $wmuxCmd = "wmux" }

        if ($targetWs -ne "" -or $targetSurf -ne "") {
            if ($targetWs -ne "") {
                & $wmuxCmd focus-workspace $targetWs 2>$null | Out-Null
            }
            if ($targetSurf -ne "") {
                & $wmuxCmd focus-surface $targetSurf 2>$null | Out-Null
            }
            # Bring the wmux OS window itself to the foreground across different windows
            $rawHwnd = [int64]0
            $wmuxHwnd = [IntPtr]::Zero
            if ([int64]::TryParse($targetWtHwnd, [ref]$rawHwnd) -and $rawHwnd -ne 0) {
                $wmuxHwnd = [IntPtr]$rawHwnd
            } else {
                $wmuxProc = Get-Process -Name "wmux*" -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1
                if ($wmuxProc) { $wmuxHwnd = $wmuxProc.MainWindowHandle }
            }
            if ($wmuxHwnd -ne [IntPtr]::Zero) {
                [WatcherWin32]::ForceForeground($wmuxHwnd)
            }
        } else {
            Focus-CrossWindowTerminalTab $targetGroup $targetWtHwnd $targetWtIdx
        }
    }
}
