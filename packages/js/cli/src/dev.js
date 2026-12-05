// lanthra dev (F11.7): starts the local server for this project. The server is a Go binary shipped in
// a per-platform npm package (F0.17), so no Docker is needed.
import { spawn, spawnSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { detect, readJSON } from './detect.js';
import { DEFAULT_ENDPOINT, PHONE_NOTE, resolveProject } from './init.js';

const exe = process.platform === 'win32' ? 'lanthra-server.exe' : 'lanthra-server';
export const platformPackage = `@lanthra/server-${process.platform}-${process.arch}`;

/** Finds the server binary: LANTHRA_BIN, the platform package, then PATH. */
export function findServer(dir) {
  if (process.env.LANTHRA_BIN)
    return existsSync(process.env.LANTHRA_BIN) ? process.env.LANTHRA_BIN : undefined;
  const bases = [join(dir, 'package.json'), fileURLToPath(import.meta.url)];
  for (const base of bases) {
    try {
      const pj = createRequire(base).resolve(`${platformPackage}/package.json`);
      const bin = join(dirname(pj), 'bin', exe);
      if (existsSync(bin)) return bin;
    } catch {
      /* not installed there */
    }
  }
  const which = spawnSync(process.platform === 'win32' ? 'where' : 'which', ['lanthra-server'], {
    encoding: 'utf8',
  });
  const hit = which.status === 0 ? which.stdout.split(/\r?\n/)[0]?.trim() : '';
  return hit || undefined;
}

async function alive(endpoint) {
  try {
    const r = await fetch(`${endpoint}/api/version`, { signal: AbortSignal.timeout(1500) });
    return r.ok ? await r.json() : undefined;
  } catch {
    return undefined;
  }
}

export async function dev(dir, opts = {}) {
  const cfg = readJSON(join(dir, 'lanthra.config.json'));
  const endpoint = (opts.endpoint ?? cfg?.endpoint ?? DEFAULT_ENDPOINT).replace(/\/$/, '');
  const project = resolveProject(dir, detect(dir));

  const running = await alive(endpoint);
  if (running) {
    console.log(`Lanthra is already running at ${endpoint} (project "${running.proje ?? '?'}").`);
    console.log(`Panel: ${endpoint}`);
    if (running.proje && running.proje !== project) {
      console.log(
        `Note: it shows project "${running.proje}", this app is "${project}". Stop it and run lanthra dev here to switch.`,
      );
    }
    return 0;
  }

  const bin = findServer(dir);
  if (!bin) {
    console.error(
      `The Lanthra server for this system (${process.platform}-${process.arch}) is not installed.\n` +
        `Expected the npm package ${platformPackage}. If your install skipped optional packages, run:\n` +
        '  npm install --include=optional\n' +
        'Or point LANTHRA_BIN at a lanthra server binary.',
    );
    return 1;
  }

  const url = new URL(endpoint);
  const env = { ...process.env };
  env.LANTHRA_PROJECT ??= project;
  if (url.port && url.port !== '4400') env.LANTHRA_PORT ??= url.port;
  console.log(
    `Starting Lanthra for "${env.LANTHRA_PROJECT}". Panel: ${endpoint}  (Ctrl+C to stop)`,
  );
  if (detect(dir).stack === 'expo') console.log(PHONE_NOTE);
  const child = spawn(bin, [], { stdio: 'inherit', env });
  for (const sig of ['SIGINT', 'SIGTERM']) process.on(sig, () => child.kill(sig));
  return await new Promise((res) => child.on('exit', (code, sig) => res(sig ? 1 : (code ?? 0))));
}
