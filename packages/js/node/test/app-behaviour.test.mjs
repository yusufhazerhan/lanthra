// @lanthra/node must not change how the app ends: SIGTERM still stops it and an unhandled
// rejection still crashes it (Node drops both defaults once any listener exists). Runs on dist/.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';

const register = pathToFileURL(
  join(dirname(fileURLToPath(import.meta.url)), '..', 'dist', 'register.js'),
).href;

function run(code) {
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-behaviour-'));
  // The interval keeps the app alive like a listening server would.
  writeFileSync(join(dir, 'main.mjs'), `setInterval(() => {}, 1000);\n${code}\n`);
  return spawnSync(process.execPath, ['--import', register, 'main.mjs'], {
    cwd: dir,
    encoding: 'utf8',
    // Nothing listens here; Lanthra stays silent.
    env: { ...process.env, LANTHRA_ENDPOINT: 'http://127.0.0.1:9' },
    timeout: 15000,
  });
}

test('SIGTERM still stops an app that has no handler of its own', () => {
  const r = run("setTimeout(() => process.emit('SIGTERM', 'SIGTERM'), 300);");
  assert.equal(r.error?.code, undefined, 'the app kept running after SIGTERM');
});

test('an unhandled rejection still crashes the app', () => {
  const r = run("setTimeout(() => Promise.reject(new Error('boom')), 300);");
  assert.equal(r.error?.code, undefined, 'the app kept running after an unhandled rejection');
  assert.notEqual(r.status, 0);
  assert.match(r.stderr, /boom/);
});

test('an app with its own SIGTERM handler decides itself', () => {
  const r = run(
    "process.on('SIGTERM', () => { console.log('own handler'); setTimeout(() => process.exit(0), 200); });\n" +
      "setTimeout(() => process.emit('SIGTERM', 'SIGTERM'), 300);",
  );
  assert.equal(r.status, 0, r.stderr);
  assert.match(r.stdout, /own handler/);
});
