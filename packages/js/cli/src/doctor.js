// lanthra doctor (F11.9): every check says what is wrong and what to do about it.
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { detect, readJSON } from './detect.js';
import { dotnetChecks } from './dotnet.js';
import { agentDir, DEFAULT_ENDPOINT, depsFor, PHONE_NOTE, resolveProject } from './init.js';
import { LANTHRA_VERSION } from './pins.js';

const TIMEOUT_MS = 2500;

async function request(url, init = {}) {
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), TIMEOUT_MS);
  try {
    const r = await fetch(url, { ...init, signal: ctl.signal });
    const text = await r.text();
    let json;
    try {
      json = JSON.parse(text);
    } catch {
      /* not JSON */
    }
    return { status: r.status, headers: r.headers, text, json };
  } catch (e) {
    return { status: 0, error: e?.cause?.code ?? e?.name ?? String(e) };
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Where npm installed a package from, as the lockfile records it: a registry host, "a local copy"
 * (file: or a folder), or undefined when there is no npm lockfile.
 */
export function installedFrom(dir, name) {
  const lock = readJSON(join(dir, 'package-lock.json'));
  const entry = lock?.packages?.[`node_modules/${name}`];
  if (!entry) return undefined;
  if (entry.link || !entry.resolved || entry.resolved.startsWith('file:')) return 'a local copy';
  try {
    return new URL(entry.resolved).host;
  } catch {
    return undefined;
  }
}

/** Installed package.json, found the way Node finds it: node_modules folders up the tree. */
function installed(dir, name) {
  for (let d = dir; ; d = dirname(d)) {
    const pj = readJSON(join(d, 'node_modules', ...name.split('/'), 'package.json'));
    if (pj) return pj;
    if (dirname(d) === d) return undefined;
  }
}

const read = (dir, rel) => {
  if (!rel) return undefined;
  try {
    return readFileSync(join(dir, rel), 'utf8');
  } catch {
    return undefined;
  }
};

function npmPackageChecks(dir, info, add) {
  const wrong = [];
  const missing = [];
  for (const [name, want] of Object.entries(depsFor(info.stack))) {
    const pj = installed(dir, name);
    if (!pj) missing.push(name);
    else if (!name.startsWith('@lanthra/') && pj.version !== want)
      wrong.push(`${name} ${pj.version} (needs ${want})`);
  }
  if (missing.length) {
    add('packages', 'fail', 'Packages missing', missing.join(', '), 'Run: npx lanthra init --yes');
  } else if (wrong.length) {
    add(
      'packages',
      'fail',
      'OpenTelemetry versions do not match',
      `${wrong.join('; ')}. Mixed versions break tracing silently.`,
      'Run: npx lanthra init --yes  (it reinstalls the pinned set)',
    );
  } else {
    add('packages', 'ok', 'Packages installed with compatible versions');
  }
}

/** @returns {Promise<Array<{id: string, status: 'ok'|'warn'|'fail', title: string, detail?: string, fix?: string}>>} */
export async function doctor(dir, opts = {}) {
  const checks = [];
  const add = (id, status, title, detail, fix) => checks.push({ id, status, title, detail, fix });

  const info = detect(dir);
  const cfg = readJSON(join(dir, 'lanthra.config.json'));
  const endpoint = (opts.endpoint ?? cfg?.endpoint ?? DEFAULT_ENDPOINT).replace(/\/$/, '');
  const project = resolveProject(dir, info);
  const appUrl = (opts.appUrl ?? 'http://localhost:3000').replace(/\/$/, '');

  // 1. The project itself.
  if (info.stack === 'next' && info.router === 'app') {
    add('project', 'ok', `Next.js app with App Router (${info.pm.name})`);
  } else if (info.stack === 'node') {
    add('project', 'ok', `Node.js server with ${info.nodeServer} (${info.pm.name})`);
  } else if (info.stack === 'dotnet') {
    add('project', 'ok', `ASP.NET Core project (${info.csproj})`);
  } else if (info.stack === 'expo') {
    add(
      'project',
      'ok',
      `React Native app${info.mobileRouter === 'expo-router' ? ' with Expo Router' : ''} (${info.pm.name})`,
    );
  } else {
    add(
      'project',
      'fail',
      'Project not supported yet',
      info.problems.join(' '),
      'Run lanthra in a Next.js App Router project, a Node.js server project, an Expo app or an ASP.NET Core project.',
    );
  }
  if (cfg) add('config', 'ok', `lanthra.config.json: project "${project}"`);
  else
    add(
      'config',
      'warn',
      'No lanthra.config.json',
      `Using project "${project}".`,
      'Run: npx lanthra init',
    );

  // 2. Packages: present and on the pinned versions (R43). .NET has its own checks.
  if (info.stack === 'dotnet') checks.push(...dotnetChecks(info));
  else npmPackageChecks(dir, info, add);
  // Where the packages came from (npm, another registry, or a checkout via LANTHRA_PACKAGES_DIR).
  const lanthraPkg = Object.keys(depsFor(info.stack)).find((n) => n.startsWith('@lanthra/'));
  const from = lanthraPkg && installedFrom(dir, lanthraPkg);
  if (from) add('registry', 'ok', `Lanthra packages installed from ${from}`);

  // 3. Code hooks.
  if (info.stack === 'node') {
    const scripts = Object.values(info.pkg?.scripts ?? {}).join(' ');
    if (scripts.includes('@lanthra/node/register')) {
      add('register', 'ok', 'Your start script loads @lanthra/node/register');
    } else {
      add(
        'register',
        'fail',
        'Lanthra is not loaded when your server starts',
        'Node.js only records requests when Lanthra loads before the app.',
        'Start the server with: node --import @lanthra/node/register <entry file>  (npx lanthra init --yes does this for node/tsx scripts)',
      );
    }
  }
  const instr = info.stack === 'next' ? read(dir, info.instrumentation) : 'registerLanthra';
  if (!instr)
    add(
      'instrumentation',
      'fail',
      'No instrumentation file',
      'Next.js only loads Lanthra on the server through instrumentation.ts.',
      'Run: npx lanthra init --yes',
    );
  else if (!instr.includes('registerLanthra'))
    add(
      'instrumentation',
      'fail',
      `${info.instrumentation} does not call registerLanthra`,
      undefined,
      'Run: npx lanthra init --yes, or add `await registerLanthra()` inside register().',
    );
  else if (info.stack === 'next')
    add('instrumentation', 'ok', `${info.instrumentation} calls registerLanthra`);
  if (info.stack === 'expo') {
    const root = read(dir, info.layout);
    if (root?.includes('LanthraProvider'))
      add('layout', 'ok', `${info.layout} wraps the app in <LanthraProvider>`);
    else
      add(
        'layout',
        'fail',
        info.layout
          ? `${info.layout} does not use <LanthraProvider>`
          : 'No Expo Router root layout found',
        'Screens, touches and app errors are not recorded.',
        info.layout
          ? 'Run: npx lanthra init --yes'
          : 'Wrap your root component in <LanthraProvider> by hand.',
      );
  }
  const layout = info.stack === 'next' ? read(dir, info.layout) : 'LanthraBrowser';
  if (!layout)
    add(
      'layout',
      'fail',
      'No root layout found',
      undefined,
      'Create app/layout.tsx, then run npx lanthra init --yes.',
    );
  else if (!layout.includes('LanthraBrowser'))
    add(
      'layout',
      'fail',
      `${info.layout} does not render <LanthraBrowser />`,
      'Clicks and browser errors are not recorded.',
      'Run: npx lanthra init --yes',
    );
  else if (info.stack === 'next') add('layout', 'ok', `${info.layout} renders <LanthraBrowser />`);

  // 4. Server.
  const health = await request(`${endpoint}/healthz`);
  if (health.status !== 200) {
    add(
      'server',
      'fail',
      `Lanthra server not reachable at ${endpoint}`,
      health.error ? `(${health.error})` : `HTTP ${health.status}`,
      'Start it: npx lanthra dev',
    );
  } else {
    add('server', 'ok', `Server running at ${endpoint}`);
    const v = await request(`${endpoint}/api/version`);
    const sv = v.json?.surum;
    if (sv && sv !== 'dev' && sv.split('-')[0] !== LANTHRA_VERSION.split('-')[0]) {
      add(
        'version',
        'warn',
        `Server ${sv}, packages ${LANTHRA_VERSION}`,
        'Different versions usually work, but update both when you can.',
      );
    }
    if (v.json?.proje && v.json.proje !== project) {
      add(
        'panel-project',
        'warn',
        `The panel shows project "${v.json.proje}", this app sends "${project}"`,
        'You will not see this app in the panel.',
        `Restart the server from this folder with: npx lanthra dev  (or set LANTHRA_PROJECT=${project})`,
      );
    }

    // Browser -> server: the ingest endpoint must allow the app's origin (CORS). A phone sends
    // no Origin, so this only matters for a web build of a mobile app, checked with --app-url.
    const pre =
      (info.stack === 'expo' || info.stack === 'dotnet') && !opts.appUrl
        ? undefined
        : await request(`${endpoint}/ingest/browser`, {
            method: 'OPTIONS',
            headers: { Origin: appUrl, 'Access-Control-Request-Method': 'POST' },
          });
    // A .NET API has no page of its own: --app-url checks the front end that calls it.
    if (!pre) {
      if (info.stack === 'expo')
        add('phone', 'ok', 'Phones reach Lanthra through EXPO_PUBLIC_LANTHRA_ENDPOINT', PHONE_NOTE);
    } else if (pre.headers?.get('access-control-allow-origin') === appUrl) {
      add('cors', 'ok', `Browser data from ${appUrl} is accepted`);
    } else {
      add(
        'cors',
        'fail',
        `The server refuses browser data from ${appUrl}`,
        'Clicks will not reach Lanthra.',
        `Start the server with LANTHRA_ALLOWED_ORIGINS=${appUrl}, or use --app-url if your app runs elsewhere.`,
      );
    }

    // MCP: the agent's tools.
    const mcp = await request(`${endpoint}/mcp`, {
      method: 'POST',
      headers: {
        'content-type': 'application/json',
        accept: 'application/json, text/event-stream',
      },
      body: JSON.stringify({
        jsonrpc: '2.0',
        id: 1,
        method: 'initialize',
        params: {
          protocolVersion: '2025-06-18',
          capabilities: {},
          clientInfo: { name: 'lanthra-doctor', version: LANTHRA_VERSION },
        },
      }),
    });
    if (mcp.status === 200 && /serverInfo/.test(mcp.text ?? ''))
      add('mcp', 'ok', `Agent tools answer at ${endpoint}/mcp`);
    else
      add(
        'mcp',
        'fail',
        'Agent tools (MCP) do not answer',
        `HTTP ${mcp.status}`,
        'Update the server: npx lanthra dev',
      );

    // Data for this project.
    const tr = await request(
      `${endpoint}/api/traces?project=${encodeURIComponent(project)}&limit=1`,
    );
    const n = tr.json?.izler?.length ?? 0;
    if (n > 0) add('data', 'ok', `Data is arriving for "${project}"`);
    else
      add(
        'data',
        'warn',
        `No data yet for "${project}"`,
        'Expected right after setup.',
        info.stack === 'expo'
          ? 'Restart the app (npx expo start), open it and tap around once. On a phone, check EXPO_PUBLIC_LANTHRA_ENDPOINT.'
          : info.stack === 'dotnet'
            ? 'Restart the app (dotnet run) and call one of its endpoints once.'
            : info.stack === 'node'
              ? 'Restart your server with its dev or start script, then call one of its endpoints once.'
              : 'Restart your dev server (next dev) so it loads instrumentation, then open the app and click around once.',
      );
  }

  // 5. Agent registration: in a workspace the agent files sit at its root (init.js agentDir).
  const mcpPath = join(agentDir(dir), '.mcp.json');
  const reg = readJSON(mcpPath)?.mcpServers?.lanthra;
  if (!existsSync(mcpPath) || !reg)
    add(
      'agent',
      'warn',
      'Agent tools not registered in .mcp.json',
      undefined,
      'Run: npx lanthra init --yes, then restart your agent.',
    );
  else if (!String(reg.url).startsWith(`${endpoint}/mcp`))
    add(
      'agent',
      'warn',
      `.mcp.json points to ${reg.url}`,
      `The server is at ${endpoint}.`,
      'Run: npx lanthra init --yes',
    );
  else add('agent', 'ok', '.mcp.json registers the Lanthra tools');

  return checks;
}

export function formatChecks(checks) {
  const mark = { ok: '[ok]  ', warn: '[warn]', fail: '[fail]' };
  const out = [];
  for (const c of checks) {
    out.push(`${mark[c.status]} ${c.title}`);
    if (c.status !== 'ok' && c.detail) out.push(`       ${c.detail}`);
    if (c.status !== 'ok' && c.fix) out.push(`       Fix: ${c.fix}`);
  }
  const fails = checks.filter((c) => c.status === 'fail').length;
  const warns = checks.filter((c) => c.status === 'warn').length;
  out.push(
    '',
    fails
      ? `${fails} problem(s) to fix.`
      : warns
        ? 'Working, with notes above.'
        : 'Everything looks right.',
  );
  return out.join('\n');
}
