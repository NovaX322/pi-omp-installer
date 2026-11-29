// Stage the published, integrity-locked graph from one explicit registry.
const fs = require('node:fs');
const fsp = require('node:fs/promises');
const path = require('node:path');
const { Readable, Transform } = require('node:stream');
const { pipeline } = require('node:stream/promises');
const { createHash } = require('node:crypto');

const [app, version, source] = process.argv.slice(2);
const routes = new Map([
  ['official', 'https://registry.npmjs.org'],
  ['npmmirror', 'https://registry.npmmirror.com'],
  ['huawei', 'https://mirrors.huaweicloud.com/repository/npm'],
  ['tencent', 'https://mirrors.cloud.tencent.com/npm'],
  ['yarn', 'https://registry.yarnpkg.com'],
]);
const base = routes.get(source);
if (!base) throw new Error('Unsupported Pi download source');
const registry = new URL(base).hostname;
const allowed = new Set([registry]);
if (source === 'npmmirror') allowed.add('cdn.npmmirror.com');
const lockPath = path.join(app, 'package-lock.json');
const lock = JSON.parse(fs.readFileSync(lockPath, 'utf8'));
const release = JSON.parse(fs.readFileSync(path.join(app, 'release.json'), 'utf8'));
if (release.version !== version || lock.packages['node_modules/@earendil-works/pi-coding-agent']?.version !== version) {
  throw new Error('Pi lockfile version mismatch');
}

async function fetchLocked(url, signal) {
  for (let redirects = 0; redirects <= 5; redirects++) {
    if (url.protocol !== 'https:' || url.username || url.password || url.port || !allowed.has(url.hostname)) {
      throw new Error(`Destination outside the selected registry: ${url.hostname}`);
    }
    const response = await fetch(url, { signal, redirect: 'manual' });
    if ([301, 302, 303, 307, 308].includes(response.status)) {
      await response.body?.cancel();
      const location = response.headers.get('location');
      if (!location) throw new Error('Redirect has no destination');
      url = new URL(location, url);
      continue;
    }
    if (response.status !== 200 || !response.body) {
      await response.body?.cancel();
      throw new Error(`HTTP ${response.status}`);
    }
    return response;
  }
  throw new Error('Too many registry redirects');
}

function artifact(dep, name) {
  if (!dep.integrity) {
    const own = release.packages.find(item => name === 'node_modules/' + item.name && dep.version === item.version && dep.resolved === item.tarball);
    if (own) dep.integrity = own.integrity;
  }
  const match = /^(sha256|sha384|sha512)-([A-Za-z0-9+/]+={0,2})$/.exec(dep.integrity || '');
  const url = new URL(dep.resolved);
  if (!match || url.origin !== 'https://registry.npmjs.org' || url.username || url.password || url.search || url.hash) {
    throw new Error(`Unverified npm dependency: ${name}`);
  }
  return { url: new URL(base + url.pathname), algorithm: match[1], digest: match[2] };
}

async function stage() {
  const packages = Object.entries(lock.packages).filter(([name]) => name);
  const dir = path.join(app, 'packages');
  await fsp.mkdir(dir);
  let next = 0;
  let done = 0;
  let failed = false;
  async function worker() {
    while (!failed && next < packages.length) {
      const index = next++;
      const [name, dep] = packages[index];
      try {
        const entry = artifact(dep, name);
        const rel = `packages/${index}.tgz`;
        const target = path.join(app, rel);
        for (let attempt = 1; ; attempt++) {
          try {
            const response = await fetchLocked(entry.url, AbortSignal.timeout(120000));
            const hash = createHash(entry.algorithm);
            const tap = new Transform({ transform(chunk, _encoding, callback) { hash.update(chunk); callback(null, chunk); } });
            await pipeline(Readable.fromWeb(response.body), tap, fs.createWriteStream(target));
            if (hash.digest('base64') !== entry.digest) throw new Error('npm tarball integrity mismatch');
            break;
          } catch (error) {
            await fsp.rm(target, { force: true });
            if (attempt === 3 || /integrity mismatch|outside the selected registry|HTTP 4/.test(error.message)) throw error;
            console.log(`Retrying ${name} on ${registry} (${attempt + 1}/3)`);
          }
        }
        dep.resolved = 'file:' + rel;
        done++;
        if (done % 8 === 0 || done === packages.length) console.log(`[Pi packages] ${done}/${packages.length} · ${registry}`);
      } catch (error) {
        failed = true;
        throw new Error(`${name} at ${registry}: ${error.message}`);
      }
    }
  }
  const results = await Promise.allSettled(Array.from({ length: 6 }, worker));
  const failure = results.find(result => result.status === 'rejected');
  if (failure) throw failure.reason;
  await fsp.writeFile(lockPath, JSON.stringify(lock, null, 2));
}

stage().catch(error => { console.error(error.message); process.exitCode = 1; });
