// lanthra dev: starting the server binary, also when npm installed it without run permission.
import assert from 'node:assert/strict';
import { accessSync, chmodSync, constants, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { dev, makeRunnable } from './dev.js';

const temp = () => mkdtempSync(join(tmpdir(), 'lanthra-dev-'));

test('a server binary without run permission is made runnable', {
  skip: process.platform === 'win32' && 'Windows has no run permission',
}, () => {
  const bin = join(temp(), 'lanthra-server');
  writeFileSync(bin, '#!/bin/sh\nexit 0\n');
  chmodSync(bin, 0o644);
  makeRunnable(bin);
  accessSync(bin, constants.X_OK);
});

test('a server that cannot start gives a message, not a crash', async (t) => {
  const dir = temp();
  // A folder: no system can start it. (Linux hands a broken file to the shell instead.)
  const bin = join(dir, 'lanthra-server');
  mkdirSync(bin);
  const before = process.env.LANTHRA_BIN;
  process.env.LANTHRA_BIN = bin;
  const errors = [];
  t.mock.method(console, 'error', (m) => errors.push(m));
  t.mock.method(console, 'log', () => {});
  try {
    assert.equal(await dev(dir, { endpoint: 'http://127.0.0.1:9' }), 1);
  } finally {
    if (before === undefined) delete process.env.LANTHRA_BIN;
    else process.env.LANTHRA_BIN = before;
  }
  assert.match(errors.join('\n'), /could not start/);
});
