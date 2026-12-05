import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { findSecret, forbiddenPath, isFixture } from './secrets.mjs';

const guard = fileURLToPath(new URL('./claude-guard.mjs', import.meta.url));
const runGuard = (input) =>
  spawnSync(process.execPath, [guard], {
    input: JSON.stringify(input),
    encoding: 'utf8',
    env: { ...process.env, CLAUDE_PROJECT_DIR: 'C:/repo' },
  });

// Built at runtime so this file itself holds no literal secret.
const fakeStripe = ['sk', 'live', 'abcdefghijklmnop1234'].join('_');

test('guard blocks secrets, .env and generated output', () => {
  let r = runGuard({
    tool_name: 'Write',
    tool_input: { file_path: 'C:/repo/app/lib/pay.ts', content: `const k = "${fakeStripe}";` },
  });
  assert.equal(r.status, 2);
  assert.match(r.stderr, /Stripe live key/);
  r = runGuard({
    tool_name: 'Edit',
    tool_input: { file_path: 'C:/repo/examples/x/.env.local', new_string: 'A=1' },
  });
  assert.equal(r.status, 2);
  r = runGuard({
    tool_name: 'Write',
    tool_input: { file_path: 'C:/repo/server/internal/web/dist/index.html', content: '<p>' },
  });
  assert.equal(r.status, 2);
  r = runGuard({
    tool_name: 'Write',
    tool_input: { file_path: 'C:/repo/packages/js/next/dist/index.js', content: '' },
  });
  assert.equal(r.status, 2);
});

test('guard lets ordinary edits and test fixtures through', () => {
  assert.equal(
    runGuard({ tool_input: { file_path: 'C:/repo/server/x.go', new_string: 'package x' } }).status,
    0,
  );
  assert.equal(
    runGuard({ tool_input: { file_path: 'C:/repo/.env.example', content: 'LANTHRA_KEY=' } }).status,
    0,
  );
  assert.equal(
    runGuard({ tool_input: { file_path: 'C:/repo/server/scrub/pii_test.go', content: fakeStripe } })
      .status,
    0,
  );
  assert.equal(runGuard('not json').status, 0);
});

test('secret patterns', () => {
  assert.ok(findSecret(`x ${fakeStripe}`));
  assert.ok(findSecret('-----BEGIN RSA PRIVATE KEY-----'));
  assert.equal(findSecret('lth_pub_shortpublic and trace 5b8efff798038103d269b633813fc60c'), null);
  assert.ok(isFixture('server/internal/ingest/leak_test.go'));
  assert.equal(forbiddenPath('ui/src/routes/+page.svelte'), '');
});
