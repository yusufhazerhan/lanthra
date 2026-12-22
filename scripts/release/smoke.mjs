#!/usr/bin/env node
// Installs the packed release in an empty app and uses it like a new user on this system:
// `lanthra dev` starts, the panel opens, an app error becomes an issue. CI runs it on Linux, macOS
// and Windows.
//
//   node scripts/release/smoke.mjs [packages-dir]     (default: release/packages)
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import {
  accessSync,
  chmodSync,
  constants,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../..', import.meta.url));
const packages = resolve(process.argv[2] ?? join(root, 'release', 'packages'));
const { version } = JSON.parse(readFileSync(join(root, 'packages/js/cli/package.json'), 'utf8'));
const windows = process.platform === 'win32';
const name = `server-${process.platform}-${process.arch}`;
const exe = windows ? 'lanthra-server.exe' : 'lanthra-server';
const PORT = 4493;
const APP_PORT = 3057;
const server = `http://127.0.0.1:${PORT}`;

const dir = mkdtempSync(join(tmpdir(), 'lanthra-smoke-'));
let serverTgz = join(packages, `lanthra-${name}-${version}.tgz`);
if (!windows) {
  // A release packed on Windows carries no run permission in the archive; test that case.
  const plain = join(dir, 'plain');
  mkdirSync(plain);
  execFileSync('tar', ['-xzf', serverTgz, '-C', plain]);
  chmodSync(join(plain, 'package', 'bin', exe), 0o644);
  serverTgz = join(dir, `${name}.tgz`);
  execFileSync('tar', ['-czf', serverTgz, '-C', plain, 'package']);
}

const app = join(dir, 'app');
mkdirSync(app);
writeFileSync(
  join(app, 'package.json'),
  JSON.stringify({ name: 'smoke-app', private: true, dependencies: { express: '^5.0.0' } }),
);
writeFileSync(
  join(app, 'server.js'),
  `const app = require('express')();
app.get('/boom', () => { const x = null; return x.name; });
app.listen(${APP_PORT});
`,
);
const files = [
  join(packages, `lanthra-${version}.tgz`),
  join(packages, `lanthra-node-${version}.tgz`),
  serverTgz,
];
execFileSync('npm', ['install', '--no-audit', '--no-fund', ...files], {
  cwd: app,
  stdio: 'inherit',
  shell: windows, // npm is a .cmd file there
});
const bin = join(app, 'node_modules', '@lanthra', name, 'bin', exe);
accessSync(bin, constants.X_OK);
console.log('ok: npm installed the server with run permission');
// Other installers may not do that: `lanthra dev` must cope on its own.
chmodSync(bin, 0o644);

let log = '';
const children = [];
function start(args) {
  const env = {
    ...process.env,
    LANTHRA_DATA_DIR: join(dir, 'data'),
    LANTHRA_OTLP_PORT: '0',
    LANTHRA_ENDPOINT: server,
  };
  const child = spawn(process.execPath, args, { cwd: app, env });
  children.push(child);
  for (const s of [child.stdout, child.stderr])
    s.on('data', (d) => {
      log += d;
    });
  return child;
}
async function until(what, check) {
  for (let i = 0; i < 80; i++) {
    try {
      const v = await check();
      if (v) {
        console.log(`ok: ${what}`);
        return v;
      }
    } catch {
      /* not up yet */
    }
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error(`timed out: ${what}`);
}

try {
  start([join('node_modules', 'lanthra', 'bin', 'lanthra.js'), 'dev', '--endpoint', server]);
  const v = await until('lanthra dev started the server', async () =>
    (await fetch(`${server}/api/version`)).json(),
  );
  assert.equal(v.surum, version);
  const panel = await (await fetch(server)).text();
  assert.match(panel, /_app\/immutable/, 'the panel is not in the binary');
  start(['--import', '@lanthra/node/register', 'server.js']);
  await until(
    'the app answered with its error',
    async () => (await fetch(`http://127.0.0.1:${APP_PORT}/boom`)).status === 500,
  );
  await until('the error became an issue', async () =>
    (await (await fetch(`${server}/api/issues`)).text()).includes('/boom'),
  );
  console.log(`lanthra ${version} works on ${process.platform}-${process.arch}`);
} catch (e) {
  // The workflow command shows the reason on the run's page, without opening the log.
  console.error(`::error::${e.message} ${log.slice(-800).replace(/\r?\n/g, ' | ')}`);
  process.exitCode = 1;
} finally {
  for (const c of children) {
    if (windows) {
      try {
        execFileSync('taskkill', ['/PID', String(c.pid), '/T', '/F'], { stdio: 'ignore' });
      } catch {
        /* already gone */
      }
    } else c.kill('SIGTERM');
  }
}
