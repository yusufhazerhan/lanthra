// lanthra init (F11.2–F11.8): shows a plan, changes nothing without --yes, records every change
// in .lanthra/init.json so `lanthra init --undo` puts the project back exactly as it was.
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join, posix, relative, resolve, sep } from 'node:path';
import { detect, LOCKS, readJSON, workspaceRoot } from './detect.js';
import { dotnetSteps } from './dotnet.js';
import {
  configFile,
  diffLines,
  instrumentationFile,
  patchAgentsMd,
  patchClaudeSettings,
  patchCodexConfig,
  patchExpoLayout,
  patchGitignore,
  patchInstrumentation,
  patchLayout,
  patchMcp,
  patchNodeScripts,
} from './patch.js';
import {
  DEV_DEPS,
  LANTHRA_VERSION,
  LOCAL_EXTRAS,
  LOCAL_PACKAGE_DIRS,
  MOBILE_DEPS,
  NEXT_DEPS,
  NODE_DEPS,
} from './pins.js';

export const DEFAULT_ENDPOINT = 'http://localhost:4400';
const MANIFEST = '.lanthra/init.json';

const read = (dir, rel) => {
  try {
    return readFileSync(join(dir, rel), 'utf8');
  } catch {
    return undefined;
  }
};

/**
 * Where the agent files go: the workspace root in a monorepo, since agents are usually started
 * there (some workspaces keep their own .mcp.json at the root), otherwise the app folder.
 */
export const agentDir = (dir) => workspaceRoot(dir) ?? dir;

/** A project name already written in the hooks (a half-done or hand-made setup) wins over package.json. */
function projectInCode(dir, info) {
  if (info.stack === 'dotnet') {
    const program = posix.join(posix.dirname(info.csproj), 'Program.cs');
    return read(dir, program)?.match(/"lanthra\.project"\]\s*=\s*"([^"]+)"/)?.[1];
  }
  for (const rel of [info.instrumentation, info.layout]) {
    const m = rel && read(dir, rel)?.match(/project(?:\s*:\s*|=)\{?['"]([^'"]+)['"]/);
    if (m) return m[1];
  }
  return undefined;
}

/** Project name: config, then the name already in the hooks, then package.json. */
export function resolveProject(dir, info) {
  return (
    readJSON(join(dir, 'lanthra.config.json'))?.project ?? projectInCode(dir, info) ?? info.project
  );
}

/** The pinned runtime packages for a stack. */
export function depsFor(stack) {
  if (stack === 'node') return NODE_DEPS;
  if (stack === 'expo') return MOBILE_DEPS;
  if (stack === 'dotnet') return {}; // NuGet packages, added by hand (dotnet.js)
  return NEXT_DEPS;
}

/**
 * Where a phone finds Lanthra. Local mode listens on this computer only (127.0.0.1) and stays
 * that way: emulators reach it through their own name for the host, a real iPhone needs a server.
 */
export const PHONE_NOTE = [
  'Phones: set EXPO_PUBLIC_LANTHRA_ENDPOINT to the address that reaches Lanthra from where the app runs.',
  '  Web, iOS Simulator         http://localhost:4400 (default)',
  '  Android Emulator           http://10.0.2.2:4400',
  '  Android phone on USB       http://localhost:4400 after: adb reverse tcp:4400 tcp:4400',
  '  iPhone or phone on Wi-Fi   a Lanthra server in server mode, with a public ingest key',
].join('\n');

/** Missing or different versions from the pinned set. */
function missingDeps(pkg, wanted) {
  const have = { ...pkg?.devDependencies, ...pkg?.dependencies };
  return Object.entries(wanted)
    .filter(([name, v]) => {
      const cur = have[name];
      if (!cur) return true;
      if (cur.startsWith('file:') || cur.endsWith('.tgz')) return false; // local build of Lanthra
      return cur.replace(/^[\^~=]/, '') !== v;
    })
    .map(([name, v]) => ({ name, version: v }));
}

/**
 * Builds the plan. Pure apart from reading files.
 * @returns {{ info: ReturnType<typeof detect>, endpoint: string, project: string, ok: boolean,
 *   changes: Array<{action: string, path?: string, summary: string, before?: string, after?: string,
 *   deps?: Array<{name: string, version: string}>, dev?: boolean, reason?: string}> }}
 */
