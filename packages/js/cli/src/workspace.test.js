// Workspaces (monorepos): package manager, project name and the root folder.
import assert from 'node:assert/strict';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { detect, workspaceRoot } from './detect.js';
import { apply, depsFor, plan, undo } from './init.js';
import { DEV_DEPS } from './pins.js';

const json = (path, v) => writeFileSync(path, JSON.stringify(v));

/** A pnpm workspace: apps/api (Fastify), apps/web (Next.js), packages/shared. */
function pnpmWorkspace() {
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-ws-'));
  mkdirSync(join(dir, '.git'));
  writeFileSync(join(dir, 'pnpm-workspace.yaml'), "packages:\n  - 'apps/*'\n  - 'packages/*'\n");
  writeFileSync(join(dir, 'pnpm-lock.yaml'), "lockfileVersion: '9.0'\n");
  json(join(dir, 'package.json'), { name: 'demo', private: true });
  for (const [rel, pkg] of [
    [
      'apps/api',
      { name: '@demo/api', dependencies: { fastify: '^5.0.0', '@demo/shared': 'workspace:*' } },
    ],
    ['apps/web', { name: '@demo/web', dependencies: { next: '15.0.0' } }],
    ['packages/shared', { name: '@demo/shared' }],
  ]) {
    mkdirSync(join(dir, rel), { recursive: true });
    json(join(dir, rel, 'package.json'), pkg);
  }
  mkdirSync(join(dir, 'apps/web/app'));
  writeFileSync(join(dir, 'apps/web/app/layout.tsx'), 'export default function L() {}\n');
  return dir;
}

test('an app inside a pnpm workspace uses pnpm and a project name with the workspace in front', () => {
  const dir = pnpmWorkspace();
  const api = join(dir, 'apps', 'api');
  assert.equal(workspaceRoot(api), dir);
  const info = detect(api);
  assert.equal(info.stack, 'node');
  assert.deepEqual(info.pm, { name: 'pnpm', lock: undefined });
  assert.equal(info.project, 'demo-api');
  const p = plan(api);
  assert.equal(p.ok, true);
  assert.equal(p.project, 'demo-api');
});

test('the workspace root lists the apps to choose from instead of failing silently', () => {
  const dir = pnpmWorkspace();
  const info = detect(dir);
  assert.equal(info.stack, 'unknown');
  assert.match(info.problems[0], /workspace \(monorepo\)/);
  assert.match(info.problems[0], /apps\/api \(fastify\)/);
  assert.match(info.problems[0], /apps\/web \(Next\.js\)/);
  assert.doesNotMatch(info.problems[0], /packages\/shared/);
});

test('a lone app keeps its own name and lockfile; the search stops at the git root', () => {
  const outer = pnpmWorkspace();
  const dir = join(outer, 'apps', 'solo');
  mkdirSync(join(dir, '.git'), { recursive: true });
  json(join(dir, 'package.json'), { name: '@acme/shop', dependencies: { express: '^5.0.0' } });
  writeFileSync(join(dir, 'package-lock.json'), '{}');
  assert.equal(workspaceRoot(dir), undefined);
  const info = detect(dir);
  assert.equal(info.project, 'shop');
  assert.deepEqual(info.pm, { name: 'npm', lock: 'package-lock.json' });
});

test('npm workspaces ("workspaces" in package.json) are found too', () => {
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-ws-'));
  json(join(dir, 'package.json'), { name: 'shop', workspaces: ['apps/*'] });
  writeFileSync(join(dir, 'package-lock.json'), '{}');
  mkdirSync(join(dir, 'apps', 'shop-api'), { recursive: true });
  json(join(dir, 'apps', 'shop-api', 'package.json'), {
    name: 'shop-api',
    dependencies: { express: '^5.0.0' },
  });
  const info = detect(join(dir, 'apps', 'shop-api'));
  assert.equal(info.project, 'shop-api', 'no doubled prefix');
  assert.equal(info.pm.name, 'npm');
  assert.equal(info.pm.lock, undefined);
});

// Agents are started at the repository root; a workspace may already have its own .mcp.json there.
test('agent files go to the workspace root, merged, and undo takes back only what init added', () => {
  const dir = pnpmWorkspace();
  const mcp = { mcpServers: { other: { type: 'http', url: 'https://example.test/mcp' } } };
  json(join(dir, '.mcp.json'), mcp);
  const api = join(dir, 'apps', 'api');
  // Already installed and wired, so apply only writes files (no package manager run).
  json(join(api, 'package.json'), {
    name: '@demo/api',
    scripts: { dev: 'node --import @lanthra/node/register src/index.js' },
    dependencies: { fastify: '^5.0.0', ...depsFor('node') },
    devDependencies: DEV_DEPS,
  });
  const p = plan(api, { project: 'demo-api' });
  const paths = p.changes
    .filter((c) => c.action === 'create' || c.action === 'patch')
    .map((c) => c.path);
  assert.ok(paths.includes('../../.mcp.json'), paths.join(', '));
  assert.ok(paths.includes('../../.claude/settings.json'));
  assert.ok(
    paths.includes('lanthra.config.json'),
    'the runtime reads the config from the app folder',
  );
  assert.ok(!paths.includes('.mcp.json'));

  apply(api, p, () => {});
  const merged = JSON.parse(readFileSync(join(dir, '.mcp.json'), 'utf8'));
  assert.deepEqual(merged.mcpServers.other, mcp.mcpServers.other);
  assert.match(merged.mcpServers.lanthra.url, /project=demo-api/);
  assert.ok(existsSync(join(dir, '.codex', 'config.toml')));

  undo(api, () => {});
  assert.deepEqual(JSON.parse(readFileSync(join(dir, '.mcp.json'), 'utf8')), mcp);
  assert.ok(!existsSync(join(dir, '.codex')), 'folders init created at the root go too');
  assert.ok(!existsSync(join(dir, '.claude')));
  assert.ok(!existsSync(join(api, 'lanthra.config.json')));
});
