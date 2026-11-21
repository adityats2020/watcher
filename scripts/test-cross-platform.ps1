# Cross-Platform Local Verification Script for Windows Developers
# Usage: powershell -ExecutionPolicy Bypass -File .\scripts\test-cross-platform.ps1

$ErrorActionPreference = "Stop"

Write-Host "==> [1/4] Running go vet..." -ForegroundColor Cyan
go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "`n==> [2/4] Running Windows native unit, TUI, and zero-diff E2E test suite..." -ForegroundColor Cyan
go test -v ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "`n==> [3/4] Cross-compiling for macOS (arm64/amd64), Linux (amd64/arm64), and Windows (amd64)..." -ForegroundColor Cyan
$targets = @(
    @{ GOOS = "darwin";  GOARCH = "arm64"; Out = "bin/watcher-darwin-arm64" },
    @{ GOOS = "darwin";  GOARCH = "amd64"; Out = "bin/watcher-darwin-amd64" },
    @{ GOOS = "linux";   GOARCH = "amd64"; Out = "bin/watcher-linux-amd64" },
    @{ GOOS = "linux";   GOARCH = "arm64"; Out = "bin/watcher-linux-arm64" },
    @{ GOOS = "windows"; GOARCH = "amd64"; Out = "bin/watcher.exe" }
)

New-Item -ItemType Directory -Force -Path "bin" | Out-Null

foreach ($t in $targets) {
    Write-Host "  -> Building $($t.GOOS)/$($t.GOARCH) -> $($t.Out)"
    $env:GOOS = $t.GOOS
    $env:GOARCH = $t.GOARCH
    go build -o $t.Out ./cmd/watcher
    if ($LASTEXITCODE -ne 0) {
        Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
        exit $LASTEXITCODE
    }
}
Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue

Write-Host "`n==> [4/4] Running POSIX/Unix E2E smoke test inside WSL using cross-compiled Linux binary..." -ForegroundColor Cyan
$wslCmd = Get-Command wsl -ErrorAction SilentlyContinue
if ($null -ne $wslCmd) {
    # Normalize scripts/posix-smoke-test.sh to LF on disk and run inside WSL
    $shPath = Join-Path (Get-Location) "scripts\posix-smoke-test.sh"
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    $lfContent = [System.IO.File]::ReadAllText($shPath, $utf8NoBom) -replace "`r`n", "`n"
    [System.IO.File]::WriteAllText($shPath, $lfContent, $utf8NoBom)

    wsl bash "./scripts/posix-smoke-test.sh" "./bin/watcher-linux-amd64"
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} else {
    Write-Host "  -> WSL not detected (skipping local Linux runtime test; GitHub Actions will test Ubuntu & macOS)." -ForegroundColor Yellow
}

Write-Host "`nAll cross-platform checks passed!" -ForegroundColor Green
