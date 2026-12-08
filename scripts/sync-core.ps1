<#
.SYNOPSIS
    Sync winspot-proxy-cli runtime binaries (hotspot-cli.exe, WinDivert.dll, WinDivert64.sys)
    into the tray app core/ directory without modifying the upstream CLI repository.

.PARAMETER FromLocal
    Path to a local checkout of winspot-proxy-cli (default: ..\hotspot-proxy).

.PARAMETER FromRelease
    Download from GitHub Releases of linwenqi1/winspot-proxy-cli (e.g. "latest" or "v1.0.0").
    Overrides -FromLocal when specified.

.PARAMETER OutDir
    Destination directory for core binaries (default: <repo>\core).

.PARAMETER SkipBuild
    When using -FromLocal, copy an existing hotspot-cli.exe instead of running go build.
#>
[CmdletBinding()]
param(
    [string]$FromLocal = "",
    [string]$FromRelease = "",
    [string]$OutDir = "",
    [switch]$SkipBuild
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
if (-not $OutDir) {
    $OutDir = Join-Path $RepoRoot "core"
}
if (-not $FromLocal) {
    $FromLocal = Join-Path (Split-Path -Parent $RepoRoot) "hotspot-proxy"
}

New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

if ($FromRelease) {
    $apiUrl = if ($FromRelease -eq "latest") {
        "https://api.github.com/repos/linwenqi1/winspot-proxy-cli/releases/latest"
    } else {
        "https://api.github.com/repos/linwenqi1/winspot-proxy-cli/releases/tags/$FromRelease"
    }

    Write-Host "[sync-core] Querying GitHub Release: $apiUrl"
    $headers = @{ "User-Agent" = "winspot-proxy-tray-sync" }
    $release = Invoke-RestMethod -Uri $apiUrl -Headers $headers

    $tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("winspot-sync-" + [guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null

    try {
        $zipAsset = $release.assets | Where-Object { $_.name -match '\.zip$' } | Select-Object -First 1
        if ($zipAsset) {
            $zipPath = Join-Path $tmpDir $zipAsset.name
            Write-Host "[sync-core] Downloading $($zipAsset.name) ..."
            Invoke-WebRequest -Uri $zipAsset.browser_download_url -OutFile $zipPath -Headers $headers
            Expand-Archive -Path $zipPath -DestinationPath $tmpDir -Force
        } else {
            foreach ($fileName in @("hotspot-cli.exe", "WinDivert.dll", "WinDivert64.sys")) {
                $asset = $release.assets | Where-Object { $_.name -eq $fileName } | Select-Object -First 1
                if (-not $asset) {
                    throw "Release $($release.tag_name) missing asset: $fileName"
                }
                Write-Host "[sync-core] Downloading $fileName ..."
                Invoke-WebRequest -Uri $asset.browser_download_url -OutFile (Join-Path $tmpDir $fileName) -Headers $headers
            }
        }

        foreach ($fileName in @("hotspot-cli.exe", "WinDivert.dll", "WinDivert64.sys")) {
            $found = Get-ChildItem -Path $tmpDir -Recurse -Filter $fileName | Select-Object -First 1
            if (-not $found) {
                throw "Downloaded release archive does not contain $fileName"
            }
            Copy-Item -Path $found.FullName -Destination (Join-Path $OutDir $fileName) -Force
        }

        $meta = @{
            source    = "github-release"
            tag       = $release.tag_name
            synced_at = (Get-Date).ToString("o")
        }
        $meta | ConvertTo-Json | Set-Content -Path (Join-Path $OutDir "core-meta.json") -Encoding UTF8
        Write-Host "[sync-core] Synced release $($release.tag_name) -> $OutDir"
        exit 0
    } finally {
        Remove-Item -Path $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

$resolvedLocal = (Resolve-Path $FromLocal).Path
if (-not (Test-Path (Join-Path $resolvedLocal "go.mod"))) {
    throw "Local CLI directory does not look like hotspot-proxy (missing go.mod): $resolvedLocal"
}

$dstExe = Join-Path $OutDir "hotspot-cli.exe"
if ($SkipBuild) {
    $srcExe = Join-Path $resolvedLocal "hotspot-cli.exe"
    if (-not (Test-Path $srcExe)) {
        throw "Existing hotspot-cli.exe not found in $resolvedLocal (remove -SkipBuild to build from source)"
    }
    Write-Host "[sync-core] Copying prebuilt hotspot-cli.exe ..."
    Copy-Item -Path $srcExe -Destination $dstExe -Force
} else {
    Write-Host "[sync-core] Building hotspot-cli.exe from $resolvedLocal (read-only, CGO_ENABLED=0) ..."
    $prevCgo = $env:CGO_ENABLED
    try {
        $env:CGO_ENABLED = "0"
        & go build -C $resolvedLocal -trimpath -o $dstExe ./cmd/hotspot-cli
        if ($LASTEXITCODE -ne 0) {
            throw "go build hotspot-cli failed with exit code $LASTEXITCODE"
        }
    } finally {
        $env:CGO_ENABLED = $prevCgo
    }
}

foreach ($driver in @("WinDivert.dll", "WinDivert64.sys")) {
    $src = Join-Path $resolvedLocal $driver
    if (-not (Test-Path $src)) {
        throw "Required driver file missing in ${resolvedLocal}: $driver"
    }
    Copy-Item -Path $src -Destination (Join-Path $OutDir $driver) -Force
}

$meta = @{
    source    = "local"
    path      = $resolvedLocal
    synced_at = (Get-Date).ToString("o")
}
$meta | ConvertTo-Json | Set-Content -Path (Join-Path $OutDir "core-meta.json") -Encoding UTF8
Write-Host "[sync-core] Ready: $OutDir"
