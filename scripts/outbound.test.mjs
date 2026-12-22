// F13.9: Lanthra connects only to addresses the user configured. Every place in shipped code that
// opens a network connection is listed here with the reason it is allowed. A new one fails this
// test until it is reviewed and added with its reason.
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));

function files(dir, ext, skip = /_test\.go$|\.test\.[cm]?[jt]s$|node_modules|dist/) {
  const out = [];
  const walk = (d) => {
    for (const e of readdirSync(d, { withFileTypes: true })) {
      const p = join(d, e.name);
      if (skip.test(p)) continue;
      if (e.isDirectory()) walk(p);
      else if (ext.test(e.name)) out.push(p);
    }
  };
  walk(join(root, dir));
  return out;
}

const rel = (p) => relative(root, p).replaceAll('\\', '/');

// Go: outgoing HTTP clients and raw dials.
const GO_PATTERN =
  /\bhttp\.(Get|Post|Head|NewRequest|NewRequestWithContext)\(|&http\.Client\{|\b(net|tls|smtp)\.Dial|\.DialContext\(/;
const GO_ALLOWED = {
  'server/cmd/lanthra/main.go':
    'health subcommand asks 127.0.0.1:<port>/healthz (container HEALTHCHECK)',
  'server/cmd/lanthra-yuk/main.go':
    'load generator (development tool, not in the shipped binary); sends only to its -url flag',
  'server/internal/alerts/send.go':
    'alerts, server mode only: to web hooks an admin added in Settings and to LANTHRA_SMTP_HOST',
  'server/lanthra/backup.go':
    'restore refuses while 127.0.0.1:<port> answers (server still running)',
};

// JS: fetch / beacons / node http requests in shipped package code.
const JS_PATTERN = /\bfetch\(|sendBeacon\(|\bhttps?\.request\(/;
const JS_ALLOWED = {
  'packages/js/browser/src/index.ts':
    'sends events to opts.endpoint; wraps the app’s own fetch without changing its target',
  'packages/js/cli/src/doctor.js': 'checks the configured Lanthra endpoint',
  'packages/js/cli/src/dev.js': 'asks the configured endpoint whether a server already runs',
  'packages/js/cli/src/hook.js': 'asks the configured endpoint for hook context',
  'packages/js/cli/src/sourcemaps.js': 'uploads maps to the configured endpoint',
};

test('server connects only to itself and to addresses its owner configured', () => {
  const hits = files('server', /\.go$/)
    .filter((f) => GO_PATTERN.test(readFileSync(f, 'utf8')))
    .map(rel);
  assert.deepEqual(
    hits.filter((f) => !GO_ALLOWED[f]),
    [],
    'new outbound call in the server: review it and add it to GO_ALLOWED with a reason',
  );
});

test('packages send data only to the configured endpoint', () => {
  const hits = files('packages/js', /\.(ts|tsx|js|mjs)$/)
    .filter((f) => JS_PATTERN.test(readFileSync(f, 'utf8')))
    .map(rel);
  assert.deepEqual(
    hits.filter((f) => !JS_ALLOWED[f]),
    [],
    'new network call in a package: review it and add it to JS_ALLOWED with a reason',
  );
});

test('the browser package sends only to opts.endpoint', () => {
  const src = readFileSync(join(root, 'packages/js/browser/src/index.ts'), 'utf8');
  const sends = src.match(/sendBeacon\?*\.\(([^,]+)/g) ?? [];
  for (const s of sends) assert.match(s, /\burl\b/);
  assert.match(src, /const url = opts\.key\s*\?\s*`\$\{opts\.endpoint\}/);
});

// Panel: anything the browser loads by itself when a screen opens. Plain links are fine.
const UI_PATTERN =
  /url\(\s*["']?(https?:)?\/\/|@import\s+["'](https?:)?\/\/|<(script|link|img|iframe|source)\b[^>]*\b(src|href)=["'](https?:)?\/\/|\bfetch\(\s*["'`](https?:)?\/\//;

test('the panel loads nothing from other sites', () => {
  const hits = files('ui/src', /\.(css|html|svelte|ts)$/)
    .filter((f) => UI_PATTERN.test(readFileSync(f, 'utf8')))
    .map(rel);
  assert.deepEqual(
    hits,
    [],
    'ship the file with the panel instead of loading it from another site',
  );
});
