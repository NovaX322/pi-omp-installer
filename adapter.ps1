# Embedded by the Go executable. No remote PowerShell scripts are executed.
param(
  [ValidateSet('pi','omp')][string]$Product,
  [ValidateSet('install','rollback')][string]$Action = 'install',
  [Parameter(Mandatory)][string]$Root,
  [string]$Version,
  [ValidateSet('official','npmmirror','huawei','tencent','yarn','github','gh-proxy')][string]$Source = 'official',
  [string]$Extensions,
  [string]$TranslationSHA256,
  [ValidateSet('amd64','arm64')][string]$TranslationArch,
  [ValidateSet('native','adapted')][string]$TranslationKind,
  [string]$TranslationFile,
  [string]$TranslationInputSHA256,
  [switch]$AddToPath
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object Text.UTF8Encoding $false
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
if ($PSVersionTable.PSVersion -lt [version]'5.1' -or $env:OS -ne 'Windows_NT') { throw 'Windows PowerShell 5.1+ is required.' }
$productSources = @{ pi = @('official','npmmirror','huawei','tencent','yarn'); omp = @('official','github','gh-proxy') }
if (-not $Product -or $productSources[$Product] -notcontains $Source) { throw 'Unsupported download source for this product.' }
$extensionIDs = @()
if ($Extensions) {
  if ($Product -ne 'pi' -or $Version -ne '1.7.0' -or $Extensions -notmatch '^(context-meter|prompt-checklist)(,(context-meter|prompt-checklist))*$') { throw 'Unsupported Pi extensions selection.' }
  $extensionIDs = @($Extensions.Split(',') | Select-Object -Unique)
}
$Root = [IO.Path]::GetFullPath($Root)
# CMD launchers cannot represent all legal NTFS names safely.
if ($Root -match '[%"!&|<>^\r\n]' -or $Root.StartsWith('\\')) { throw 'Root contains unsupported CMD metacharacters or is a UNC path.' }
$owner = Join-Path $Root '.pi-omp-installer'
if (Test-Path -LiteralPath $Root) {
  if (-not (Test-Path -LiteralPath $owner)) { throw 'Refusing an existing directory without an ownership marker. Choose a new directory.' }
  if ((Get-Content -LiteralPath $owner -Raw).Trim() -ne 'pi-omp-installer-v1') { throw 'Invalid ownership marker.' }
} else {
  New-Item -ItemType Directory -Path $Root | Out-Null
  [IO.File]::WriteAllText($owner, 'pi-omp-installer-v1')
}
# Do not traverse junctions/symlinks in managed storage.
$cursor = Get-Item -LiteralPath $Root
while ($cursor) {
  if ($cursor.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Reparse point in managed path.' }
  $cursor = $cursor.Parent
}
$lock = $null
try {
  $lock = [IO.File]::Open((Join-Path $Root '.install.lock'), 'OpenOrCreate', 'ReadWrite', 'None')
  $productDir = Join-Path $Root $Product
  $bin = Join-Path $Root 'bin'
  New-Item -ItemType Directory -Force -Path $productDir,$bin | Out-Null
  foreach ($entry in Get-ChildItem -LiteralPath $Root -Recurse -Force) {
    if ($entry.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Reparse point in managed storage.' }
  }
  $pointer = Join-Path $productDir 'current.json'
  $prior = $null
  if (Test-Path -LiteralPath $pointer) { $prior = Get-Content -LiteralPath $pointer -Raw | ConvertFrom-Json }

  function Write-AtomicJson($Path, $Value) {
    $tmp = "$Path.$PID.tmp"
    [IO.File]::WriteAllText($tmp, ($Value | ConvertTo-Json -Depth 12), (New-Object Text.UTF8Encoding $false))
    $backup = "$tmp.bak"
    try {
      if (Test-Path -LiteralPath $Path) { [IO.File]::Replace($tmp, $Path, $backup) }
      else { [IO.File]::Move($tmp, $Path) }
    } finally {
      Remove-Item -LiteralPath $tmp,$backup -Force -ErrorAction SilentlyContinue
    }
  }
  function Assert-Https([string]$Url) {
    $u = [uri]$Url
    if (-not $u.IsAbsoluteUri -or $u.Scheme -ne 'https' -or $u.UserInfo) { throw "Not an HTTPS URL: $Url" }
  }
  function Get-Json([string]$Url, [switch]$NoRedirect) {
    Assert-Https $Url
    $options = @{}
    if ($NoRedirect) { $options.MaximumRedirection = 0 }
    Invoke-RestMethod -Uri $Url -TimeoutSec 60 -Headers @{ 'User-Agent' = 'pi-omp-installer/0.1' } @options
  }
  function Get-CheckedFile([string]$Url, [string]$Hash, [string]$Destination, [string[]]$AllowedHosts) {
    if ($Hash -notmatch '^[a-fA-F0-9]{64}$') { throw 'Missing SHA256.' }
    $part = "$Destination.part"
    $response = $null
    try {
      $next = [uri]$Url
      for ($hop = 0; $hop -le 5; $hop++) {
        Assert-Https $next.AbsoluteUri
        if ($next.Port -ne 443 -or $AllowedHosts -notcontains $next.Host) { throw "Redirect outside selected source: $($next.Host)" }
        $req = [Net.HttpWebRequest]::Create($next)
        $req.AllowAutoRedirect = $false
        $req.UserAgent = 'pi-omp-installer'
        $req.Timeout = 45000
        $req.ReadWriteTimeout = 45000
        $response = $req.GetResponse()
        $status = [int]$response.StatusCode
        if ($status -eq 200) { break }
        if ($status -notin @(301,302,303,307,308)) { throw "Unexpected download HTTP status: $status" }
        $location = $response.Headers['Location']
        $response.Close()
        $response = $null
        if (-not $location) { throw 'Download returned an unexpected response.' }
        $next = New-Object Uri($next, $location)
      }
      if (-not $response) { throw 'Too many download redirects.' }
      Write-Host "Downloading from $($next.Host): $($next.AbsolutePath)"
      $inputStream = $response.GetResponseStream()
      $outputStream = [IO.File]::Create($part)
      try {
        $buffer = New-Object byte[] 65536
        $received = 0L
        $reportAt = 0L
        $clock = [Diagnostics.Stopwatch]::StartNew()
        while (($count = $inputStream.Read($buffer, 0, $buffer.Length)) -gt 0) {
          $outputStream.Write($buffer, 0, $count)
          $received += $count
          if ($clock.ElapsedMilliseconds -ge $reportAt) {
            $reportAt = $clock.ElapsedMilliseconds + 1500
            $progressText = '{0:N1} MiB' -f ($received / 1MB)
            if ($response.ContentLength -gt 0) { $progressText += ' / {0:N1} MiB ({1:N0}%)' -f ($response.ContentLength / 1MB), (100 * $received / $response.ContentLength) }
            Write-Host "  $progressText"
          }
        }
        Write-Host ('  Downloaded {0:N1} MiB; verifying SHA-256' -f ($received / 1MB))
      } finally { $outputStream.Dispose(); $inputStream.Dispose() }
      if ((Get-FileHash -LiteralPath $part -Algorithm SHA256).Hash -ne $Hash) { throw 'SHA256 mismatch.' }
      Move-Item -LiteralPath $part -Destination $Destination -Force
    } finally {
      if ($response) { $response.Close() }
      Remove-Item -LiteralPath $part -Force -ErrorAction SilentlyContinue
    }
  }
  function Apply-OmpTranslation([string]$File) {
    if ((Get-FileHash -LiteralPath $File -Algorithm SHA256).Hash -ne $TranslationInputSHA256) { throw 'OMP translation base SHA-256 mismatch.' }
    $patches = [IO.File]::ReadAllText((Join-Path $PSScriptRoot 'omp-zh.json')) | ConvertFrom-Json
    $stream = [IO.File]::Open($File, 'Open', 'ReadWrite', 'None')
    try {
      $reader = New-Object IO.BinaryReader $stream
      $lastEnd = 0L
      foreach ($patch in $patches) {
        $offset = [long]$patch.offset
        if ($patch.from -cnotmatch '^[ -~]+$' -or $patch.to -match '[\x00-\x1f]') { throw 'Invalid OMP translation string.' }
        $from = [Text.Encoding]::ASCII.GetBytes($patch.from)
        $units = [int][Math]::Floor($from.Length / 2)
        if ($offset -lt ($lastEnd + 8) -or $offset -gt ($stream.Length - $from.Length - 1) -or $patch.to.Length -gt $units) { throw 'Invalid OMP translation span.' }
        $stream.Position = $offset - 8
        $length = $reader.ReadUInt32()
        $stream.Position = $offset
        if ($length -ne (2147483648L + $from.Length) -or [Text.Encoding]::ASCII.GetString($reader.ReadBytes($from.Length)) -cne $patch.from -or $reader.ReadByte() -ne 0) { throw 'OMP translation string mismatch.' }
        $stream.Position = $offset - 8
        $bytes = [BitConverter]::GetBytes($units)
        $stream.Write($bytes, 0, $bytes.Length)
        $stream.Position = $offset
        $bytes = [Text.Encoding]::Unicode.GetBytes($patch.to.PadRight($units))
        $stream.Write($bytes, 0, $bytes.Length)
        if ($from.Length % 2) { $stream.WriteByte(0) }
        $lastEnd = $offset + $from.Length
      }
    } finally { $stream.Dispose() }
    if ((Get-FileHash -LiteralPath $File -Algorithm SHA256).Hash -ne $TranslationSHA256) { throw 'OMP translation result SHA-256 mismatch.' }
  }
  function Run-Native([string]$File, [string[]]$Arguments) {
    $old = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try { & $File @Arguments | Out-Host; $code = $LASTEXITCODE } finally { $ErrorActionPreference = $old }
    if ($code -ne 0) { throw "Native process exited $code : $File" }
  }
  function Probe-Version($State) {
    $release = [IO.Path]::GetFullPath((Join-Path $productDir $State.release))
    if (-not $release.StartsWith($productDir + '\', [StringComparison]::OrdinalIgnoreCase)) { throw 'Invalid release pointer.' }
    $old = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try {
      if ($Product -eq 'pi') { $value = & (Join-Path $release 'node\node.exe') (Join-Path $release 'app\node_modules\@earendil-works\pi-coding-agent\dist\bundle\cli.js') --version 2>&1 }
      else { $value = & (Join-Path $release 'omp.exe') --version 2>&1 }
      $code = $LASTEXITCODE
    } finally { $ErrorActionPreference = $old }
    if ($code -ne 0 -or "$value" -notmatch ('(?<!\d)' + [regex]::Escape($State.version) + '(?![\d.])')) { throw "Version check failed: $value" }
    Write-Host "Verified $Product $($State.version)"
  }
  if ($Action -eq 'rollback') {
    if (-not $prior -or -not $prior.previous) { throw 'No previous version available.' }
    $state = [ordered]@{ version = $prior.previous.version; release = $prior.previous.release; translation = $prior.previous.translation; previous = @{ version = $prior.version; release = $prior.release; translation = $prior.translation } }
    Probe-Version $state
    Write-AtomicJson $pointer $state
    Write-Host 'Rollback complete.'
    return
  }
  if ($Version -notmatch '^\d+\.\d+\.\d+$') { throw 'An exact stable version is required.' }
  $arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
  $nodeArch = switch ($arch) { 'AMD64' { 'x64' } 'ARM64' { 'arm64' } default { throw 'Only x64/ARM64 Windows is supported.' } }
  if ($TranslationSHA256) {
    if ($TranslationSHA256 -cnotmatch '^[a-f0-9]{64}$' -or $TranslationArch -ne $arch -or -not $TranslationKind) { throw 'Invalid translation descriptor for this machine.' }
    if ($TranslationInputSHA256 -cnotmatch '^[a-f0-9]{64}$') { throw 'Missing translation base checksum.' }
    if ($Product -eq 'pi' -and $TranslationFile -cnotmatch '^dist/bundle/chunks/chunk-[A-Z0-9]+\.js$') { throw 'Invalid Pi translation descriptor.' }
    if ($Product -eq 'omp' -and $TranslationFile -cne 'omp.exe') { throw 'Invalid OMP translation descriptor.' }
  }
  $stageName = 'releases\' + $Version + '-' + [guid]::NewGuid().ToString('N').Substring(0, 8)
  $stage = Join-Path $productDir $stageName
  New-Item -ItemType Directory -Force -Path $stage | Out-Null
  try {
    if ($Product -eq 'omp') {
      $target = if ($nodeArch -eq 'x64') { 'windows-x86_64' } else { 'windows-arm64' }
      $build = Get-Json "https://build.stencil.so/api/products/omp/versions/$Version/$target" -NoRedirect
      $mirrorName = if ($nodeArch -eq 'x64') { 'omp-windows-x64.exe' } else { 'omp-windows-arm64.exe' }
      if ($build.build.version -ne $Version -or $build.file.name -ne $mirrorName -or $build.file.sha256 -notmatch '^[a-fA-F0-9]{64}$') { throw 'Invalid OMP artifact metadata.' }
      if ($TranslationSHA256 -and $build.file.sha256 -ne $TranslationInputSHA256) { throw 'OMP metadata does not match the translation base checksum.' }
      $github = "https://github.com/can1357/oh-my-pi/releases/download/v$Version/$mirrorName"
      switch ($Source) {
        'github' {
          $url = $github
          $hosts = @('github.com','release-assets.githubusercontent.com','objects.githubusercontent.com')
        }
        'gh-proxy' {
          $url = "https://gh-proxy.org/$github"
          $hosts = @('gh-proxy.org')
          Write-Host 'Using GH-Proxy (public relay); verifying against the upstream Stencil SHA-256.'
        }
        'official' {
          $url = $build.download
          $hosts = @(([uri]$url).Host)
        }
      }
      $exe = Join-Path $stage 'omp.exe'
      Get-CheckedFile $url $build.file.sha256 $exe $hosts
      if ($TranslationSHA256) { Apply-OmpTranslation $exe }
    } else {
      # Use a local portable Node even if the machine has Node, to avoid changing it.
      $dist = 'https://nodejs.org/dist/latest-v22.x'
      $sums = (Invoke-WebRequest -UseBasicParsing "$dist/SHASUMS256.txt" -TimeoutSec 60).Content
      $match = [regex]::Match($sums, "(?m)^([a-f0-9]{64})\s+(node-v[^\s]+-win-$nodeArch\.zip)\r?$")
      if (-not $match.Success) { throw 'No matching Node distribution.' }
      $zip = Join-Path $stage 'node.zip'
      Get-CheckedFile "$dist/$($match.Groups[2].Value)" $match.Groups[1].Value $zip @('nodejs.org')
      $unpack = Join-Path $stage 'unpack'
      Expand-Archive -LiteralPath $zip -DestinationPath $unpack
      $extracted = Join-Path $unpack ($match.Groups[2].Value -replace '\.zip$','')
      Move-Item -LiteralPath $extracted -Destination (Join-Path $stage 'node')
      Remove-Item -LiteralPath $unpack -Force
      Remove-Item -LiteralPath $zip -Force
      $node = Join-Path $stage 'node\node.exe'
      $nv = (& $node --version).TrimStart('v')
      if ([version]$nv -lt [version]'22.19.0') { throw 'Node 22.19+ required.' }
      $app = Join-Path $stage 'app'
      New-Item -ItemType Directory -Path $app | Out-Null
      $base = "https://pi.dev/api/installer/releases/$Version"
      Invoke-WebRequest -UseBasicParsing $base -OutFile (Join-Path $app 'release.json') -TimeoutSec 60
      foreach ($name in @('package.json','package-lock.json')) {
        Invoke-WebRequest -UseBasicParsing "$base/$name" -OutFile (Join-Path $app $name) -TimeoutSec 60
      }
      $pkg = Get-Content -LiteralPath (Join-Path $app 'package.json') -Raw | ConvertFrom-Json
      if ($pkg.version -ne $Version -or $pkg.dependencies.'@earendil-works/pi-coding-agent' -ne $Version) { throw 'Pi package version mismatch.' }
      Run-Native $node @((Join-Path $PSScriptRoot 'stage-npm.cjs'), $app, $Version, $Source)
      Push-Location $app
      $oldPath = $env:Path
      try {
        $env:Path = (Join-Path $stage 'node') + ';' + $env:Path
        Run-Native $node @((Join-Path $stage 'node\node_modules\npm\bin\npm-cli.js'), 'ci', '--offline', '--ignore-scripts', '--no-audit', '--no-fund', ('--cache=' + (Join-Path $stage 'npm-cache')))
      } finally { $env:Path = $oldPath; Pop-Location }
      Remove-Item -LiteralPath (Join-Path $app 'packages'),(Join-Path $stage 'npm-cache') -Recurse -Force
      if ($TranslationSHA256) {
        $packageDir = Join-Path $app 'node_modules\@earendil-works\pi-coding-agent'
        $chunk = Join-Path $packageDir $TranslationFile
        Run-Native $node @((Join-Path $PSScriptRoot 'apply-pi.cjs'), $chunk, (Join-Path $PSScriptRoot 'pi-zh.json'), $TranslationInputSHA256, $TranslationSHA256)
        Run-Native $node @('--check', $chunk)
      }
      if ($extensionIDs.Count) {
        $extensionsDir = Join-Path $stage 'extensions'
        New-Item -ItemType Directory -Path $extensionsDir | Out-Null
        foreach ($id in $extensionIDs) { Copy-Item -LiteralPath (Join-Path $PSScriptRoot "$id.mjs") -Destination $extensionsDir }
      }
      # Install portable Bash only when it cannot be found. Never edit user settings.
      $bash = Join-Path $env:ProgramFiles 'Git\bin\bash.exe'
      if (-not (Test-Path -LiteralPath $bash)) {
        $git = Get-Json 'https://api.github.com/repos/git-for-windows/git/releases/latest'
        $suffix = if ($nodeArch -eq 'x64') { '64-bit.7z.exe' } else { 'arm64.7z.exe' }
        $asset = $git.assets | Where-Object { $_.name -like "PortableGit-*$suffix" } | Select-Object -First 1
        if (-not $asset -or $asset.digest -notmatch '^sha256:([a-f0-9]{64})$') { throw 'No verified PortableGit asset.' }
        $gitHash = $Matches[1]
        $sfx = Join-Path $stage 'git.7z.exe'
        Get-CheckedFile $asset.browser_download_url $gitHash $sfx @('github.com','release-assets.githubusercontent.com','objects.githubusercontent.com')
        $gitDir = Join-Path $stage 'git'
        $p = Start-Process -FilePath $sfx -ArgumentList @('-y', "-o`"$gitDir`"") -Wait -PassThru
        if ($p.ExitCode -ne 0 -or -not (Test-Path -LiteralPath (Join-Path $gitDir 'bin\bash.exe'))) { throw 'PortableGit extraction failed.' }
        Remove-Item -LiteralPath $sfx -Force
      }
    }
    $state = [ordered]@{ version = $Version; release = $stageName; translation = $null; previous = $null }
    if ($TranslationSHA256) { $state.translation = @{ language = 'zh-CN'; kind = $TranslationKind; sha256 = $TranslationSHA256 } }
    if ($prior) { $state.previous = @{ version = $prior.version; release = $prior.release; translation = $prior.translation } }
    Probe-Version $state
    # Same launcher works across all version-pointer updates, including rollback.
    $launcher = Join-Path $bin "$Product.cmd"
    $relative = '%~dp0..\' + $Product + '\current.json'
    $js = @'
const fs = require('fs'), path = require('path'), cp = require('child_process');
const dir = path.join(__dirname, '..', 'pi');
const s = JSON.parse(fs.readFileSync(path.join(dir, 'current.json'), 'utf8'));
const r = path.resolve(dir, s.release);
if (!r.startsWith(dir + path.sep)) throw new Error('Invalid release pointer');
const env = {...process.env};
const bins = [path.join(r, 'node'), path.join(r, 'git', 'bin'), path.join(r, 'git', 'cmd')];
env.PATH = bins.join(path.delimiter) + path.delimiter + (env.PATH || '');
const bundled = ['context-meter', 'prompt-checklist'].flatMap(id => {
  const file = path.join(r, 'extensions', id + '.mjs');
  return fs.existsSync(file) ? ['--extension', file] : [];
});
const cli = path.join(r, 'app', 'node_modules', '@earendil-works', 'pi-coding-agent', 'dist', 'bundle', 'cli.js');
const p = cp.spawnSync(path.join(r, 'node', 'node.exe'), [cli, ...bundled, ...process.argv.slice(2)], {stdio:'inherit',env});
if(p.error) {console.error(p.error.message); process.exit(1);} process.exit(p.status === null ? 1 : p.status);
'@
    if ($Product -eq 'pi') {
      [IO.File]::WriteAllText((Join-Path $bin 'pi-launcher.cjs'), $js, (New-Object Text.UTF8Encoding $false))
      # Node bootstrap is a fixed version-local executable; launcher then resolves current.json.
      $body = "@echo off`r`nsetlocal`r`n`"%~dp0..\pi\$stageName\node\node.exe`" `"%~dp0pi-launcher.cjs`" %*`r`nexit /b %errorlevel%`r`n"
    } else {
      # PowerShell resolves the version pointer; forward arguments without interpolation.
      $ompLaunch = @'
param([Parameter(ValueFromRemainingArguments=$true)][string[]]$Rest)
$ErrorActionPreference = 'Stop'
$dir = Join-Path $PSScriptRoot '..\omp'
$s = Get-Content -LiteralPath (Join-Path $dir 'current.json') -Raw | ConvertFrom-Json
$r = [IO.Path]::GetFullPath((Join-Path $dir $s.release))
if (-not $r.StartsWith([IO.Path]::GetFullPath($dir) + '\', [StringComparison]::OrdinalIgnoreCase)) { throw 'Invalid release pointer.' }
& (Join-Path $r 'omp.exe') @Rest
exit $LASTEXITCODE
'@
      [IO.File]::WriteAllText((Join-Path $bin 'omp-launcher.ps1'), $ompLaunch)
      $body = "@echo off`r`npowershell.exe -NoProfile -ExecutionPolicy Bypass -File `"%~dp0omp-launcher.ps1`" %*`r`nexit /b %errorlevel%`r`n"
    }
    [IO.File]::WriteAllText($launcher, $body)
    Write-AtomicJson $pointer $state
  } catch {
    # Staged failures cannot change the current version. Keep artifacts for diagnostics.
    Write-Warning "Uncommitted stage retained at $stage"
    throw
  }
  if ($AddToPath) {
    $up = [Environment]::GetEnvironmentVariable('Path','User')
    $entries = @($up -split ';' | Where-Object { $_ })
    if (-not ($entries | Where-Object { $_.TrimEnd('\') -ieq $bin.TrimEnd('\') })) {
      [Environment]::SetEnvironmentVariable('Path', (($entries + $bin) -join ';'), 'User')
    }
  }
  Write-Host "Installed $Product $Version. Launcher: $launcher"
  $active = Get-Command $Product -ErrorAction SilentlyContinue | Select-Object -First 1
  if ($active -and $active.Source -ne $launcher) { Write-Warning "Existing command still wins: $($active.Source). Use the absolute launcher path or review PATH manually." }
} finally { if ($lock) { $lock.Dispose() } }