export function plan(dir, opts = {}) {
  const info = detect(dir);
  const endpoint = (opts.endpoint ?? DEFAULT_ENDPOINT).replace(/\/$/, '');
  const existingConfig = readJSON(join(dir, 'lanthra.config.json'));
  const project =
    opts.project ?? existingConfig?.project ?? projectInCode(dir, info) ?? info.project;
  const changes = [];
  const ok =
    (info.stack === 'next' && info.router === 'app') ||
    info.stack === 'node' ||
    info.stack === 'expo' ||
    info.stack === 'dotnet';
  if (!ok) return { info, endpoint, project, ok, changes };
  if (info.stack === 'dotnet') changes.push(...dotnetSteps(info, project, endpoint));

  const deps = missingDeps(info.pkg, depsFor(info.stack));
  if (deps.length) {
    changes.push({
      action: 'install',
      summary: `${deps.length} package${deps.length === 1 ? '' : 's'}`,
      deps,
      dev: false,
    });
  }
  // A .NET project has no package.json; the command runs through npx.
  const devDeps = info.stack === 'dotnet' ? [] : missingDeps(info.pkg, DEV_DEPS);
  if (devDeps.length) {
    changes.push({ action: 'install', summary: 'the lanthra command', deps: devDeps, dev: true });
  }

  const add = (path, before, r, what) => {
    // Patches work on LF text; a CRLF file gets its line endings back.
    if (r.after && before?.includes('\r\n')) r.after = r.after.replace(/\r?\n/g, '\r\n');
    if (r.skip) changes.push({ action: 'skip', path, summary: r.skip });
    else if (r.manual) changes.push({ action: 'manual', path, summary: what, reason: r.manual });
    else
      changes.push({
        action: before === undefined ? 'create' : 'patch',
        path,
        summary: what,
        before,
        after: r.after,
      });
  };

  if (info.stack === 'node') {
    const pkgBefore = read(dir, 'package.json');
    add('package.json', pkgBefore, patchNodeScripts(pkgBefore), 'start Lanthra before your server');
  }

  // Server side: instrumentation hook (Next.js).
  const instrPath =
    info.stack !== 'next'
      ? undefined
      : (info.instrumentation ??
        posix.join(info.srcDir, info.ts ? 'instrumentation.ts' : 'instrumentation.js'));
  const instrBefore = instrPath && read(dir, instrPath);
  if (instrPath)
    add(
      instrPath,
      instrBefore,
      instrBefore === undefined
        ? { after: instrumentationFile(project, info.ts) }
        : patchInstrumentation(instrBefore, project),
      'record server requests, data calls and errors',
    );

  // Phone side: the Expo Router root layout (docs/06).
  if (info.stack === 'expo') {
    if (info.layout) {
      const before = read(dir, info.layout);
      add(
        info.layout,
        before,
        patchExpoLayout(before, project),
        'record screens, touches and app errors',
      );
    } else {
      changes.push({
        action: 'manual',
        path: 'App.tsx',
        summary: 'record screens, touches and app errors',
        reason:
          'no Expo Router layout (app/_layout.tsx) found; wrap your root component in <LanthraProvider project="' +
          project +
          '"> and call lanthra.setScreen(name) when the screen changes.',
      });
    }
  }

  // Browser side: root layout (Next.js). Plain Node apps load @lanthra/browser themselves.
  if (info.stack === 'next' && !info.layout) {
    changes.push({
      action: 'manual',
      path: posix.join(info.appDir ?? 'app', 'layout.tsx'),
      summary: 'record clicks, screens and browser errors',
      reason:
        'no single root layout found; add <LanthraBrowser /> from @lanthra/next/client inside <body> of each root layout by hand.',
    });
  } else if (info.stack === 'next') {
    const layoutBefore = read(dir, info.layout);
    add(
      info.layout,
      layoutBefore,
      patchLayout(layoutBefore, project),
      'record clicks, screens and browser errors',
    );
  }

  // Agent connection, config and local state. Paths stay relative to the app folder
  // ("../../.mcp.json" in a workspace) so the plan shows exactly where each file is.
  const agentRel = relative(dir, agentDir(dir)).replaceAll('\\', '/');
  const at = (name) => (agentRel ? posix.join(agentRel, name) : name);
  const mcpBefore = read(dir, at('.mcp.json'));
  add(
    at('.mcp.json'),
    mcpBefore,
    patchMcp(mcpBefore, `${endpoint}/mcp?project=${encodeURIComponent(project)}`),
    'give your agent the Lanthra tools',
  );
  const cfgBefore = read(dir, 'lanthra.config.json');
  if (cfgBefore === undefined) {
    add(
      'lanthra.config.json',
      undefined,
      { after: configFile(project, endpoint, opts.hooks !== false, info.stack) },
      'project name and server address',
    );
  } else {
    changes.push({ action: 'skip', path: 'lanthra.config.json', summary: 'already exists' });
  }
  // Agent hooks: new problems reach the agent session without the user asking (docs/09 §3).
  if (opts.hooks === false || existingConfig?.agent?.hooks === false) {
    changes.push({ action: 'skip', path: '.claude/settings.json', summary: 'hooks turned off' });
  } else {
    const csBefore = read(dir, at('.claude/settings.json'));
    add(
      at('.claude/settings.json'),
      csBefore,
      patchClaudeSettings(csBefore, endpoint, project),
      'tell Claude Code about new problems as they happen',
    );
  }
  const codexBefore = read(dir, at('.codex/config.toml'));
  add(
    at('.codex/config.toml'),
    codexBefore,
    patchCodexConfig(codexBefore, `${endpoint}/mcp`),
    'give Codex the Lanthra tools',
  );
  const agentsBefore = read(dir, at('AGENTS.md'));
  if (agentsBefore !== undefined) {
    add(
      at('AGENTS.md'),
      agentsBefore,
      patchAgentsMd(agentsBefore),
      'tell agents the Lanthra tools exist',
    );
  }
  const giBefore = read(dir, '.gitignore');
  add('.gitignore', giBefore, patchGitignore(giBefore), 'keep Lanthra local state out of git');

  return { info, endpoint, project, ok, changes };
}

