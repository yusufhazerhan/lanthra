import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { collectRuntimeDeps, isAllowed, licenseOf } from './lisans-denetimi.mjs';

test('izinli lisanslar geçer', () => {
  for (const l of ['MIT', 'Apache-2.0', 'ISC', 'BSD-3-Clause', '(MIT OR Apache-2.0)']) {
    assert.equal(isAllowed(l), true, l);
  }
});

test('copyleft ve kaynak-erişilebilir lisanslar reddedilir', () => {
  for (const l of [
    'AGPL-3.0',
    'GPL-3.0-only',
    'SSPL-1.0',
    'BUSL-1.1',
    'FSL-1.1-MIT',
    'MPL-2.0',
    'LGPL-3.0',
    null,
    '',
  ]) {
    assert.equal(isAllowed(l), false, String(l));
  }
});

test('SPDX ifadeleri: OR en az biri, AND hepsi', () => {
  assert.equal(isAllowed('MIT OR GPL-3.0'), true);
  assert.equal(isAllowed('MIT AND GPL-3.0'), false);
  assert.equal(isAllowed('MIT AND ISC'), true);
});

test('eski lisans alanı biçimleri okunur', () => {
  assert.equal(licenseOf({ license: 'MIT' }), 'MIT');
  assert.equal(licenseOf({ license: { type: 'ISC' } }), 'ISC');
  assert.equal(
    licenseOf({ licenses: [{ type: 'MIT' }, { type: 'Apache-2.0' }] }),
    'MIT OR Apache-2.0',
  );
});

test('izinsiz dolaylı bağımlılık bulunur', () => {
  const root = mkdtempSync(join(tmpdir(), 'tf-lisans-'));
  try {
    const pkg = join(root, 'packages', 'js', 'ornek');
    mkdirSync(pkg, { recursive: true });
    writeFileSync(
      join(pkg, 'package.json'),
      JSON.stringify({ name: 'ornek', dependencies: { a: '1' } }),
    );
    const a = join(root, 'node_modules', 'a');
    const b = join(root, 'node_modules', 'b');
    mkdirSync(a, { recursive: true });
    mkdirSync(b, { recursive: true });
    writeFileSync(
      join(a, 'package.json'),
      JSON.stringify({ name: 'a', version: '1.0.0', license: 'MIT', dependencies: { b: '1' } }),
    );
    writeFileSync(
      join(b, 'package.json'),
      JSON.stringify({ name: 'b', version: '2.0.0', license: 'AGPL-3.0' }),
    );
    const deps = collectRuntimeDeps(pkg, root);
    const bad = deps.filter((d) => !isAllowed(d.license)).map((d) => d.name);
    assert.deepEqual(bad, ['b']);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
