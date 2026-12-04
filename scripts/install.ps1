$ErrorActionPreference = "Stop"

$Repo = "adityats2020/watcher"
$InstallDir = if ($env:WATCHER_INSTALL_DIR) { $env:WATCHER_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "watcher\bin" }

$Arch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq [System.Runtime.InteropServices.Architecture]::Arm64) { "arm64" } else { "amd64" }

$Tag = $env:WATCHER_VERSION
if (-not $Tag) {
    $Release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest"
    $Tag = $Release.tag_name
}

if (-not $Tag) {
    throw "Could not resolve latest release tag. Set `$env:WATCHER_VERSION='v0.1.0' or run 'go install github.com/$Repo/cmd/watcher@latest'."
}

$Archive = "watcher-$Tag-windows-$Arch.zip"
$Url = "https://github.com/$Repo/releases/download/$Tag/$Archive"

$TmpDir = Join-Path $env:TEMP ("watcher-install-" + [guid]::NewGuid().ToString("N").Substring(0, 6))
New-Item -ItemType Directory -Path $TmpDir | Out-Null

try {
    Write-Host "Downloading Watcher $Tag (windows/$Arch)..."
    $ZipPath = Join-Path $TmpDir $Archive
    Invoke-WebRequest -Uri $Url -OutFile $ZipPath
    Expand-Archive -Path $ZipPath -DestinationPath $TmpDir -Force

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Copy-Item -Path (Join-Path $TmpDir "watcher.exe") -Destination (Join-Path $InstallDir "watcher.exe") -Force

    $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if ($UserPath -notlike "*$InstallDir*") {
        [Environment]::SetEnvironmentVariable("Path", "$UserPath;$InstallDir", "User")
        $env:Path = "$env:Path;$InstallDir"
        Write-Host "Added $InstallDir to your User PATH (restart terminal if needed)."
    }

    Write-Host "Installed watcher.exe to $InstallDir\watcher.exe"
    Write-Host "Try it safely now: watcher demo"
} finally {
    Remove-Item -Recurse -Force $TmpDir -ErrorAction SilentlyContinue
}
