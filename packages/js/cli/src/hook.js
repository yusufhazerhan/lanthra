// lanthra hook <event>: command-hook form of the agent hooks (docs/09 §3.2). Codex runs command
// hooks; Claude Code can use it too if http hooks are unavailable. Reads the event JSON on stdin,
// asks the server, prints its answer. Never fails the agent: any problem prints nothing, exit 0.
import { join } from 'node:path';
import { detect, readJSON } from './detect.js';
import { DEFAULT_ENDPOINT, resolveProject } from './init.js';

const EVENTS = new Set(['session-start', 'user-prompt-submit']);

async function readStdin(limit = 1 << 20) {
  if (process.stdin.isTTY) return '';
  let data = '';
  for await (const chunk of process.stdin) {
    data += chunk;
    if (data.length > limit) break;
  }
  return data;
}

export async function hook(dir, event, opts = {}) {
  if (!EVENTS.has(event)) return 0;
  try {
    const body = await readStdin();
    const cfg = readJSON(join(dir, 'lanthra.config.json'));
    if (cfg?.agent?.hooks === false) return 0;
    const endpoint = (opts.endpoint ?? cfg?.endpoint ?? DEFAULT_ENDPOINT).replace(/\/$/, '');
    const project = resolveProject(dir, detect(dir));
    const agent = opts.agent === 'claude' ? 'claude' : 'codex';
    const r = await fetch(
      `${endpoint}/api/hooks/${agent}/${event}?project=${encodeURIComponent(project)}`,
      {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: body || '{}',
        signal: AbortSignal.timeout(1500),
      },
    );
    if (!r.ok) return 0;
    const out = await r.json();
    if (out?.hookSpecificOutput?.additionalContext) process.stdout.write(JSON.stringify(out));
  } catch {
    /* server down or slow: say nothing */
  }
  return 0;
}