// ---------------------------------------------------------------- printing

const pmLabel = { npm: 'npm', pnpm: 'pnpm', yarn: 'Yarn', bun: 'Bun', dotnet: 'dotnet' };

export function formatPlan(p) {
  const { info } = p;
  const out = [];
  if (!p.ok) {
    out.push('Lanthra cannot set up this project yet:');
    for (const pr of info.problems) out.push(`  - ${pr}`);
    return out.join('\n');
  }
  const router = info.router === 'app' ? 'App Router' : info.router;
  const stackLabel =
    info.stack === 'node'
      ? `Node.js, ${info.nodeServer}`
      : info.stack === 'expo'
        ? `React Native, ${info.mobileRouter === 'expo-router' ? 'Expo Router' : 'no Expo Router'}`
        : info.stack === 'dotnet'
          ? `ASP.NET Core, ${info.csproj}`
          : `Next.js ${info.nextVersion ?? ''}, ${router}`;
  out.push(`Lanthra setup plan for "${p.project}" (${stackLabel}, ${pmLabel[info.pm.name]})`, '');
  let n = 0;
  for (const c of p.changes) {
    if (c.action === 'skip') continue;
    n++;
    if (c.action === 'install') {
      out.push(`${n}. install  ${c.summary}${c.dev ? ' (dev)' : ''}, exact versions`);
      out.push(`   ${c.deps.map((d) => `${d.name}@${d.version}`).join(' ')}`);
    } else if (c.action === 'manual') {
      out.push(`${n}. by hand  ${c.path}: ${c.reason}`);
    } else {
      out.push(`${n}. ${c.action.padEnd(7)}  ${c.path}  (${c.summary})`);
      for (const d of diffLines(c.before, c.after)) {
        if (d.text.trim() === '') continue;
        out.push(`   ${d.sign} ${d.text}`);
      }
    }
    out.push('');
  }
  const skipped = p.changes.filter((c) => c.action === 'skip');
  if (skipped.length) {
    out.push(`Already done: ${skipped.map((c) => `${c.path} (${c.summary})`).join('; ')}`, '');
  }
  if (info.stack === 'expo') out.push(PHONE_NOTE, '');
  if (n === 0) out.push('Nothing to change: Lanthra is already set up here.');
  else out.push('Nothing has been changed yet. To apply this plan run:  npx lanthra init --yes');
  return out.join('\n');
}

