// Stack detection (F11.1): reads the project folder, never writes.
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join, posix, resolve } from 'node:path';
import { findWebProject } from './dotnet.js';

const first = (dir, names) => names.find((n) => existsSync(join(dir, n)));

export function readJSON(path) {
  try {
    return JSON.parse(readFileSync(path, 'utf8'));
  } catch {
    return undefined;
  }
}

/** Turns a package name into a project id: "@acme/Shop App" -> "shop-app". */
export function projectId(name) {
  const base = String(name ?? '')
    .replace(/^@[^/]+\//, '')
    .toLowerCase()
    .replace(/[^a-z0-9._-]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return base || 'my-app';
}

export const LOCKS = ['pnpm-lock.yaml', 'yarn.lock', 'bun.lock', 'bun.lockb', 'package-lock.json'];
const pmOf = (lock) =>
  lock === 'pnpm-lock.yaml'
    ? 'pnpm'
    : lock === 'yarn.lock'
      ? 'yarn'
      : lock?.startsWith('bun.')
        ? 'bun'
        : 'npm';

/**
 * The package manager. In a workspace the lockfile sits at the workspace root; `lock` is then
 * undefined because it is outside the project folder (init's undo re-syncs it instead).
 */
export function packageManager(dir, ws = workspaceRoot(dir)) {
  const lock = first(dir, LOCKS);
  if (lock) return { name: pmOf(lock), lock };
  const wsLock = ws && first(ws, LOCKS);
  if (wsLock) return { name: pmOf(wsLock), lock: undefined };
  if (ws && existsSync(join(ws, 'pnpm-workspace.yaml'))) return { name: 'pnpm', lock: undefined };
  return { name: 'npm', lock: 'package-lock.json' };
}

const isWorkspace = (d) =>
  existsSync(join(d, 'pnpm-workspace.yaml')) ||
  Boolean(readJSON(join(d, 'package.json'))?.workspaces);

/**
 * The workspace (monorepo) root above dir: the nearest parent with pnpm-workspace.yaml or a
 * package.json "workspaces" field, not past the git root (apps/api in a pnpm workspace).
 */
export function workspaceRoot(dir) {
  let d = resolve(dir);
  if (existsSync(join(d, '.git'))) return undefined;
  for (let i = 0; i < 6; i++) {
    const up = dirname(d);
    if (up === d) return undefined;
    d = up;
    if (isWorkspace(d)) return d;
    if (existsSync(join(d, '.git'))) return undefined;
  }
  return undefined;
}

const STACK_LABEL = { next: 'Next.js', expo: 'Expo', dotnet: 'ASP.NET Core' };

/** Supported apps up to two folders below a workspace root, e.g. "apps/api (fastify)". */
export function workspaceApps(dir) {
  const found = [];
  const walk = (rel, depth) => {
    let entries;
    try {
      entries = readdirSync(join(dir, rel), { withFileTypes: true });
    } catch {
      return;
    }
    for (const e of entries) {
      if (!e.isDirectory() || e.name === 'node_modules' || e.name.startsWith('.')) continue;
      const p = rel ? posix.join(rel, e.name) : e.name;
      if (existsSync(join(dir, p, 'package.json'))) {
        const info = detect(join(dir, p));
        if (info.problems.length === 0)
          found.push(`${p} (${STACK_LABEL[info.stack] ?? info.nodeServer})`);
      } else if (depth < 1) walk(p, depth + 1);
    }
  };
  walk('', 0);
  return found;
}

/**
 * @returns {{
 *   dir: string, pkg: any, stack: 'next' | 'node' | 'expo' | 'dotnet' | 'unknown', nextVersion?: string, router: 'app' | 'pages' | 'none',
 *   csproj?: string, csprojText?: string,
 *   mobileRouter?: 'expo-router' | 'none',
 *   srcDir: string, appDir?: string, ts: boolean, pm: {name: string, lock: string},
 *   instrumentation?: string, layout?: string, supabase: boolean, project: string, problems: string[]
 * }}
 */
const LAYOUTS = ['layout.tsx', 'layout.jsx', 'layout.js', 'layout.ts'];

/**
 * The App Router root layout: app/layout.*, or the one inside a route group (app/(site)/layout.*)
 * when the app has no top-level layout. Several root layouts (one per group) stay a manual step.
 */
function rootLayout(dir, appRel) {
  const top = first(
    dir,
    LAYOUTS.map((f) => posix.join(appRel, f)),
  );
  if (top) return top;
  let groups = [];
  try {
    groups = readdirSync(join(dir, appRel), { withFileTypes: true })
      .filter((e) => e.isDirectory() && /^\(.+\)$/.test(e.name))
      .map((e) =>
        first(
          dir,
          LAYOUTS.map((f) => posix.join(appRel, e.name, f)),
        ),
      )
      .filter(Boolean);
  } catch {
    return undefined;
  }
  return groups.length === 1 ? groups[0] : undefined;
}

export function detect(dir) {
  const problems = [];
  const pkg = readJSON(join(dir, 'package.json'));
  // ASP.NET Core back ends (docs/06); a JS app in the same folder wins.
  const web = pkg ? undefined : findWebProject(dir);
  if (web) {
    return {
      dir,
      pkg: undefined,
      stack: 'dotnet',
      router: 'none',
      srcDir: '',
      ts: false,
      pm: { name: 'dotnet', lock: '' },
      supabase: false,
      csproj: web.csproj,
      csprojText: web.text,
      project: projectId(posix.basename(web.csproj, '.csproj')),
      problems,
    };
  }
  if (!pkg) {
    return {
      dir,
      pkg: undefined,
      stack: 'unknown',
      router: 'none',
      srcDir: '',
      ts: false,
      pm: packageManager(dir),
      supabase: false,
      project: 'my-app',
      problems: [
        'No package.json or ASP.NET Core project (.csproj) in this folder. Run lanthra in your app folder.',
      ],
    };
  }
  const ws = workspaceRoot(dir);
  const deps = { ...pkg.devDependencies, ...pkg.dependencies };
  // Next.js first; plain Node servers (F10.A) second.
  const nodeServer = [
    'express',
    'fastify',
    'koa',
    '@nestjs/core',
    'hono',
    '@hono/node-server',
  ].find((d) => deps[d]);
  // React Native and Expo apps (docs/06); a repo with both an app and a Next.js site is
  // set up as the Next.js site.
  const mobile = Boolean(deps.expo || deps['react-native']);
  const stack = deps.next ? 'next' : mobile ? 'expo' : nodeServer ? 'node' : 'unknown';
  if (stack === 'unknown' && isWorkspace(dir)) {
    const apps = workspaceApps(dir);
    problems.push(
      apps.length
        ? `This is a workspace (monorepo). Run lanthra in the app folder you want to watch: ${apps.join(', ')}.`
        : 'This is a workspace (monorepo) and none of its apps is a supported stack.',
    );
  } else if (stack === 'unknown') {
    problems.push(
      'No supported stack found: Lanthra supports Next.js (App Router), Node.js servers (Express, Fastify, Koa, NestJS, Hono), React Native with Expo and ASP.NET Core.',
    );
  }
  const mobileRouter =
    stack === 'expo' ? (deps['expo-router'] ? 'expo-router' : 'none') : undefined;

  // Next.js reads app/ and instrumentation from src/ when the project uses a src folder.
  const srcDir =
    existsSync(join(dir, 'src', 'app')) || existsSync(join(dir, 'src', 'pages')) ? 'src' : '';
  const appRel = posix.join(srcDir, 'app');
  const pagesRel = posix.join(srcDir, 'pages');
  const router = existsSync(join(dir, appRel))
    ? 'app'
    : existsSync(join(dir, pagesRel))
      ? 'pages'
      : 'none';
  if (stack === 'next' && router === 'pages') {
    problems.push('Pages Router is not supported yet; Lanthra needs the App Router (app/layout).');
  }
  const ts = existsSync(join(dir, 'tsconfig.json'));
  const instrumentation = first(
    dir,
    ['instrumentation.ts', 'instrumentation.js', 'instrumentation.mjs'].map((f) =>
      posix.join(srcDir, f),
    ),
  );
  const layout =
    stack === 'expo'
      ? first(
          dir,
          ['app', 'src/app'].flatMap((d) =>
            ['_layout.tsx', '_layout.jsx', '_layout.js'].map((f) => posix.join(d, f)),
          ),
        )
      : router === 'app'
        ? rootLayout(dir, appRel)
        : undefined;

  return {
    dir,
    pkg,
    stack,
    nextVersion: deps.next,
    nodeServer,
    mobileRouter,
    router,
    srcDir,
    appDir: router === 'app' ? appRel : undefined,
    ts,
    pm: packageManager(dir, ws),
    instrumentation,
    layout,
    supabase: Boolean(deps['@supabase/supabase-js'] || deps['@supabase/ssr']),
    project: workspaceProject(ws, pkg.name),
    problems,
  };
}

/**
 * In a workspace, "@demo/api" alone would be "api", which clashes with every other app's api
 * on one Lanthra server; the workspace name goes in front ("demo-api").
 */
function workspaceProject(ws, name) {
  const base = projectId(name);
  const rootName = ws && readJSON(join(ws, 'package.json'))?.name;
  if (!rootName) return base;
  const root = projectId(rootName);
  return base === root || base.startsWith(`${root}-`) ? base : `${root}-${base}`;
}
