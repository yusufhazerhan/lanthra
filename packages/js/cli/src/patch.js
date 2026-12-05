// Pure text changes `init` makes. Each returns {after} with the new text, {skip} when Lanthra is
// already there, or {manual} with a reason when the file is too unusual to edit safely.

const INSTR_IMPORT = "import { registerLanthra } from '@lanthra/next';";
const LAYOUT_IMPORT = "import { LanthraBrowser } from '@lanthra/next/client';";

/** Inserts an import line after leading comments and directives ('use client', 'use server'). */
export function addImport(src, line) {
  const lines = src.split('\n');
  let at = 0;
  for (let i = 0; i < lines.length; i++) {
    const t = lines[i].trim();
    if (/^['"]use [a-z]+['"];?$/.test(t)) {
      at = i + 1;
      continue;
    }
    if (t === '' || t.startsWith('//')) continue;
    break;
  }
  // Keep the new import next to the other imports when there are any.
  let lastImport = -1;
  for (let i = at; i < lines.length; i++) {
    const t = lines[i].trim();
    if (/^import\s/.test(t)) {
      // Multi-line imports end at the line holding `from '...'` or a bare `'...';`.
      let j = i;
      while (j < lines.length && !/(from\s+)?['"][^'"]+['"];?\s*$/.test(lines[j])) j++;
      lastImport = j;
      i = j;
      continue;
    }
    if (t === '' || t.startsWith('//')) continue;
    break;
  }
  const pos = lastImport >= 0 ? lastImport + 1 : at;
  lines.splice(pos, 0, line);
  return lines.join('\n');
}

export function instrumentationFile(project, ts) {
  const sig = ts
    ? 'export async function register(): Promise<void> {'
    : 'export async function register() {';
  return [
    '// Lanthra records what happens on the server: requests, data calls and errors.',
    INSTR_IMPORT,
    '',
    sig,
    `  await registerLanthra({ project: '${project}' });`,
    '}',
    '',
  ].join('\n');
}

export function patchInstrumentation(src, project) {
  if (src.includes('registerLanthra')) return { skip: 'already calls registerLanthra' };
  if (/registerOTel|@opentelemetry\/sdk-node|NodeSDK/.test(src)) {
    return {
      manual:
        'this file already starts OpenTelemetry. Two setups would record everything twice; ' +
        'replace it with `await registerLanthra()` from @lanthra/next by hand.',
    };
  }
  const call = `  await registerLanthra({ project: '${project}' });`;
  const fn = /export\s+(async\s+)?function\s+register\s*\(\s*\)\s*(:\s*[^{]+)?\{/;
  const m = src.match(fn);
  if (m) {
    let header = m[0];
    if (!m[1]) header = header.replace(/export\s+function/, 'export async function');
    // A sync `register(): void` becomes async, so its return type must allow a promise.
    if (!m[1] && m[2]) header = header.replace(m[2], ': Promise<void> ');
    const after = src.replace(m[0], `${header}\n${call}`);
    return { after: addImport(after, INSTR_IMPORT) };
  }
  if (/export\s+(const|let)\s+register\b|export\s*\{[^}]*\bregister\b/.test(src)) {
    return {
      manual:
        'register is defined in an unusual way; add `await registerLanthra()` inside it by hand.',
    };
  }
  const body = `${src.replace(/\s*$/, '')}\n\nexport async function register() {\n${call}\n}\n`;
  return { after: addImport(body, INSTR_IMPORT) };
}

export function patchLayout(src, project) {
  if (src.includes('LanthraBrowser')) return { skip: 'already renders <LanthraBrowser />' };
  const tag = `<LanthraBrowser project="${project}" />`;
  const close = src.lastIndexOf('</body>');
  if (close < 0) {
    return {
      manual: 'no </body> found; put <LanthraBrowser /> inside <body> in your root layout by hand.',
    };
  }
  const lineStart = src.lastIndexOf('\n', close) + 1;
  const before = src.slice(lineStart, close);
  let after;
  if (before.trim() === '') {
    // `</body>` on its own line: add a line above it, indented one level deeper.
    after = `${src.slice(0, lineStart)}${before}  ${tag}\n${src.slice(lineStart)}`;
  } else {
    after = `${src.slice(0, close)}${tag}${src.slice(close)}`;
  }
  return { after: addImport(after, LAYOUT_IMPORT) };
}

/** Whether a Lanthra address is on this machine (local mode, no token needed). */
export function isLocal(url) {
  try {
    return ['localhost', '127.0.0.1', '[::1]'].includes(new URL(url).hostname);
  } catch {
    return false;
  }
}

export function patchMcp(src, url) {
  let data = {};
  if (src !== undefined && src.trim() !== '') {
    try {
      data = JSON.parse(src);
    } catch {
      return { manual: '.mcp.json is not valid JSON; add the lanthra server to it by hand.' };
    }
  }
  const cur = data.mcpServers?.lanthra;
  if (cur && cur.url === url) return { skip: 'lanthra tools already registered' };
  const entry = { type: 'http', url };
  if (!isLocal(url)) {
    // A remote (server-mode) Lanthra needs a personal token. It is read from the environment
    // when the agent starts; the token itself never goes into this file (docs/12 §3.2).
    // biome-ignore lint/suspicious/noTemplateCurlyInString: Claude Code expands this from the environment
    entry.headers = { Authorization: 'Bearer ${LANTHRA_TOKEN}' };
  }
  data.mcpServers = { ...(data.mcpServers ?? {}), lanthra: entry };
  return { after: `${JSON.stringify(data, null, 2)}\n` };
}

export function patchGitignore(src) {
  const text = src ?? '';
  if (/^\/?\.lanthra\/?\s*$/m.test(text)) return { skip: '.lanthra/ already ignored' };
  const sep = text === '' || text.endsWith('\n') ? '' : '\n';
  return { after: `${text}${sep}${text === '' ? '' : '\n'}# Lanthra local state\n.lanthra/\n` };
}

export function configFile(project, endpoint, hooks = true, stack = 'next') {
  const cfg = { project, endpoint, stack, ...(hooks ? {} : { agent: { hooks: false } }) };
  return `${JSON.stringify(cfg, null, 2)}\n`;
}

/** Line diff (LCS) for showing a change: [{sign: '+' | '-', text}] without unchanged lines. */
export function diffLines(before, after) {
  const a = before === undefined ? [] : before.split('\n');
  const b = after.split('\n');
  const n = a.length;
  const m = b.length;
  const L = Array.from({ length: n + 1 }, () => new Array(m + 1).fill(0));
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      L[i][j] = a[i] === b[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1]);
    }
  }
  const out = [];
  let i = 0;
  let j = 0;
  while (i < n || j < m) {
    if (i < n && j < m && a[i] === b[j]) {
      i++;
      j++;
    } else if (i < n && (j >= m || L[i + 1][j] >= L[i][j + 1])) {
      out.push({ sign: '-', text: a[i++] });
    } else {
      out.push({ sign: '+', text: b[j++] });
    }
  }
  return out;
}

