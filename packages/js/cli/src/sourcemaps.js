// lanthra sourcemaps upload (F12.16): sends a production build's source maps to Lanthra so
// minified errors resolve to file:line. Run after `next build`, before or while deploying.
//
//   npx lanthra sourcemaps upload [--build .next] [--release <id>] [--key lth_sec_…] [--delete]
//
// --delete removes the .map files from the build after upload, so the deployed site does not
// serve your source code to everyone.
import { spawnSync } from 'node:child_process';
import { readdirSync, readFileSync, rmSync, statSync } from 'node:fs';
import { join, relative, sep } from 'node:path';
import { readJSON } from './detect.js';
import { DEFAULT_ENDPOINT } from './init.js';

/** All .map files under dir, except caches. */
export function findMaps(dir) {
  const out = [];
  const walk = (d) => {
    let entries;
    try {
      entries = readdirSync(d, { withFileTypes: true });
    } catch {
      return;
    }
    for (const e of entries) {
      const p = join(d, e.name);
      if (e.isDirectory()) {
        if (e.name === 'cache' || e.name === 'node_modules') continue;
        walk(p);
      } else if (e.name.endsWith('.map')) {
        out.push(p);
      }
    }
  };
  walk(dir);
  return out;
}

/** Release id: flag, LANTHRA_RELEASE, Vercel's commit, the local git commit, else "latest". */
export function releaseId(dir, flag) {
  const v =
    flag ||
    process.env.LANTHRA_RELEASE ||
    process.env.VERCEL_GIT_COMMIT_SHA ||
    spawnSync('git', ['rev-parse', 'HEAD'], { cwd: dir, encoding: 'utf8' }).stdout?.trim();
  const clean = String(v || 'latest')
    .replace(/[^A-Za-z0-9._-]/g, '-')
    .slice(0, 128);
  return /^[A-Za-z0-9]/.test(clean) ? clean : `r${clean}`;
}

export async function uploadMaps(projectDir, opts = {}) {
  const cfg = readJSON(join(projectDir, 'lanthra.config.json'));
  const endpoint = (
    opts.endpoint ??
    process.env.LANTHRA_ENDPOINT ??
    cfg?.endpoint ??
    DEFAULT_ENDPOINT
  ).replace(/\/$/, '');
  const key = opts.key ?? process.env.LANTHRA_KEY;
  const build = join(projectDir, opts.dir ?? '.next');
  try {
    statSync(build);
  } catch {
    console.error(
      `No build folder at ${build}. Run your build first (next build), or pass --build <folder>.`,
    );
    return 1;
  }
  const release = releaseId(projectDir, opts.release);
  const maps = findMaps(build);
  if (maps.length === 0) {
    console.error(
      'No source maps found. For Next.js set productionBrowserSourceMaps: true in next.config, then build again.',
    );
    return 1;
  }
  const project = cfg?.project;
  let ok = 0;
  const failed = [];
  const queue = [...maps];
  const worker = async () => {
    for (let file = queue.shift(); file; file = queue.shift()) {
      const rel = relative(build, file).split(sep).join('/');
      const url = new URL(`${endpoint}/ingest/sourcemaps`);
      url.searchParams.set('release', release);
      url.searchParams.set('path', rel);
      if (!key && project) url.searchParams.set('project', project);
      try {
        const r = await fetch(url, {
          method: 'POST',
          headers: {
            'content-type': 'application/json',
            ...(key ? { 'x-lanthra-key': key } : {}),
          },
          body: readFileSync(file),
        });
        if (r.ok || r.status === 409)
          ok++; // 409: this release already has it
        else failed.push(`${rel}: HTTP ${r.status} ${(await r.text()).slice(0, 120)}`);
      } catch (e) {
        failed.push(`${rel}: ${e.cause?.code ?? e.message}`);
      }
    }
  };
  await Promise.all(Array.from({ length: 4 }, worker));
  console.log(
    `Uploaded ${ok} of ${maps.length} source maps for release ${release} to ${endpoint}.`,
  );
  for (const f of failed.slice(0, 10)) console.error(`  failed: ${f}`);
  if (failed.length > 10) console.error(`  … and ${failed.length - 10} more`);
  if (failed.length && failed.every((f) => f.includes('401'))) {
    console.error(
      'The server needs the project secret key: pass --key or set LANTHRA_KEY (lth_sec_…).',
    );
  }
  if (opts.delete && failed.length === 0) {
    for (const m of maps) rmSync(m);
    console.log(
      `Deleted ${maps.length} .map files from the build so they are not served publicly.`,
    );
  }
  return failed.length ? 1 : 0;
}
