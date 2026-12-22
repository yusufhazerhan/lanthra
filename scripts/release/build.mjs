#!/usr/bin/env node
// Builds everything a release publishes into release/: the server for every supported platform as an
// npm package (@lanthra/server-<os>-<cpu>; "os"/"cpu" make npm install only the matching one, and
// `lanthra dev` finds it, F0.17), then all packages as the .tgz files to publish. It writes the
// server packages' checksums into package-lock.json, so publish these exact files. It never
// publishes anything itself.
//
//   npm run build:js && npm run build:ui && node scripts/release/build.mjs
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFileSync, mkdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../..', import.meta.url));
const out = join(root, 'release');
const { version } = JSON.parse(readFileSync(join(root, 'packages/js/cli/package.json'), 'utf8'));
const TARGETS = [
  { goos: 'linux', goarch: 'amd64', os: 'linux', cpu: 'x64' },
  { goos: 'linux', goarch: 'arm64', os: 'linux', cpu: 'arm64' },
  { goos: 'darwin', goarch: 'amd64', os: 'darwin', cpu: 'x64' },
  { goos: 'darwin', goarch: 'arm64', os: 'darwin', cpu: 'arm64' },
  { goos: 'windows', goarch: 'amd64', os: 'win32', cpu: 'x64' },
];

try {
  statSync(join(root, 'server/internal/web/dist/index.html'));
} catch {
  console.error(
    'The panel is not built: run `npm run build:ui` first, or the binaries ship without it.',
  );
  process.exit(1);
}

rmSync(out, { recursive: true, force: true });
for (const t of TARGETS) {
  const name = `@lanthra/server-${t.os}-${t.cpu}`;
  const dir = join(out, 'npm', `server-${t.os}-${t.cpu}`);
  const exe = t.os === 'win32' ? 'lanthra-server.exe' : 'lanthra-server';
  mkdirSync(join(dir, 'bin'), { recursive: true });
  execFileSync(
    'go',
    [
      'build',
      '-trimpath',
      '-buildvcs=false', // same source, same binary
      `-ldflags=-s -w -X github.com/yusufhazerhan/lanthra/server/internal/api.Version=${version}`,
      '-o',
      join(dir, 'bin', exe),
      './cmd/lanthra',
    ],
    {
      cwd: join(root, 'server'),
      env: { ...process.env, CGO_ENABLED: '0', GOOS: t.goos, GOARCH: t.goarch },
      stdio: 'inherit',
    },
  );
  writeFileSync(
    join(dir, 'package.json'),
    `${JSON.stringify(
      {
        name,
        version,
        description: `Lanthra server binary for ${t.os}-${t.cpu}. Installed by the lanthra package; not used directly.`,
        license: 'Apache-2.0',
        repository: { type: 'git', url: 'https://github.com/yusufhazerhan/lanthra' },
        os: [t.os],
        cpu: [t.cpu],
        // npm gives run permission on Linux and macOS only to files listed here.
        bin: { 'lanthra-server': `bin/${exe}` },
        files: ['bin'],
        preferUnplugged: true,
      },
      null,
      2,
    )}\n`,
  );
  copyFileSync(join(root, 'LICENSE'), join(dir, 'LICENSE'));
  const mb = (statSync(join(dir, 'bin', exe)).size / 1048576).toFixed(1);
  console.log(`${name}@${version}  ${mb} MB`);
}

const packages = join(out, 'packages');
mkdirSync(packages);
const npm = (args) =>
  execFileSync('npm', [...args, '--pack-destination', packages, '--silent'], {
    cwd: root,
    stdio: ['ignore', 'ignore', 'inherit'],
    shell: process.platform === 'win32', // npm is a .cmd file there
  });
for (const t of TARGETS) npm(['pack', `./release/npm/server-${t.os}-${t.cpu}`]);
for (const p of ['browser', 'next', 'node', 'react-native', 'cli'])
  npm(['pack', '--workspace', `packages/js/${p}`]);

const lockFile = join(root, 'package-lock.json');
const lock = JSON.parse(readFileSync(lockFile, 'utf8'));
for (const t of TARGETS) {
  const short = `server-${t.os}-${t.cpu}`;
  const tgz = readFileSync(join(packages, `lanthra-${short}-${version}.tgz`));
  const pkg = JSON.parse(readFileSync(join(out, 'npm', short, 'package.json'), 'utf8'));
  lock.packages[`node_modules/@lanthra/${short}`] = {
    version,
    resolved: `https://registry.npmjs.org/@lanthra/${short}/-/${short}-${version}.tgz`,
    integrity: `sha512-${createHash('sha512').update(tgz).digest('base64')}`,
    cpu: pkg.cpu,
    license: pkg.license,
    optional: true,
    os: pkg.os,
    bin: pkg.bin,
  };
}
lock.packages = Object.fromEntries(
  Object.entries(lock.packages).sort(([a], [b]) => a.localeCompare(b, 'en')),
);
writeFileSync(lockFile, `${JSON.stringify(lock, null, 2)}\n`);
console.log(`\nReady to publish, server packages first: ${packages}`);
