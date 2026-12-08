<#
.SYNOPSIS
    Package built winspot-proxy-tray binaries into a distributable .zip archive,
    generate SHA256SUMS.txt, and extract release-notes.md from CHANGELOG.md.

.PARAMETER Version
    Release tag or version string (e.g. "v0.1.0").

.PARAMETER CliDir
    Path to the local/checked-out winspot-proxy-cli repository (for THIRD_PARTY.md & commit metadata).

.PARAMETER CliSha
    Optional full git commit SHA of winspot-proxy-cli embedded in this build.

.PARAMETER CliShortSha
    Optional short git commit SHA of winspot-proxy-cli.

.PARAMETER CliDate
    Optional commit date (YYYY-MM-DD) of winspot-proxy-cli.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$Version,
    [string]$CliDir = "",
    [string]$CliSha = "",
    [string]$CliShortSha = "",
    [string]$CliDate = ""
)

$ErrorActionPreference = "Stop"

$RepoRoot   = Split-Path -Parent $PSScriptRoot
$DistDir    = Join-Path $RepoRoot "dist"
$ReleaseDir = Join-Path $DistDir "release"
$BundleName = "winspot-proxy-tray-$Version-windows-amd64"
$StageRoot  = Join-Path $ReleaseDir $BundleName
$ZipPath    = Join-Path $ReleaseDir "$BundleName.zip"
$SumsPath   = Join-Path $ReleaseDir "SHA256SUMS.txt"
$NotesPath  = Join-Path $ReleaseDir "release-notes.md"

if (-not $CliDir) {
    $CliDir = Join-Path (Split-Path -Parent $RepoRoot) "hotspot-proxy"
}

# Verify built binaries exist
$trayExe = Join-Path $DistDir "winspot-proxy-tray.exe"
if (-not (Test-Path $trayExe)) {
    throw "Built binary not found: $trayExe (run scripts/build.ps1 first)"
}
foreach ($f in @("hotspot-cli.exe", "WinDivert.dll", "WinDivert64.sys")) {
    $p = Join-Path $DistDir "core\$f"
    if (-not (Test-Path $p)) {
        throw "Built core binary not found: $p (run scripts/build.ps1 first)"
    }
}

# Auto-detect CLI git metadata when not explicitly passed
if (-not $CliSha -and (Test-Path (Join-Path $CliDir ".git"))) {
    $CliSha      = (& git -C $CliDir rev-parse HEAD 2>$null | Select-Object -First 1)
    $CliShortSha = (& git -C $CliDir rev-parse --short HEAD 2>$null | Select-Object -First 1)
    $CliDate     = (& git -C $CliDir show -s --format=%cs HEAD 2>$null | Select-Object -First 1)
}
if ($CliSha -and -not $CliShortSha) {
    $CliShortSha = $CliSha.Substring(0, [Math]::Min(7, $CliSha.Length))
}

# Prepare clean staging directory
if (Test-Path $ReleaseDir) {
    Remove-Item -Path $ReleaseDir -Recurse -Force
}
New-Item -ItemType Directory -Force -Path (Join-Path $StageRoot "core") | Out-Null

Copy-Item -Path $trayExe -Destination (Join-Path $StageRoot "winspot-proxy-tray.exe") -Force
foreach ($f in @("hotspot-cli.exe", "WinDivert.dll", "WinDivert64.sys")) {
    Copy-Item -Path (Join-Path $DistDir "core\$f") -Destination (Join-Path $StageRoot "core\$f") -Force
}
foreach ($doc in @("LICENSE", "README.md", "README.zh-CN.md")) {
    $docPath = Join-Path $RepoRoot $doc
    if (Test-Path $docPath) {
        Copy-Item -Path $docPath -Destination (Join-Path $StageRoot $doc) -Force
    }
}

$thirdParty = Join-Path $CliDir "docs\THIRD_PARTY.md"
if (Test-Path $thirdParty) {
    Copy-Item -Path $thirdParty -Destination (Join-Path $StageRoot "THIRD_PARTY.md") -Force
}

Write-Host "[package] Creating $ZipPath ..."
Compress-Archive -Path $StageRoot -DestinationPath $ZipPath -CompressionLevel Optimal -Force

# Remove unpacked staging directory so dist/release contains only release assets
Remove-Item -Path $StageRoot -Recurse -Force

# Write SHA256SUMS.txt (standard lowercase hex + two spaces + filename, LF line endings)
$zipHash = (Get-FileHash -Path $ZipPath -Algorithm SHA256).Hash.ToLowerInvariant()
$zipName = Split-Path -Leaf $ZipPath
$sumsContent = "$zipHash  $zipName`n"
[System.IO.File]::WriteAllText($SumsPath, $sumsContent, (New-Object System.Text.UTF8Encoding($false)))

# Extract matching section from CHANGELOG.md
$changelogPath = Join-Path $RepoRoot "CHANGELOG.md"
$sectionBody = ""
if (Test-Path $changelogPath) {
    $lines = [System.IO.File]::ReadAllLines($changelogPath, (New-Object System.Text.UTF8Encoding($false)))
    $verNoV = $Version.TrimStart('v', 'V')
    $headerRegex = '^##\s+\[v?' + [regex]::Escape($verNoV) + '\](\s|$)'

    $capturing = $false
    $captured = New-Object System.Collections.Generic.List[string]
    foreach ($line in $lines) {
        if (-not $capturing) {
            if ($line -match $headerRegex) {
                $capturing = $true
            }
            continue
        }
        if ($line -match '^##\s+\[' -or $line -match '^\[[^\]]+\]:\s+https?://') {
            break
        }
        $captured.Add($line)
    }
    $sectionBody = ($captured -join "`n").Trim()
}

if (-not $sectionBody) {
    $sectionBody = "Release $Version"
}

$cliMetaLine = if ($CliSha) {
    $dateSuffix = if ($CliDate) { " (commit date ``$CliDate``)" } else { "" }
    "- **Bundled Core**: [``winspot-proxy-cli`` @ ``$CliShortSha``](https://github.com/linwenqi1/winspot-proxy-cli/commit/$CliSha)$dateSuffix"
} else {
    "- **Bundled Core**: ``winspot-proxy-cli``"
}

$notes = @"
$sectionBody

---

### Build & Verification

$cliMetaLine
- **Platform**: Windows 64-bit (``windows/amd64``)
- **Checksums (SHA256)**:
  - ``$zipName``: ``$zipHash``
"@

[System.IO.File]::WriteAllText($NotesPath, ($notes.Replace("`r`n", "`n") + "`n"), (New-Object System.Text.UTF8Encoding($false)))

Write-Host "[package] Done:"
Write-Host "          $ZipPath"
Write-Host "          $SumsPath"
Write-Host "          $NotesPath"