// ---------------------------------------------------------------- applying

function run(cmd, args, cwd) {
  const win = process.platform === 'win32';
  const quoted = win ? args.map((a) => (/[\s&|<>^"]/.test(a) ? `"${a}"` : a)) : args;
  const r = spawnSync(cmd, quoted, { cwd, stdio: 'inherit', shell: win });
  return r.status === 0;
}

function addArgs(pm, dev) {
  switch (pm) {
    case 'pnpm':
      return ['add', '--save-exact', ...(dev ? ['-D'] : [])];
    case 'yarn':
      return ['add', '--exact', ...(dev ? ['-D'] : [])];
    case 'bun':
      return ['add', '--exact', ...(dev ? ['-d'] : [])];
    default:
      return ['install', '--save-exact', ...(dev ? ['--save-dev'] : [])];
  }
}

/**
 * Package specs for `deps`. Lanthra packages come from LANTHRA_PACKAGES_DIR (a checkout's
 * packages/js) when set: they are packed into .lanthra/packages so the install is the same one a
 * user gets from the registry.
 */
function specs(dir, deps, log) {
  const local = process.env.LANTHRA_PACKAGES_DIR;
  const out = [];
  const all = [...deps];
  if (local) {
    for (const d of deps)
      for (const x of LOCAL_EXTRAS[d.name] ?? []) all.push({ name: x, version: LANTHRA_VERSION });
  }
  for (const d of all) {
    const folder = LOCAL_PACKAGE_DIRS[d.name];
    if (!local || !folder) {
      out.push(`${d.name}@${d.version}`);
      continue;
    }
    const dest = join(dir, '.lanthra', 'packages');
    mkdirSync(dest, { recursive: true });
    const src = resolve(local, folder);
    log(`Packing ${d.name} from ${src}`);
    const win = process.platform === 'win32';
    const r = spawnSync(
      'npm',
      ['pack', '--silent', '--pack-destination', win ? `"${dest}"` : dest],
      {
        cwd: src,
        shell: win,
        encoding: 'utf8',
      },
    );
    if (r.status !== 0) throw new Error(`npm pack failed for ${d.name}: ${r.stderr}`);
    const file = r.stdout.trim().split(/\r?\n/).pop();
    out.push(`./${relative(dir, join(dest, file)).replaceAll('\\', '/')}`);
  }
  return out;
}

/** Applies a plan. Returns {ok, manual} and leaves .lanthra/init.json for undo. */
export function apply(dir, p, log = console.log) {
  if (!p.ok) throw new Error('this project is not supported yet');
  const manifestPath = join(dir, MANIFEST);
  const prior = readJSON(manifestPath);
  const files = prior?.files ?? {};
  // In a workspace the install rewrites the root lockfile, often re-resolving other apps'
  // packages too; undo puts it back.
  let wsLock = prior?.wsLock;
  const remember = (rel) => {
    if (rel in files) return; // keep the oldest copy: undo returns to before the first init
    files[rel] = read(dir, rel) ?? null;
  };
  const save = () => {
    mkdirSync(dirname(manifestPath), { recursive: true });
    writeFileSync(
      manifestPath,
      `${JSON.stringify({ version: 1, lanthra: LANTHRA_VERSION, pm: p.info.pm.name, created: prior?.created ?? new Date().toISOString(), files, wsLock }, null, 2)}\n`,
    );
  };

  // Record everything that may change before touching anything.
  const installs = p.changes.filter((c) => c.action === 'install');
  if (installs.length) {
    remember('package.json');
    if (p.info.pm.lock) remember(p.info.pm.lock);
    else if (!wsLock) {
      const ws = workspaceRoot(dir);
      const name = ws && LOCKS.find((n) => existsSync(join(ws, n)));
      if (name) wsLock = { name, before: readFileSync(join(ws, name), 'utf8') };
    }
  }
  for (const c of p.changes) if (c.action === 'create' || c.action === 'patch') remember(c.path);
  save();

  for (const c of p.changes) {
    if (c.action !== 'create' && c.action !== 'patch') continue;
    const abs = join(dir, c.path);
    mkdirSync(dirname(abs), { recursive: true });
    writeFileSync(abs, c.after);
    log(`${c.action === 'create' ? 'Created' : 'Updated'} ${c.path}`);
  }
  for (const c of installs) {
    const list = specs(dir, c.deps, log);
    log(`Installing ${c.dev ? 'dev ' : ''}packages with ${p.info.pm.name}...`);
    if (!run(p.info.pm.name, [...addArgs(p.info.pm.name, c.dev), ...list], dir)) {
      throw new Error(
        `${p.info.pm.name} could not install the packages. Run \`npx lanthra init --undo\` to roll back, or retry.`,
      );
    }
  }
  return { ok: true, manual: p.changes.filter((c) => c.action === 'manual') };
}

/** Puts every file init touched back the way it was, then re-syncs node_modules. */
export function undo(dir, log = console.log) {
  const manifestPath = join(dir, MANIFEST);
  const m = readJSON(manifestPath);
  if (!m) throw new Error('nothing to undo: no .lanthra/init.json here');
  // The manifest sits in the project folder, so a cloned repository could carry a crafted one:
  // only known package managers run, and only files inside the project are touched (F13.7).
  // In a workspace that is the workspace root found here again, where the agent files went.
  if (!['npm', 'pnpm', 'yarn', 'bun'].includes(m.pm))
    throw new Error(`unknown package manager in manifest: ${m.pm}`);
  const root = resolve(agentDir(dir));
  for (const rel of Object.keys(m.files ?? {})) {
    const abs = resolve(dir, rel);
    if (abs !== root && !abs.startsWith(root + sep))
      throw new Error(`manifest points outside the project: ${rel}`);
  }
  // The workspace lockfile: only a known lockfile name, only at the workspace root found again
  // here, never a path from the manifest (F13.7).
  let wsLockPath;
  if (m.wsLock) {
    const ws = workspaceRoot(dir);
    if (!ws || !LOCKS.includes(m.wsLock.name) || typeof m.wsLock.before !== 'string')
      throw new Error('manifest names a workspace lockfile this folder does not have');
    wsLockPath = join(ws, m.wsLock.name);
  }
  for (const [rel, before] of Object.entries(m.files)) {
    const abs = join(dir, rel);
    if (before === null) {
      if (existsSync(abs)) {
        rmSync(abs);
        log(`Removed ${rel}`);
        // Folders init created for the file (.claude/, .codex/) go too, once empty.
        for (let d = dirname(abs); d !== root && d.startsWith(root + sep); d = dirname(d)) {
          if (readdirSync(d).length > 0) break;
          rmSync(d, { recursive: true });
        }
      }
    } else if (read(dir, rel) !== before) {
      writeFileSync(abs, before);
      log(`Restored ${rel}`);
    }
  }
  rmSync(manifestPath);
  rmSync(join(dir, '.lanthra', 'packages'), { recursive: true, force: true });
  const stateDir = join(dir, '.lanthra');
  if (existsSync(stateDir) && readdirSync(stateDir).length === 0)
    rmSync(stateDir, { recursive: true });
  if (wsLockPath) {
    writeFileSync(wsLockPath, m.wsLock.before);
    log(`Restored ${m.wsLock.name} in the workspace root`);
  }
  if ('package.json' in m.files) {
    log(`Re-syncing packages with ${m.pm}...`);
    if (!run(m.pm, ['install'], dir))
      throw new Error(`${m.pm} install failed; run it yourself to finish.`);
    // The re-sync may write a lockfile the project did not have before init.
    for (const [rel, before] of Object.entries(m.files)) {
      if (before === null && existsSync(join(dir, rel))) rmSync(join(dir, rel));
    }
  }
  return { ok: true };
}
