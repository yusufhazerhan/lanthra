#!/usr/bin/env node
// Sets one version everywhere a release needs it (CONTRIBUTING.md "Versioning"): the five npm
// packages and their dependencies on each other, the NuGet package, the CLI's pinned versions, the packages' own
// version constants, the plugin manifest and its setup skill, the CLI's optional server-binary packages, and the server
// version the Docker recipes install. Then run scripts/release/build.mjs, which updates the lock file.
//
//   node scripts/release/version.mjs 0.1.0
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../..', import.meta.url));
const v = process.argv[2];
if (!/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(v ?? '')) {
  console.error('usage: node scripts/release/version.mjs <semver>');
  process.exit(2);
}

const TARGETS = [
  { goos: 'linux', goarch: 'amd64', os: 'linux', cpu: 'x64' },
  { goos: 'linux', goarch: 'arm64', os: 'linux', cpu: 'arm64' },
  { goos: 'darwin', goarch: 'amd64', os: 'darwin', cpu: 'x64' },
  { goos: 'darwin', goarch: 'arm64', os: 'darwin', cpu: 'arm64' },
  { goos: 'windows', goarch: 'amd64', os: 'win32', cpu: 'x64' },
];

const json = (rel, fn) => {
  const p = join(root, rel);
  const j = JSON.parse(readFileSync(p, 'utf8'));
  fn(j);
  writeFileSync(p, `${JSON.stringify(j, null, 2)}\n`);
};
const text = (rel, re, to) => {
  const p = join(root, rel);
  const s = readFileSync(p, 'utf8');
  if (!re.test(s)) throw new Error(`${rel}: version pattern not found`);
  writeFileSync(p, s.replace(re, to));
};

const internal = (deps) => {
  for (const k of Object.keys(deps ?? {}))
    if (k.startsWith('@lanthra/') || k === 'lanthra') deps[k] = v;
};
for (const pkg of ['browser', 'next', 'node', 'react-native', 'cli']) {
  json(`packages/js/${pkg}/package.json`, (j) => {
    j.version = v;
    internal(j.dependencies);
    internal(j.devDependencies);
  });
}
json('packages/js/cli/package.json', (j) => {
  j.optionalDependencies = Object.fromEntries(
    TARGETS.map((t) => [`@lanthra/server-${t.os}-${t.cpu}`, v]),
  );
});
for (const ex of ['kucuk-dukkan-next', 'kucuk-dukkan-express']) {
  json(`examples/${ex}/package.json`, (j) => internal(j.dependencies));
}
text('plugin/.claude-plugin/plugin.json', /"version": "[^"]+"/, `"version": "${v}"`);
text('plugin/skills/setup/SKILL.md', /\blanthra@[^\s`]+/g, `lanthra@${v}`);
text(
  'packages/js/cli/src/pins.js',
  /export const LANTHRA_VERSION = '[^']+';/,
  `export const LANTHRA_VERSION = '${v}';`,
);
text(
  'packages/js/next/src/index.ts',
  /const PKG_VERSION = '[^']+';/,
  `const PKG_VERSION = '${v}';`,
);
text(
  'packages/js/node/src/index.ts',
  /const PKG_VERSION = '[^']+';/,
  `const PKG_VERSION = '${v}';`,
);
text(
  'packages/dotnet/Lanthra.AspNetCore/Lanthra.AspNetCore.csproj',
  /<Version>[^<]+<\/Version>/,
  `<Version>${v}</Version>`,
);
const semver = '\\d+\\.\\d+\\.\\d+(?:-[0-9A-Za-z.-]+)?';
for (const f of ['Dockerfile', 'deploy/.env.example'])
  text(f, new RegExp(`LANTHRA_VERSION=${semver}`), `LANTHRA_VERSION=${v}`);
for (const f of ['deploy/compose.yaml', 'deploy/dokploy/compose.yaml'])
  text(f, new RegExp(`LANTHRA_VERSION:-${semver}`), `LANTHRA_VERSION:-${v}`);
text('deploy/dokploy/README.md', new RegExp(`(\\| \`LANTHRA_VERSION\` \\| \`)${semver}`), `$1${v}`);
json('examples/mobil/kucuk-dukkan-expo/package-lock.json', (j) => {
  for (const pkg of ['cli', 'react-native']) {
    const p = j.packages[`../../../packages/js/${pkg}`];
    p.version = v;
    internal(p.optionalDependencies);
  }
});
console.log(`version set to ${v}`);
