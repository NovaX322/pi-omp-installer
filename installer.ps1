# Thin bootstrap: downloads a compiled installer and verifies release SHA256.
# Prefer downloading and reviewing this file before executing it.
param(
  [ValidateSet('pi','omp','both')][string]$Product,
  [string]$Version = 'latest',
  [string]$Root,
  [string]$Lang,
  [ValidateSet('install','rollback','status')][string]$Action = 'install',
  [switch]$Yes,
  [switch]$DryRun,
  [switch]$AddToPath,
  [switch]$Translated,
  [switch]$Plain,
  [ValidateSet('official','npmmirror','huawei','tencent','yarn')][string]$PiSource,
  [ValidateSet('official','github','gh-proxy')][string]$OmpSource,
  [string]$PiExtensions,
  [ValidateSet('original','compatible','adapted')][string]$PiLanguage,
  [ValidateSet('original','compatible','adapted')][string]$OmpLanguage
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
if ($env:OS -ne 'Windows_NT' -or $PSVersionTable.PSVersion -lt [version]'5.1') { throw 'Windows PowerShell 5.1+ required.' }
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$release = '0.4.0'
$arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
$target = switch ($arch) { 'AMD64' { 'amd64' } 'ARM64' { 'arm64' } default { throw 'Only Windows x64/ARM64 supported.' } }
$name = "pi-omp-installer-windows-$target.exe"
$local = Join-Path $PSScriptRoot "dist\$name"
$temporary = $null
try {
  if (Test-Path -LiteralPath $local) {
    # Local build path is explicit trust of the local checkout, not remote trust.
    $exe = $local
  } else {
    $temporary = Join-Path ([IO.Path]::GetTempPath()) ('pi-omp-bootstrap-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $temporary | Out-Null
    $base = "https://github.com/NovaX322/pi-omp-installer/releases/download/v$release"
    $manifestPath = Join-Path $temporary 'SHA256SUMS'
    Invoke-WebRequest -UseBasicParsing "$base/SHA256SUMS" -OutFile $manifestPath -TimeoutSec 60
    $manifest = [IO.File]::ReadAllText($manifestPath)
    function Get-ReleaseHash([string]$FileName) {
      $match = [regex]::Match($manifest, ('(?m)^([a-fA-F0-9]{64}) [ *]' + [regex]::Escape($FileName) + '\r?$'))
      if (-not $match.Success) { throw "Release checksum missing: $FileName" }
      return $match.Groups[1].Value
    }
    $expected = Get-ReleaseHash $name
    $exe = Join-Path $temporary $name
    try {
      Invoke-WebRequest -UseBasicParsing "$base/$name" -OutFile $exe -TimeoutSec 45
    } catch {
      Write-Warning 'Direct download failed. Trying the portable ZIP.'
      $zipName = "pi-omp-installer-v$release-portable.zip"
      $zipHash = Get-ReleaseHash $zipName
      $zip = Join-Path $temporary $zipName
      Invoke-WebRequest -UseBasicParsing "$base/$zipName" -OutFile $zip -TimeoutSec 120
      if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $zipHash) { throw 'Portable ZIP SHA256 mismatch.' }
      Expand-Archive -LiteralPath $zip -DestinationPath (Join-Path $temporary 'bundle')
      $exe = Join-Path $temporary "bundle\dist\$name"
    }
    if ((Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash -ne $expected) { throw 'Release SHA256 mismatch.' }
  }
  if (-not $Lang) {
    $Lang = if ($env:PI_INSTALLER_LANG) { $env:PI_INSTALLER_LANG } else { [Globalization.CultureInfo]::CurrentUICulture.Name }
  }
  $a = @('--version', $Version, '--lang', $Lang, '--action', $Action)
  if ($Product) { $a += @('--product', $Product) }
  if ($Root) { $a += @('--root', $Root) }
  if ($Yes) { $a += '--yes' }
  if ($DryRun) { $a += '--dry-run' }
  if ($AddToPath) { $a += '--add-to-path' }
  if ($Translated) { $a += '--translated' }
  if ($Plain) { $a += '--plain' }
  if ($PiSource) { $a += @('--pi-source', $PiSource) }
  if ($OmpSource) { $a += @('--omp-source', $OmpSource) }
  if ($PiExtensions) { $a += @('--pi-extensions', $PiExtensions) }
  if ($PiLanguage) { $a += @('--pi-language', $PiLanguage) }
  if ($OmpLanguage) { $a += @('--omp-language', $OmpLanguage) }
  & $exe @a
  if ($LASTEXITCODE -ne 0) { throw "Installer exited $LASTEXITCODE" }
} finally { if ($temporary) { Remove-Item -LiteralPath $temporary -Recurse -Force -ErrorAction SilentlyContinue } }