const HOOK_EVENTS = [['UserPromptSubmit', 'user-prompt-submit']];

/**
 * Claude Code hooks (docs/09 §3) in .claude/settings.json: http hooks, short timeouts.
 * Claude Code skips http hooks on SessionStart (seen in its debug log, 2026-11-30), so only
 * UserPromptSubmit is used: the server answers a session's first prompt with the open-issue summary.
 */
export function patchClaudeSettings(src, endpoint, project) {
  let data = {};
  if (src !== undefined && src.trim() !== '') {
    try {
      data = JSON.parse(src);
    } catch {
      return { manual: '.claude/settings.json is not valid JSON; add the Lanthra hooks by hand.' };
    }
  }
  const all = JSON.stringify(data.hooks ?? {});
  if (all.includes('/api/hooks/claude/')) return { skip: 'Lanthra hooks already present' };
  const hooks = { ...(data.hooks ?? {}) };
  for (const [event, path] of HOOK_EVENTS) {
    const url = `${endpoint}/api/hooks/claude/${path}?project=${encodeURIComponent(project)}`;
    hooks[event] = [...(hooks[event] ?? []), { hooks: [{ type: 'http', url, timeout: 2 }] }];
  }
  data.hooks = hooks;
  return { after: `${JSON.stringify(data, null, 2)}\n` };
}

/** Codex MCP registration in .codex/config.toml (used when Codex trusts the project). */
export function patchCodexConfig(src, url) {
  const text = src ?? '';
  if (/^\[mcp_servers\.lanthra\]/m.test(text)) return { skip: 'lanthra tools already registered' };
  const sep = text === '' ? '' : text.endsWith('\n') ? '\n' : '\n\n';
  return {
    after: `${text}${sep}# Lanthra: tools for your agent\n[mcp_servers.lanthra]\nurl = "${url}"\n`,
  };
}

const AGENTS_NOTE = [
  '## Lanthra',
  '',
  'Lanthra records what breaks when this app is used. Its MCP tools (`lanthra`) list problems',
  '(`list_issues`), give a ready fix brief (`get_issue`) and confirm fixes from real use (`verify_fix`).',
];

/** Two-line note in an existing AGENTS.md so Codex and other agents know the tools exist. */
export function patchAgentsMd(src) {
  if (src === undefined) return { skip: 'no AGENTS.md' };
  if (src.includes('## Lanthra')) return { skip: 'already mentions Lanthra' };
  const sep = src.endsWith('\n') ? '\n' : '\n\n';
  return { after: `${src}${sep}${AGENTS_NOTE.join('\n')}\n` };
}

const REGISTER = '--import @lanthra/node/register';

