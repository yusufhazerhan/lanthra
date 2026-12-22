// lanthra command line: init, doctor, dev.
import { resolve } from 'node:path';
import { dev } from './dev.js';
import { doctor, formatChecks } from './doctor.js';
import { hook } from './hook.js';
import { apply, formatPlan, PHONE_NOTE, plan, undo } from './init.js';
import { LANTHRA_VERSION } from './pins.js';
import { uploadMaps } from './sourcemaps.js';

const HELP = `lanthra ${LANTHRA_VERSION}: see what broke, send the fix to your agent, check it worked.

Usage:
  lanthra init            Show what setup would change (changes nothing)
  lanthra init --yes      Apply it: install packages, add two hooks, register agent tools
  lanthra init --undo     Put every file back the way it was before init
  lanthra doctor          Check the setup and say how to fix what is wrong
  lanthra dev             Start the local Lanthra server and panel
  lanthra hook <event>    Agent hook: print new problems for the session (stdin: event JSON)
  lanthra sourcemaps upload   Send a production build's source maps (after next build)
      --build <dir>       Build folder (default: .next)
      --release <id>      Version (default: LANTHRA_RELEASE, VERCEL_GIT_COMMIT_SHA or git HEAD)
      --key <lth_sec_…>   Project secret key for a server-mode Lanthra (default: LANTHRA_KEY)
      --delete            Remove the .map files from the build after upload

Options:
  --dir <path>        Project folder (default: current folder)
  --project <name>    Project name (default: package.json name)
  --endpoint <url>    Lanthra server (default: http://localhost:4400)
  --app-url <url>     Where your app runs, for doctor's browser check (default: http://localhost:3000)
  --no-hooks          init: do not add Claude Code hooks
  --json              Machine-readable output (for agents)
`;

export function parseArgs(argv) {
  const o = { _: [] };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (!a.startsWith('--')) {
      o._.push(a);
      continue;
    }
    const [k, inline] = a.slice(2).split('=', 2);
    const key = k.replace(/-([a-z])/g, (_, c) => c.toUpperCase());
    if (['yes', 'undo', 'json', 'help', 'version', 'noHooks', 'delete'].includes(key))
      o[key] = true;
    else o[key] = inline ?? argv[++i];
  }
  return o;
}

export async function main(argv) {
  const o = parseArgs(argv);
  const cmd = o._[0];
  if (o.version) {
    console.log(LANTHRA_VERSION);
    return 0;
  }
  if (!cmd || o.help || cmd === 'help') {
    console.log(HELP);
    return cmd || o.help ? 0 : 2;
  }
  const dir = resolve(o.dir ?? process.cwd());
  try {
    switch (cmd) {
      case 'init': {
        if (o.undo) {
          undo(dir);
          console.log('Lanthra setup undone.');
          return 0;
        }
        const p = plan(dir, {
          project: o.project,
          endpoint: o.endpoint,
          hooks: o.noHooks ? false : undefined,
        });
        if (o.json && !o.yes) {
          const { info, ...rest } = p;
          console.log(
            JSON.stringify(
              {
                ...rest,
                stack: info.stack,
                router: info.router,
                pm: info.pm.name,
                problems: info.problems,
              },
              null,
              2,
            ),
          );
          return p.ok ? 0 : 1;
        }
        if (!o.yes) {
          console.log(formatPlan(p));
          return p.ok ? 0 : 1;
        }
        if (!p.ok) {
          console.error(formatPlan(p));
          return 1;
        }
        const r = apply(dir, p);
        console.log('');
        for (const m of r.manual) console.log(`Do by hand: ${m.path}: ${m.reason}`);
        console.log(
          [
            'Lanthra is set up. Next:',
            '  1. Start Lanthra:          npx lanthra dev',
            p.info.stack === 'expo'
              ? '  2. Restart the app (npx expo start) so it loads Lanthra'
              : p.info.stack === 'node'
                ? '  2. Restart your server with your start script'
                : p.info.stack === 'dotnet'
                  ? '  2. Do the steps above by hand, then restart your app (dotnet run)'
                  : '  2. Restart your dev server so Next.js loads instrumentation',
            `  3. Open your app, click around, then open ${p.endpoint}`,
            '  4. Check everything:        npx lanthra doctor',
            'Changed your mind? npx lanthra init --undo',
          ].join('\n'),
        );
        if (p.info.stack === 'expo') console.log(`\n${PHONE_NOTE}`);
        return 0;
      }
      case 'doctor': {
        const checks = await doctor(dir, { endpoint: o.endpoint, appUrl: o.appUrl });
        console.log(o.json ? JSON.stringify({ checks }, null, 2) : formatChecks(checks));
        return checks.some((c) => c.status === 'fail') ? 1 : 0;
      }
      case 'hook':
        return await hook(dir, o._[1], { endpoint: o.endpoint, agent: o.agent });
      case 'sourcemaps':
        if (o._[1] !== 'upload') {
          console.error(
            'Usage: lanthra sourcemaps upload [--build .next] [--release id] [--key …] [--delete]',
          );
          return 2;
        }
        return await uploadMaps(dir, {
          dir: o.build,
          release: o.release,
          key: o.key,
          endpoint: o.endpoint,
          delete: o.delete,
        });
      case 'dev':
        return await dev(dir, { endpoint: o.endpoint });
      default:
        console.error(`Unknown command "${cmd}".\n\n${HELP}`);
        return 2;
    }
  } catch (e) {
    console.error(`lanthra ${cmd}: ${e.message}`);
    return 1;
  }
}
