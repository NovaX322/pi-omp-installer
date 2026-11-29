const repository = 'https://github.com/NovaX322/pi-omp-installer';
const release = 'v0.1.0';
const downloads = `${repository}/releases/download/${release}`;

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
  </style>
</head>
<body>
  <main>
    <h1>Pi / OMP Windows 安装器</h1>
    <p>安装 Pi、OMP 或两者。可选择目录、指定版本并回退到上一个安装版本。</p>
    <p>下载便携 ZIP 和 SHA-256 校验文件。校验后解压并运行 <code>install.cmd</code>。</p>
    <p><a href="${downloads}/pi-omp-installer-${release}-portable.zip">下载 Windows 预览版</a> · <a href="${downloads}/SHA256SUMS">SHA-256</a> · <a href="${repository}/releases/tag/${release}">发布说明</a></p>
  </main>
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
    if (pathname === '/install.ps1') {
      headers.set('Location', `${downloads}/installer.ps1`);
      return new Response(null, { status: 302, headers });
    }
    if (pathname !== '/') return new Response(head ? null : 'Not found', { status: 404, headers });
    headers.set('Content-Type', 'text/html; charset=utf-8');
    return new Response(head ? null : preview, { headers });
  },
};