/**
 * Node servers: start Lanthra before the app by adding `--import @lanthra/node/register` to the
 * dev and start scripts that run `node` or `tsx` directly. Other runners (nodemon, ts-node,
 * custom) are left alone and reported as a manual step.
 */
export function patchNodeScripts(src) {
  let pkg;
  try {
    pkg = JSON.parse(src);
  } catch {
    return { manual: 'package.json is not valid JSON' };
  }
  const scripts = pkg.scripts ?? {};
  if (Object.values(scripts).some((s) => String(s).includes('@lanthra/node/register'))) {
    return { skip: 'scripts already load @lanthra/node/register' };
  }
  let changed = 0;
  for (const name of ['dev', 'start']) {
    const cmd = scripts[name];
    if (typeof cmd !== 'string') continue;
    // "tsx watch" is one command: the flag goes after watch, or tsx looks for a file named watch.
    const m = cmd.match(/^(\s*(?:[A-Z_][A-Z0-9_]*=\S+\s+)*)(node|tsx(?:\s+watch)?)(\s+)/);
    if (!m) continue;
    scripts[name] = `${m[1]}${m[2]} ${REGISTER}${m[3]}${cmd.slice(m[0].length)}`;
    changed++;
  }
  if (changed === 0) {
    return {
      manual:
        'no "dev" or "start" script runs node or tsx directly; start your server with: node --import @lanthra/node/register <entry file>',
    };
  }
  pkg.scripts = scripts;
  const indent = src.match(/^(\s+)"/m)?.[1] ?? '  ';
  return { after: `${JSON.stringify(pkg, null, indent)}\n` };
}

const EXPO_IMPORTS = [
  "import { LanthraProvider } from '@lanthra/react-native';",
  "import { LanthraExpoRouter } from '@lanthra/react-native/expo-router';",
];

/** The index of the parenthesis closing the one at open, or -1. Strings are skipped. */
function closing(src, open) {
  let depth = 0;
  let quote = '';
  for (let i = open; i < src.length; i++) {
    const c = src[i];
    if (quote) {
      if (c === '\\') i++;
      else if (c === quote) quote = '';
      continue;
    }
    if (c === '"' || c === "'" || c === '`') quote = c;
    else if (c === '(') depth++;
    else if (c === ')' && --depth === 0) return i;
  }
  return -1;
}

/**
 * Expo Router root layout (app/_layout.tsx): wraps the JSX the default export returns in
 * <LanthraProvider> with <LanthraExpoRouter /> inside. The endpoint and the public key come from
 * EXPO_PUBLIC_ variables, so the address can change per device without touching code.
 */
export function patchExpoLayout(src, project) {
  if (src.includes('LanthraProvider')) return { skip: 'already wrapped in <LanthraProvider>' };
  const manual = {
    manual:
      'put <LanthraProvider project=… > around what your root layout returns, with <LanthraExpoRouter /> inside it, by hand.',
  };
  const def = src.search(/export\s+default\s+function/);
  if (def < 0) return manual;
  const ret = /return\s*(\(\s*<|<)/g;
  ret.lastIndex = def;
  const m = ret.exec(src);
  if (!m) return manual;
  let start;
  let end;
  let after;
  const indentOf = (i) => src.slice(src.lastIndexOf('\n', i) + 1, i).match(/^\s*/)[0];
  const ind = indentOf(m.index);
  const open = [
    `<LanthraProvider`,
    `${ind}    project="${project}"`,
    `${ind}    endpoint={process.env.EXPO_PUBLIC_LANTHRA_ENDPOINT}`,
    `${ind}    ingestKey={process.env.EXPO_PUBLIC_LANTHRA_KEY}`,
    `${ind}  >`,
    `${ind}    <LanthraExpoRouter />`,
  ].join('\n');
  if (m[1].startsWith('(')) {
    const paren = src.indexOf('(', m.index);
    const close = closing(src, paren);
    if (close < 0) return manual;
    start = paren + 1;
    end = close;
    const inner = src
      .slice(start, end)
      .trim()
      .split('\n')
      .map((l) => (l.trim() === '' ? l : `  ${l}`))
      .join('\n');
    after = `${src.slice(0, start)}\n${ind}  ${open}\n${ind}    ${inner.trimStart()}\n${ind}  </LanthraProvider>\n${ind}${src.slice(end)}`;
  } else {
    // return <Stack />;  on one line
    start = src.indexOf('<', m.index);
    end = src.indexOf(';', start);
    const lineEnd = src.indexOf('\n', start);
    if (end < 0 || (lineEnd >= 0 && end > lineEnd)) return manual;
    const inner = src.slice(start, end).trim();
    after = `${src.slice(0, start)}(\n${ind}  ${open}\n${ind}    ${inner}\n${ind}  </LanthraProvider>\n${ind})${src.slice(end)}`;
  }
  for (const line of EXPO_IMPORTS) after = addImport(after, line);
  return { after };
}
