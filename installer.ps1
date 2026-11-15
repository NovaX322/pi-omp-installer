[CmdletBinding()]
param(
  [ValidateSet('pi', 'omp')]
  [string]$Product,
  [ValidateSet('stable')]
  [string]$Channel,
  [switch]$Yes,
  [switch]$DryRun
)

$ErrorActionPreference = 'Stop'
$PiInstallerUrl = 'https://pi.dev/install.ps1'
$OmpInstallerUrl = 'https://omp.sh/install.ps1'

function Write-Title {
  Write-Host ''
  Write-Host 'Pi / OMP Windows Installer' -ForegroundColor Cyan
  Write-Host 'Official installers only; no project files are changed.' -ForegroundColor DarkGray
  Write-Host ''
}

function Test-WindowsHost {
  if ($env:OS -ne 'Windows_NT') {
    throw 'This installer supports Windows only.'
  }

  $arch = $env:PROCESSOR_ARCHITEW6432
  if (-not $arch) { $arch = $env:PROCESSOR_ARCHITECTURE }
  if ($arch -notin @('AMD64', 'ARM64')) {
    throw "Unsupported architecture: $arch. Supported architectures are AMD64 and ARM64."
  }

  $psVersion = $PSVersionTable.PSVersion
  if ($psVersion -lt [version]'5.1') {
    throw "Windows PowerShell 5.1 or newer is required. Found $psVersion."
  }

  [pscustomobject]@{
    Architecture = $arch
    PowerShell = $psVersion.ToString()
    User = [Environment]::UserName
  }
}

function Test-Url {
  param([Parameter(Mandatory)][string]$Url)

  try {
    $response = Invoke-WebRequest -Uri $Url -Method Get -MaximumRedirection 5 -TimeoutSec 15 -UseBasicParsing
    return $response.StatusCode -ge 200 -and $response.StatusCode -lt 400
  } catch {
    return $false
  }
}

function Read-Product {
  while ($true) {
    $answer = Read-Host 'Select product: [1] Pi  [2] OMP  [q] Quit'
    switch ($answer.Trim().ToLowerInvariant()) {
      '1' { return 'pi' }
      'pi' { return 'pi' }
      '2' { return 'omp' }
      'omp' { return 'omp' }
      'q' { return $null }
      default { Write-Host 'Enter 1, 2, or q.' -ForegroundColor Yellow }
    }
  }
}

function Read-Channel {
  Write-Host ''
  Write-Host 'Release channel:'
  Write-Host '  [1] stable (the only channel supported by this MVP)'
  $answer = Read-Host 'Select [1]'
  if ([string]::IsNullOrWhiteSpace($answer) -or $answer.Trim() -eq '1' -or $answer.Trim().ToLowerInvariant() -eq 'stable') {
    return 'stable'
  }
  throw 'Only the stable channel is supported by this MVP.'
}

function Read-Mirror {
  Write-Host ''
  Write-Host 'Download source: [1] official  [2] mirror (not enabled)'
  $answer = Read-Host 'Select [1]'
  if ([string]::IsNullOrWhiteSpace($answer) -or $answer.Trim() -eq '1') {
    return 'official'
  }
  throw 'Mirror sources are not enabled. The MVP only allows verifiable official sources.'
}

function Confirm-Plan {
  param(
    [Parameter(Mandatory)][string]$ProductName,
    [Parameter(Mandatory)][string]$ChannelName,
    [Parameter(Mandatory)][string]$SourceName,
    [Parameter(Mandatory)][pscustomobject]$HostInfo
  )

  Write-Host ''
  Write-Host 'Install plan:' -ForegroundColor Cyan
  Write-Host "  Product:      $ProductName"
  Write-Host "  Channel:      $ChannelName"
  Write-Host "  Source:       $SourceName"
  Write-Host "  Architecture: $($HostInfo.Architecture)"
  Write-Host "  PowerShell:   $($HostInfo.PowerShell)"
  Write-Host '  Privileges:   current user; administrator elevation is not requested'
  Write-Host ''

  if ($Yes) { return $true }
  $answer = Read-Host 'Continue? [y/N]'
  return $answer.Trim().ToLowerInvariant() -in @('y', 'yes')
}

function Invoke-OfficialInstaller {
  param([Parameter(Mandatory)][string]$ProductName)

  $url = if ($ProductName -eq 'pi') { $PiInstallerUrl } else { $OmpInstallerUrl }
  Write-Host "Fetching official installer: $url" -ForegroundColor DarkGray

  if ($DryRun) {
    Write-Host '[dry-run] The official installer would be executed here.' -ForegroundColor Yellow
    return
  }

  $scriptText = Invoke-RestMethod -Uri $url -TimeoutSec 60
  if ([string]::IsNullOrWhiteSpace($scriptText)) {
    throw 'The official installer returned empty content.'
  }

  Write-Host 'Official installer fetched; starting it.' -ForegroundColor Green
  & ([scriptblock]::Create([string]$scriptText))
  if ($LASTEXITCODE -and $LASTEXITCODE -ne 0) {
    throw "Official installer exit code: $LASTEXITCODE"
  }
}

try {
  Write-Title
  $hostInfo = Test-WindowsHost

  if (-not $Product) { $Product = Read-Product }
  if (-not $Product) {
    Write-Host 'Cancelled.'
    exit 0
  }

  $selectedUrl = if ($Product -eq 'pi') { $PiInstallerUrl } else { $OmpInstallerUrl }
  if (-not (Test-Url -Url $selectedUrl)) {
    throw "Cannot access the $Product official installer: $selectedUrl. Check the network, proxy, or enterprise firewall."
  }

  if (-not $Channel) {
    $Channel = if ($DryRun) { 'stable' } else { Read-Channel }
  }
  $source = if ($DryRun) { 'official' } else { Read-Mirror }

  if (-not (Confirm-Plan -ProductName $Product -ChannelName $Channel -SourceName $source -HostInfo $hostInfo)) {
    Write-Host 'Cancelled.'
    exit 0
  }

  Invoke-OfficialInstaller -ProductName $Product
  Write-Host ''
  Write-Host "[OK] $Product installation flow completed. Reopen the terminal and run '$Product --version'." -ForegroundColor Green
  exit 0
} catch {
  Write-Host "[ERROR] $($_.Exception.Message)" -ForegroundColor Red
  exit 1
}
