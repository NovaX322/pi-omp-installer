const repository = 'https://github.com/NovaX322/pi-omp-installer';
const release = 'v0.3.0';
const origin = 'https://pi.103322.xyz';
const releasePath = `/downloads/${release}/`;
const downloads = `${origin}${releasePath}`;
const command = `powershell -nop -c "irm ${origin}/i|iex"`;

const amd64Name = 'pi-omp-installer-windows-amd64.exe';
const arm64Name = 'pi-omp-installer-windows-arm64.exe';
const zipName = `pi-omp-installer-${release}-portable.zip`;
const releases = new Map([
  ['v0.1.0', new Map([
    [amd64Name, '8c3f0cc9163ca3f5d05bba3c7df3dbe890860f18c38fcff72957b8704463bc30'],
    [arm64Name, 'b29f6d2da1ca92caa96da86b24cdc8ee26a3cd3c30f6210c38871458fa1414e7'],
    ['pi-omp-installer-v0.1.0-portable.zip', 'f1d71e93ee5d291970586b1cf31ed951ad52555780521e1e5823911c06a8637a'],
    ['SHA256SUMS', 'ee37c9b8585c798702ff41c22e4dfd794518dcb29df531b6061be1fe674b8ade'],
  ])],
  ['v0.2.0', new Map([
    [amd64Name, '6895e81f0afd5b42002445c8879f73a425f1d307e896fe4e0dc74a3a27ec0538'],
    [arm64Name, '4d1a965bbdacf6b3311e701f610d2dcbf8c05b4e4a02ad004ac4ad3aa0911c5f'],
    ['pi-omp-installer-v0.2.0-portable.zip', 'b4a2db8b04305347770770cf78958b75767f40ed5ba2bf897a3a490a1e333747'],
    ['SHA256SUMS', 'a742bb393e8b4cd24789ce46ac90eb1b1901a9a8608f0e678be24884f902bc1f'],
  ])],
  ['v0.3.0', new Map([
    [amd64Name, 'd78669e96978d9b7efae883e8bb03601e0aa1962e6b96e5acb6835ec322fe86a'],
    [arm64Name, 'de628bf8536579487220d2121bada4f0708a3ba5e75c07e10e80192c59bed57d'],
    ['pi-omp-installer-v0.3.0-portable.zip', '4e04a6e189f6a26551ccb9ce761383f51be1e1da28bf4556fd44544e77d41d27'],
    ['SHA256SUMS', '3fbf55be69a1902edacca8f671af7ce3e6ffa50a34a513b22450783d85482e4e'],
  ])],
]);
const assets = releases.get(release);

const wrapper = `# Download the pinned release from the installer's distribution domain.
& {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue'
  [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
  $arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
  switch ($arch) {
    'AMD64' { $name = '${amd64Name}'; $expected = '${assets.get(amd64Name)}' }
    'ARM64' { $name = '${arm64Name}'; $expected = '${assets.get(arm64Name)}' }
    default { throw 'Only Windows x64 and ARM64 are supported.' }
  }
  $folder = Join-Path ([IO.Path]::GetTempPath()) ('pi-omp-entry-' + [guid]::NewGuid().ToString('N'))
  New-Item -ItemType Directory -Path $folder | Out-Null
  try {
    Write-Host 'Downloading Pi / OMP installer...'
    $exe = Join-Path $folder $name
    try {
      Invoke-WebRequest -UseBasicParsing ('${downloads}' + $name) -OutFile $exe -TimeoutSec 90
    } catch {
      Write-Warning 'Installer download failed. Trying the portable ZIP.'
      $zip = Join-Path $folder '${zipName}'
      Invoke-WebRequest -UseBasicParsing '${downloads}${zipName}' -OutFile $zip -TimeoutSec 120
      if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne '${assets.get(zipName)}') {
        throw 'Portable ZIP SHA256 mismatch.'
      }
      $bundle = Join-Path $folder 'bundle'
      Expand-Archive -LiteralPath $zip -DestinationPath $bundle
      $exe = Join-Path (Join-Path $bundle 'dist') $name
    }
    if ((Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash -ne $expected) {
      throw 'Installer SHA256 mismatch.'
    }
    $lang = if ($env:PI_INSTALLER_LANG) { $env:PI_INSTALLER_LANG } else { [Globalization.CultureInfo]::CurrentUICulture.Name }
    & $exe --lang $lang --add-to-path
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
  } finally {
    Remove-Item -LiteralPath $folder -Recurse -Force -ErrorAction SilentlyContinue
  }
}
`;

