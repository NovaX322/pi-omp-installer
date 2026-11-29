const repository = 'https://github.com/NovaX322/pi-omp-installer';
const release = 'v0.4.0';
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
  ['v0.4.0', new Map([
    ['pi-omp-installer-windows-amd64.exe', '88c569642fe595988d365fd888964d5504292679ce0c4cab547976082233ae6e'],
    ['pi-omp-installer-windows-arm64.exe', 'af3e419df5173e4736ba18e27499a2fdfdcf7c68e122d36eac02a99ce018066d'],
    ['pi-omp-installer-v0.4.0-portable.zip', 'b3681edbcba4bc26e9790f9fbddb281fa13bf186807462c5148d2d3c4295f998'],
    ['SHA256SUMS', '1f4cdc68c55c833efaed68dfbdaecc38872542a051014563e6b806ab382785ec'],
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
  <meta name="theme-color" content="#090e1c">
  <meta name="description" content="在 Windows 上用一行命令安装 Pi、OMP 或两者。实测下载速度，手动选择下载源。">
  <title>Pi / OMP Windows 安装器</title>
  <style>
    :root {
      color-scheme: dark;
      font: 100%/1.65 system-ui, "Microsoft YaHei UI", sans-serif;
      --muted: #b9c7dc;
      --cyan: #a5efff;
      --edge: rgb(180 210 255 / .23);
      --mono: "Cascadia Mono", Consolas, monospace;
    }
    *, *::before, *::after { box-sizing: border-box; }
    body {
      min-height: 100vh;
      margin: 0;
      color: #f2f6ff;
      background:
        linear-gradient(rgb(165 189 255 / .056) 1px, transparent 1px) 0 0 / 48px 48px,
        linear-gradient(90deg, rgb(165 189 255 / .056) 1px, transparent 1px) 0 0 / 48px 48px,
        radial-gradient(ellipse at 17% 6%, #123b54, transparent 55%),
        radial-gradient(ellipse at 92% 38%, #2d285e, transparent 55%), #090e1c;
    }
    .shell { width: min(64rem, calc(100% - 3rem)); margin-inline: auto; }
    header, footer, .terminal-bar, .actions { display: flex; align-items: center; gap: .55rem 1rem; }
    header, footer { justify-content: space-between; flex-wrap: wrap; }
    header { padding-block: 1rem; border-bottom: 1px solid var(--edge); }
    .brand { color: var(--cyan); font: 700 .9rem/1.3 var(--mono); }
    nav { display: flex; flex-wrap: wrap; gap: 0 1.15rem; }
    a { padding-block: .55rem; color: var(--cyan); text-underline-offset: .25em; }
    a:hover { color: #fff; }
    :focus-visible { outline: 2px solid #adf5ff; outline-offset: 4px; border-radius: 3px; }
    main { padding-block: clamp(2.75rem, 7vw, 6rem) 1.75rem; }
    .hero { max-width: 47rem; }
    .platform { margin: 0 0 1rem; color: var(--cyan); font: 700 .78rem/1.4 var(--mono); letter-spacing: .08em; }
    h1 { margin: 0; font-size: clamp(3.25rem, 10vw, 6.5rem); line-height: .98; letter-spacing: -.07em; }
    h1 span { color: var(--cyan); }
    .intro { margin: 1.05rem 0 1.75rem; color: var(--muted); font-size: clamp(1rem, 3vw, 1.23rem); }
    .terminal, .guide { border: 1px solid var(--edge); border-radius: 1rem; background: #17213a; }
    @supports (backdrop-filter: blur(16px)) {
      .terminal, .guide { background: rgb(18 26 50 / .78); backdrop-filter: blur(16px) saturate(145%); }
    }
    .terminal { box-shadow: 0 20px 52px rgb(1 7 20 / .36), inset 0 1px rgb(221 238 255 / .14); }
    .terminal-bar { justify-content: space-between; padding: .8rem 1rem; color: var(--muted); border-bottom: 1px solid var(--edge); font: 600 .85rem/1.4 var(--mono); }
    .dots { color: #83bbd2; letter-spacing: .19em; }
    .terminal-main { padding: clamp(.85rem, 3vw, 1.4rem); }
    pre { margin: 0; padding: .95rem; border: 1px solid var(--edge); border-radius: .6rem; background: #090f20; white-space: pre-wrap; overflow-wrap: anywhere; }
    code, kbd { font-family: var(--mono); }
    pre code { color: #d3f8ff; font-size: clamp(.82rem, 2.55vw, 1.04rem); user-select: all; }
    .actions { flex-wrap: wrap; margin-top: .8rem; }
    .actions:has(button[hidden]):has(#copy-status:empty) { display: none; }
    button {
      min-height: 2.75rem;
      padding: .5rem .95rem;
      border: 1px solid #baf4ff;
      border-radius: .6rem;
      background: var(--cyan);
      color: #102239;
      font: 700 .92rem/1.3 system-ui, "Microsoft YaHei UI", sans-serif;
      cursor: pointer;
      transition: background-color 160ms ease;
    }
    button:hover { background: #d4f9ff; }
    #copy-status { color: var(--cyan); font-size: .9rem; }
    .hint { margin: .8rem 0 0; color: var(--muted); font-size: .89rem; }
    kbd { padding: .05em .3em; border: 1px solid var(--edge); border-radius: .25rem; }
    .guide { margin-top: 1.6rem; padding: clamp(1rem, 3vw, 1.4rem); }
    h2 { margin: 0 0 .6rem; font-size: 1.12rem; }
    .steps { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); margin: 0; padding: 0; list-style: none; }
    .steps li { padding: .4rem 1rem; color: var(--muted); font-size: .91rem; }
    .steps li:first-child { padding-left: 0; }
    .steps li:last-child { padding-right: 0; }
    .steps li + li { border-left: 1px solid var(--edge); }
    .steps strong { display: block; margin-bottom: .24rem; color: #f2f6ff; }
    footer { padding-block: .75rem 1.1rem; border-top: 1px solid var(--edge); color: var(--muted); font-size: .88rem; }
    @media (max-width: 38rem) {
      .shell { width: calc(100% - 1.5rem); }
      .steps { grid-template-columns: 1fr; }
      .steps li, .steps li:first-child, .steps li:last-child { padding: .65rem 0; }
      .steps li + li { border-left: 0; border-top: 1px solid var(--edge); }
    }
    @media (prefers-reduced-motion: reduce) { button { transition: none; } }
  </style>
</head>
<body>
  <header class="shell">
    <span class="brand">&gt;_ PI / OMP</span>
    <nav aria-label="项目链接">
      <a href="${repository}">GitHub</a>
      <a href="${repository}/releases/tag/${release}">${release} 预览版</a>
    </nav>
  </header>
  <main class="shell">
    <div class="hero">
      <p class="platform">WINDOWS 10 / 11 · X64 / ARM64</p>
      <h1>Pi <span>/</span> OMP</h1>
      <p class="intro">一行命令打开安装器。选 Pi、OMP，或两者都装。</p>
      <section class="terminal" aria-labelledby="terminal-title">
        <div class="terminal-bar">
          <span id="terminal-title">Windows CMD</span>
          <span class="dots" aria-hidden="true">● ● ●</span>
        </div>
        <div class="terminal-main">
          <pre><code id="command">${command.replaceAll('&', '&amp;')}</code></pre>
          <div class="actions"><button id="copy" type="button" hidden>复制安装命令</button><span id="copy-status" role="status"></span></div>
          <p class="hint">在 Windows 命令提示符中粘贴，按 <kbd>Enter</kbd>。安装器和所需依赖会自动下载。</p>
        </div>
      </section>
    </div>
    <section class="guide" aria-labelledby="guide-title">
      <h2 id="guide-title">安装器里怎么选</h2>
      <ul class="steps" role="list">
        <li><strong>选择产品和语言</strong>用方向键移动，按 Enter 确认。目录可自定义，每款产品可单独选择原文或可用的简体中文。</li>
        <li><strong>实测并锁定下载源</strong>比较 Pi 的五个源或 OMP 的三个源，手动确认本次安装使用的下载源。</li>
        <li><strong>确认后开始安装</strong>按 Space 可选装 Pi 扩展。安装后可打开模型配置。打开新终端运行 <code>pi</code> 或 <code>omp</code>。</li>
      </ul>
    </section>
  </main>
  <footer class="shell">
    <span>手动下载</span>
    <nav aria-label="手动下载">
      <a href="${downloads}${zipName}">便携 ZIP</a>
      <a href="${downloads}SHA256SUMS">SHA-256 校验值</a>
    </nav>
  </footer>
  <script>
    const copy = document.getElementById('copy');
    const status = document.getElementById('copy-status');
    const commandText = document.getElementById('command');
    copy.hidden = false;
    copy.addEventListener('click', async () => {
      try {
        await navigator.clipboard.writeText(commandText.textContent);
        status.textContent = '已复制';
      } catch {
        const selection = window.getSelection();
        if (selection) {
          const range = document.createRange();
          range.selectNodeContents(commandText);
          selection.removeAllRanges();
          selection.addRange(range);
        }
        status.textContent = '请手动复制命令';
      }
    });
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
