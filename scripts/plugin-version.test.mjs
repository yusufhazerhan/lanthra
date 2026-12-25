// The Claude Code plugin must run an exact lanthra version, the one it was released with: the plugin
// directory does not accept npx with a range or @latest.
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const plugin = fileURLToPath(new URL('../plugin', import.meta.url));

test('plugin skills pin lanthra to the plugin version', () => {
  const { version } = JSON.parse(
    readFileSync(join(plugin, '.claude-plugin', 'plugin.json'), 'utf8'),
  );
  const found = [];
  for (const skill of readdirSync(join(plugin, 'skills'))) {
    const s = readFileSync(join(plugin, 'skills', skill, 'SKILL.md'), 'utf8');
    for (const m of s.matchAll(/\blanthra@([^\s`]+)/g)) found.push(`${skill}: ${m[1]}`);
  }
  assert.deepEqual(found, [`setup: ${version}`, `setup: ${version}`]);
});
