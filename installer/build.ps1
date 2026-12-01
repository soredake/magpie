<#
.SYNOPSIS
  Builds the magpie Windows installer with Inno Setup.

.DESCRIPTION
  Compiles installer\magpie.iss around dist\magpie-windows-<arch>.exe into
  dist\magpie-<version>-windows-<arch>-setup.exe. The exe comes from
  `make release-windows`; this script only wraps it.

.EXAMPLE
  .\installer\build.ps1
  .\installer\build.ps1 -Arch arm64 -Version 0.1.5301
#>
param(
  [ValidateSet('amd64', 'arm64')]
  [string]$Arch = 'amd64',

  # Defaults to `git describe`, with the leading v dropped.
  [string]$Version = '',

  # ISCC.exe, when it is not on PATH or in the usual per-user folder.
  [string]$Iscc = ''
)

$ErrorActionPreference = 'Stop'
$installerDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$root = Split-Path -Parent $installerDir
$exe = Join-Path $root "dist\magpie-windows-$Arch.exe"

if (-not $Version) {
  $Version = (& git -C $root describe --tags --always --dirty 2>$null)
  if (-not $Version) { $Version = 'dev' }
  $Version = $Version.Trim() -replace '^v', ''
}
if (-not (Test-Path -LiteralPath $exe)) {
  throw "No $exe. Build it first with: make release-windows (from the repo root)."
}

# VersionInfoVersion must be four numbers; 0.1.5301 and a dev build both fit.
$numeric = $Version -replace '[^0-9.].*$', ''
$parts = @($numeric.Split('.') | Where-Object { $_ -ne '' })
if ($parts.Count -eq 0 -or $parts.Count -gt 4) { $parts = @() }
while ($parts.Count -lt 4) { $parts += '0' }
$versionInfo = $parts -join '.'

if (-not $Iscc) {
  $onPath = Get-Command ISCC.exe -ErrorAction SilentlyContinue
  if ($onPath) {
    $Iscc = $onPath.Source
  } else {
    $candidates = @(
      (Join-Path $env:LOCALAPPDATA 'Programs\Inno Setup 6\ISCC.exe'),
      (Join-Path ${env:ProgramFiles(x86)} 'Inno Setup 6\ISCC.exe'),
      (Join-Path $env:ProgramFiles 'Inno Setup 6\ISCC.exe')
    )
    $Iscc = $candidates | Where-Object { $_ -and (Test-Path -LiteralPath $_) } | Select-Object -First 1
  }
}
if (-not $Iscc) {
  throw 'ISCC.exe not found: install Inno Setup 6 (winget install JRSoftware.InnoSetup) or pass -Iscc.'
}

& $Iscc "/DMyAppVersion=$Version" "/DMyVersionInfo=$versionInfo" "/DMyArch=$Arch" (Join-Path $installerDir 'magpie.iss')
if ($LASTEXITCODE -ne 0) { throw "ISCC failed with exit code $LASTEXITCODE" }
