const repository = 'https://github.com/NovaX322/pi-omp-installer';
const release = 'v0.1.0';
const downloads = `${repository}/releases/download/${release}`;
const origin = 'https://pi-omp-installer.dim-stars.workers.dev';
const bootstrapURL = `${downloads}/installer.ps1`;
const bootstrapSHA256 = 'fb86e72803e958d0f16514f8edab26df4a863a2aecb6fe6e92b98cc150a990f5';
const command = `powershell -nop -c "irm ${origin}/i|iex"`;

const wrapper = `# Fetch the pinned Windows installer and verify it before launching.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$folder = Join-Path ([IO.Path]::GetTempPath()) ('pi-omp-entry-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $folder | Out-Null
try {
  [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
  $scriptPath = Join-Path $folder 'installer.ps1'
  Invoke-WebRequest -UseBasicParsing '${bootstrapURL}' -OutFile $scriptPath -TimeoutSec 60
  if ((Get-FileHash -LiteralPath $scriptPath -Algorithm SHA256).Hash -ne '${bootstrapSHA256}') {
    throw 'Installer script SHA256 mismatch.'
  }
  & powershell.exe -NoProfile -ExecutionPolicy Bypass -File $scriptPath -AddToPath
  exit $LASTEXITCODE
} finally {
  Remove-Item -LiteralPath $folder -Recurse -Force -ErrorAction SilentlyContinue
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
    <p>选择 1（Pi）、2（OMP）或 3（两者），按回车采用默认安装目录，再输入 <code>y</code> 确认。完成后打开新的终端，运行 <code>pi</code> 或 <code>omp</code>。</p>
    <details>
      <summary>手动安装</summary>
      <p><a href="${downloads}/pi-omp-installer-${release}-portable.zip">便携 ZIP</a> · <a href="${downloads}/SHA256SUMS">SHA-256</a> · <a href="${repository}/releases/tag/${release}">发布说明</a></p>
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
  fetch(request) {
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
      headers.set('Location', bootstrapURL);
      return new Response(null, { status: 302, headers });
    }
    if (pathname !== '/') return new Response(head ? null : 'Not found', { status: 404, headers });
    headers.set('Content-Type', 'text/html; charset=utf-8');
    return new Response(head ? null : preview, { headers });
  },
};
