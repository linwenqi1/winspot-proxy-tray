<#
.SYNOPSIS
    Build winspot-proxy-tray.exe (pure Go, zero CGO) and assemble a ready-to-run dist/ folder
    with core/ (hotspot-cli.exe, WinDivert.dll, WinDivert64.sys).

.PARAMETER FromLocal
    Optional local path to hotspot-proxy passed to sync-core.ps1.

.PARAMETER FromRelease
    Optional GitHub Release tag (e.g. "latest") passed to sync-core.ps1.

.PARAMETER SkipSyncCore
    Skip syncing core/ when core/ already contains the desired binaries.
#>
[CmdletBinding()]
param(
    [string]$FromLocal = "",
    [string]$FromRelease = "",
    [switch]$SkipSyncCore
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$DistDir  = Join-Path $RepoRoot "dist"
$CoreDir  = Join-Path $RepoRoot "core"
$IconPath = Join-Path $RepoRoot "build\windows\icon.ico"
$Manifest = Join-Path $RepoRoot "build\windows\app.manifest"
$SysoPath = Join-Path $RepoRoot "rsrc_windows_amd64.syso"

if (-not $SkipSyncCore) {
    $syncArgs = @{}
    if ($FromLocal)   { $syncArgs.FromLocal   = $FromLocal }
    if ($FromRelease) { $syncArgs.FromRelease = $FromRelease }
    & (Join-Path $PSScriptRoot "sync-core.ps1") @syncArgs
}

Write-Host "[build] Generating build/windows/icon.ico ..."
& go -C $RepoRoot run ./cmd/genicon $IconPath
if ($LASTEXITCODE -ne 0) { throw "genicon failed" }

$needSyso = -not (Test-Path $SysoPath)
if (-not $needSyso) {
    $sysoTime = (Get-Item $SysoPath).LastWriteTimeUtc
    if ((Get-Item $Manifest).LastWriteTimeUtc -gt $sysoTime -or (Get-Item $IconPath).LastWriteTimeUtc -gt $sysoTime) {
        $needSyso = $true
    }
}
if ($needSyso) {
    Write-Host "[build] Generating Windows UAC + Icon resource ($SysoPath) ..."
    & go -C $RepoRoot run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest $Manifest -ico $IconPath -o $SysoPath
    if ($LASTEXITCODE -ne 0) { throw "rsrc failed" }
}

New-Item -ItemType Directory -Force -Path $DistDir | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $DistDir "core") | Out-Null

$outExe = Join-Path $DistDir "winspot-proxy-tray.exe"
Write-Host "[build] Building $outExe (CGO_ENABLED=0, Wails production) ..."
$prevCgo = $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = "0"
    & go -C $RepoRoot build -trimpath -tags "desktop,production" -ldflags "-H=windowsgui -s -w" -o $outExe .
    if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
} finally {
    $env:CGO_ENABLED = $prevCgo
}

foreach ($f in @("hotspot-cli.exe", "WinDivert.dll", "WinDivert64.sys")) {
    $src = Join-Path $CoreDir $f
    $dst = Join-Path $DistDir "core\$f"
    if (-not (Test-Path $src)) {
        throw "Missing core runtime file: $src"
    }
    if ((Test-Path $dst) -and ((Get-FileHash $src -Algorithm SHA256).Hash -eq (Get-FileHash $dst -Algorithm SHA256).Hash)) {
        continue
    }
    Copy-Item -Path $src -Destination $dst -Force
}

Write-Host "[build] Done! Ready to run:"
Write-Host "        $outExe"