const preview = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Pi / OMP Windows 安装器</title>
  <style>
    :root { color-scheme: light dark; font: 100%/1.65 system-ui, sans-serif; }
    body { max-width: 42rem; margin: 12vh auto 3rem; padding: 0 1.5rem; }
    h1 { line-height: 1.15; }
    a { color: LinkText; }
    pre { padding: 1rem; border: 1px solid GrayText; white-space: pre-wrap; overflow-wrap: anywhere; }
    button { padding: .4em .8em; font: inherit; }
  </style>
</head>
<body>
  <main>
    <h1>Pi / OMP Windows 安装器</h1>
    <p>在 Windows 命令提示符（CMD）粘贴这条命令并按回车。安装器和依赖会自动获取。</p>
    <pre><code id="command">${command.replaceAll('&', '&amp;')}</code></pre>
    <button id="copy" type="button" hidden>复制命令</button> <span id="copy-status" role="status"></span>
    <p>用 ↑ / ↓ 和 Enter 选择产品，留空采用默认安装目录。为 Pi 和 OMP 分别选择原文或简体中文方案。根据测速结果确认下载源，可按 Space 选装 Pi 扩展。在确认页选择「开始安装」。完成后打开新的终端，运行 <code>pi</code> 或 <code>omp</code>。</p>
    <details>
      <summary>手动安装</summary>
      <p><a href="${downloads}${zipName}">便携 ZIP</a> · <a href="${downloads}SHA256SUMS">SHA-256</a> · <a href="${repository}/releases/tag/${release}">发布说明</a></p>
    </details>
  </main>
  <script>
    const copy = document.getElementById('copy');
    const status = document.getElementById('copy-status');
    if (navigator.clipboard) {
      copy.hidden = false;
      copy.addEventListener('click', async () => {
        try {
          await navigator.clipboard.writeText(document.getElementById('command').textContent);
          status.textContent = '已复制';
        } catch {
          status.textContent = '请选中命令并手动复制';
        }
      });
    }
  </script>
</body>
</html>`;

export default {
  async fetch(request, env) {
    const { pathname } = new URL(request.url);
    const headers = new Headers({
      'Cache-Control': 'no-store',
      'Content-Type': 'text/plain; charset=utf-8',
      'X-Content-Type-Options': 'nosniff',
    });
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      headers.set('Allow', 'GET, HEAD');
      return new Response('Method not allowed', { status: 405, headers });
    }
    const head = request.method === 'HEAD';
    if (pathname === '/healthz') {
      headers.set('Content-Type', 'application/json; charset=utf-8');
      return new Response(head ? null : JSON.stringify({ service: 'pi-omp-installer', status: 'ok' }), { headers });
    }
    if (pathname === '/i') {
      return new Response(head ? null : wrapper, { headers });
    }
    if (pathname === '/install.ps1') {
      headers.set('Location', `${repository}/releases/download/${release}/installer.ps1`);
      return new Response(null, { status: 302, headers });
    }
    if (pathname.startsWith('/downloads/')) {
      const [, , version, name, extra] = pathname.split('/');
      const sha256 = releases.get(version)?.get(name);
      if (!sha256 || extra !== undefined) return new Response(head ? null : 'Not found', { status: 404, headers });
      const key = `${version}/${name}`;
      const asset = head ? await env.RELEASES.head(key) : await env.RELEASES.get(key);
      if (!asset || asset.customMetadata?.sha256 !== sha256) {
        if (asset?.body) await asset.body.cancel();
        return new Response(head ? null : 'Release asset unavailable', { status: 503, headers });
      }
      headers.set('Cache-Control', 'public, max-age=31536000, immutable');
      headers.set('Content-Length', String(asset.size));
      headers.set('ETag', `"${sha256}"`);
      if (name !== 'SHA256SUMS') {
        headers.set('Content-Type', 'application/octet-stream');
        headers.set('Content-Disposition', `attachment; filename="${name}"`);
      }
      return new Response(head ? null : asset.body, { headers });
    }
    if (pathname !== '/') return new Response(head ? null : 'Not found', { status: 404, headers });
    headers.set('Content-Type', 'text/html; charset=utf-8');
    return new Response(head ? null : preview, { headers });
  },
};
