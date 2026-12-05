// @lanthra/node/register: the ESM import hook wraps only the modules Lanthra instruments.
// Wrapping every module broke apps on start (seen with openai v4 throws "you must import
// 'openai/shims/node' first"). Runs on the built dist/.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';

const register = pathToFileURL(
  join(dirname(fileURLToPath(import.meta.url)), '..', 'dist', 'register.js'),
).href;

// openai v4 keeps its state in a live `export let` binding; through the hook's wrapper the
// importer kept seeing the old value. The fake package has the same shape.
function pkg(root, name) {
  const dir = join(root, 'node_modules', name);
  mkdirSync(dir, { recursive: true });
  writeFileSync(
    join(dir, 'package.json'),
    JSON.stringify({ name, type: 'module', main: 'index.js' }),
  );
  writeFileSync(join(dir, 'index.js'), 'export let kind;\nexport function set(k) { kind = k; }\n');
}

test('packages Lanthra does not instrument keep their live bindings under the hook', () => {
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-register-'));
  pkg(dir, 'some-sdk');
  writeFileSync(
    join(dir, 'main.mjs'),
    [
      "import * as sdk from 'some-sdk';",
      "sdk.set('node');",
      'console.log(JSON.stringify({ kind: sdk.kind ?? null }));',
    ].join('\n'),
  );
  const r = spawnSync(process.execPath, ['--import', register, 'main.mjs'], {
    cwd: dir,
    encoding: 'utf8',
    // Nothing listens here; Lanthra stays silent.
    env: { ...process.env, LANTHRA_ENDPOINT: 'http://127.0.0.1:9' },
    timeout: 20000,
  });
  assert.equal(r.status, 0, r.stderr);
  const out = JSON.parse(r.stdout.trim().split('\n').pop());
  assert.equal(out.kind, 'node', 'the import hook wrapped a package it does not instrument');
});

// init writes the project name to lanthra.config.json; the runtime must send that one, not the
// raw package name (seen in a pnpm workspace: "@demo/api" arrived while the agent asked for "demo-api").
test('the project name comes from lanthra.config.json before package.json', async () => {
  const { createServer } = await import('node:http');
  const bodies = [];
  const otlp = createServer((req, res) => {
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => {
      bodies.push(Buffer.concat(chunks).toString('latin1'));
      res.end();
    });
  });
  await new Promise((r) => otlp.listen(0, '127.0.0.1', r));
  const endpoint = `http://127.0.0.1:${otlp.address().port}`;

  const dir = mkdtempSync(join(tmpdir(), 'lanthra-config-'));
  writeFileSync(join(dir, 'package.json'), JSON.stringify({ name: '@acme/api', type: 'module' }));
  writeFileSync(
    join(dir, 'lanthra.config.json'),
    JSON.stringify({ project: 'acme-api', endpoint }),
  );
  // One request to itself makes one server span; the SDK flushes when the process ends.
  writeFileSync(
    join(dir, 'main.mjs'),
    [
      "import http from 'node:http';",
      "const s = http.createServer((q, r) => r.end('ok')).listen(0, '127.0.0.1', async () => {",
      '  await fetch(`http://127.0.0.1:${s.address().port}/x`);',
      '  s.close();',
      '});',
    ].join('\n'),
  );
  const env = { ...process.env };
  delete env.LANTHRA_ENDPOINT;
  delete env.LANTHRA_PROJECT;
  const { spawn } = await import('node:child_process');
  const child = spawn(process.execPath, ['--import', register, 'main.mjs'], { cwd: dir, env });
  let stderr = '';
  child.stderr.on('data', (d) => {
    stderr += d;
  });
  const code = await new Promise((r) => child.on('exit', r));
  otlp.close();
  assert.equal(code, 0, stderr);
  const sent = bodies.join('');
  assert.ok(sent.length > 0, 'nothing reached the endpoint from lanthra.config.json');
  assert.match(sent, /acme-api/);
  assert.doesNotMatch(sent, /@acme\/api/);
});
