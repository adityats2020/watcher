$ErrorActionPreference = "Stop"

function Invoke-Step($Name, $Cmd) {
    Write-Host "`n=== $Name ==="
    Invoke-Expression $Cmd
    if ($LASTEXITCODE -ne 0) {
        throw "$Name failed with exit code $LASTEXITCODE (stopping before overwriting later results)"
    }
}

Write-Host "=== Pre-flight: checking claude CLI availability & quota ==="
$probe = "Reply OK" | claude -p - --output-format json --setting-sources "" --disable-slash-commands
if ($LASTEXITCODE -ne 0) {
    throw "claude CLI pre-flight failed (quota/rate-limit or auth). Output: $probe"
}
$probeJson = $probe | ConvertFrom-Json
if ($probeJson.is_error -eq $true) {
    throw "claude CLI pre-flight returned error: $($probeJson.result)"
}

Invoke-Step "Refreshing global Watcher steering rules" ".\bin\watcher.exe install --global"
Invoke-Step "[1/3] Chained 3-Issue Coding Sprint (Go Repo N=3, claude)" "python benchmarks/live/run_go_sprint.py --cli claude --out benchmarks/results/tier2_go_sprint_claude.jsonl"
Invoke-Step "[2/3] Short 1-Shot Task (<15 turns, Go Repo N=2, claude)" "python benchmarks/live/run_short_burst_go.py --cli claude --out benchmarks/results/tier2_short_burst_go_claude.jsonl"
Invoke-Step "[3/3] LongMemEval Combined (N=9, single-pass 1x/3x/watcher+3x/clear, claude)" "python benchmarks/live/run_watcher_plus_compaction.py --cli claude --limit 9 --out benchmarks/results/tier2_watcher_plus_compaction_claude.jsonl --drift-out benchmarks/results/tier2_multicompact_drift_claude.jsonl"
Invoke-Step "Regenerating docs/BENCHMARK_REPORT.md" "python benchmarks/generate_report.py"
Write-Host "`nDone!"
