import assert from 'node:assert/strict';
import { test } from 'node:test';
import { projectId } from './detect.js';
import {
  addImport,
  diffLines,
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

const LAYOUT = `import type { Metadata } from 'next';
import './globals.css';

export const metadata: Metadata = { title: 'Shop' };

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        {children}
      </body>
    </html>
  );
}
`;

test('layout: import after the last import, tag above </body>', () => {
  const r = patchLayout(LAYOUT, 'shop');
  assert.ok(r.after);
  const lines = r.after.split('\n');
  assert.equal(lines[2], "import { LanthraBrowser } from '@lanthra/next/client';");
  assert.ok(
    r.after.includes(
      '        {children}\n        <LanthraBrowser project="shop" />\n      </body>',
    ),
  );
  assert.deepEqual(patchLayout(r.after, 'shop').skip !== undefined, true);
});

test('layout: inline body and missing body', () => {
  const r = patchLayout(
    'export default function L({ children }) {\n  return <html><body>{children}</body></html>;\n}\n',
    'x',
  );
  assert.ok(r.after.includes('{children}<LanthraBrowser project="x" /></body>'));
  assert.ok(r.after.startsWith('import { LanthraBrowser }'));
  assert.ok(patchLayout('export default function L() { return null; }', 'x').manual);
});

test('addImport keeps directives first and handles multi-line imports', () => {
  const src = "'use client';\n\nimport {\n  a,\n  b,\n} from 'x';\n\nconst y = 1;\n";
  const out = addImport(src, "import z from 'z';");
  assert.equal(
    out,
    "'use client';\n\nimport {\n  a,\n  b,\n} from 'x';\nimport z from 'z';\n\nconst y = 1;\n",
  );
});

test('instrumentation: adds the call to an existing register, makes it async', () => {
  const r = patchInstrumentation(
    "export function register(): void {\n  console.log('hi');\n}\n",
    'shop',
  );
  assert.ok(r.after.startsWith("import { registerLanthra } from '@lanthra/next';"));
  assert.ok(
    r.after.includes(
      "export async function register(): Promise<void> {\n  await registerLanthra({ project: 'shop' });\n  console.log('hi');",
    ),
  );
  assert.ok(patchInstrumentation(r.after, 'shop').skip);
});

test('instrumentation: no register yet, or another OpenTelemetry setup', () => {
  const r = patchInstrumentation("import './env';\n", 'a');
  assert.ok(r.after.includes("import './env';\nimport { registerLanthra }"));
  assert.ok(r.after.includes('export async function register() {'));
  const m = patchInstrumentation(
    "import { registerOTel } from '@vercel/otel';\nexport function register() { registerOTel('x'); }\n",
    'a',
  );
  assert.ok(m.manual);
});

test('mcp.json: merges, keeps other servers, rejects broken JSON', () => {
  const r = patchMcp('{"mcpServers":{"other":{"command":"x"}}}', 'http://localhost:4400/mcp');
  const j = JSON.parse(r.after);
  assert.deepEqual(Object.keys(j.mcpServers), ['other', 'lanthra']);
  assert.ok(patchMcp(r.after, 'http://localhost:4400/mcp').skip);
  assert.ok(patchMcp('{oops', 'u').manual);
  assert.ok(JSON.parse(patchMcp(undefined, 'u').after).mcpServers.lanthra);
});

test('gitignore', () => {
  assert.equal(patchGitignore(undefined).after, '# Lanthra local state\n.lanthra/\n');
  assert.equal(
    patchGitignore('node_modules').after,
    'node_modules\n\n# Lanthra local state\n.lanthra/\n',
  );
  assert.ok(patchGitignore('a\n.lanthra/\n').skip);
});

test('diffLines shows insertions and changes', () => {
  const d = diffLines('a\nb\nc', 'a\nx\nb\nC');
  assert.deepEqual(d, [
    { sign: '+', text: 'x' },
    { sign: '-', text: 'c' },
    { sign: '+', text: 'C' },
  ]);
});

test('projectId', () => {
  assert.equal(projectId('@acme/Shop App'), 'shop-app');
  assert.equal(projectId(undefined), 'my-app');
});

test('claude settings: adds http hooks, keeps existing ones, skips when present', () => {
  const src = JSON.stringify({
    permissions: { allow: ['Bash(ls)'] },
    hooks: { SessionStart: [{ hooks: [{ type: 'command', command: 'echo hi' }] }] },
  });
  const r = patchClaudeSettings(src, 'http://localhost:4400', 'shop app');
  const j = JSON.parse(r.after);
  assert.deepEqual(j.permissions, { allow: ['Bash(ls)'] });
  assert.equal(j.hooks.SessionStart.length, 1); // untouched
  assert.equal(
    j.hooks.UserPromptSubmit[0].hooks[0].url,
    'http://localhost:4400/api/hooks/claude/user-prompt-submit?project=shop%20app',
  );
  assert.equal(j.hooks.UserPromptSubmit[0].hooks[0].type, 'http');
  assert.ok(patchClaudeSettings(r.after, 'http://localhost:4400', 'x').skip);
  assert.ok(patchClaudeSettings('{bad', 'u', 'x').manual);
});

test('codex config and AGENTS.md', () => {
  assert.equal(
    patchCodexConfig(undefined, 'http://h/mcp').after,
    '# Lanthra: tools for your agent\n[mcp_servers.lanthra]\nurl = "http://h/mcp"\n',
  );
  assert.ok(patchCodexConfig('model = "x"\n', 'u').after.startsWith('model = "x"\n\n# Lanthra'));
  assert.ok(patchCodexConfig('[mcp_servers.lanthra]\nurl = "u"\n', 'u').skip);
  assert.ok(patchAgentsMd(undefined).skip);
  const a = patchAgentsMd('# Rules\n').after;
  assert.ok(a.startsWith('# Rules\n\n## Lanthra'));
  assert.ok(patchAgentsMd(a).skip);
});

test('mcp.json: a remote server gets a token header read from the environment', () => {
  const local = JSON.parse(patchMcp(undefined, 'http://localhost:4400/mcp?project=a').after);
  assert.equal(local.mcpServers.lanthra.headers, undefined);
  const remote = JSON.parse(patchMcp(undefined, 'https://lanthra.example.com/mcp?project=a').after);
  // biome-ignore lint/suspicious/noTemplateCurlyInString: the literal placeholder is the point
  assert.equal(remote.mcpServers.lanthra.headers.Authorization, 'Bearer ${LANTHRA_TOKEN}');
});

test('node scripts: add the register import to node and tsx scripts only', () => {
  const src = JSON.stringify(
    {
      scripts: {
        dev: 'tsx watch src/server.ts',
        start: 'NODE_ENV=production node dist/server.js',
        test: 'node --test',
      },
    },
    null,
    2,
  );
  const out = JSON.parse(patchNodeScripts(src).after);
  // tsx reads "watch" only as its first word; "tsx --import … watch" looks for a file named
  // watch.
  assert.equal(out.scripts.dev, 'tsx watch --import @lanthra/node/register src/server.ts');
  assert.equal(
    out.scripts.start,
    'NODE_ENV=production node --import @lanthra/node/register dist/server.js',
  );
  assert.equal(out.scripts.test, 'node --test');
  assert.ok(patchNodeScripts(JSON.stringify(out)).skip);
  assert.ok(patchNodeScripts(JSON.stringify({ scripts: { dev: 'nodemon server.js' } })).manual);
  const plain = JSON.parse(
    patchNodeScripts(
      JSON.stringify({ scripts: { dev: 'tsx src/a.ts', start: 'node --watch a.js' } }),
    ).after,
  );
  assert.equal(plain.scripts.dev, 'tsx --import @lanthra/node/register src/a.ts');
  assert.equal(plain.scripts.start, 'node --import @lanthra/node/register --watch a.js');
});

test('undo refuses a crafted manifest', async () => {
  const { mkdtempSync, mkdirSync, writeFileSync } = await import('node:fs');
  const { tmpdir } = await import('node:os');
  const { join } = await import('node:path');
  const { undo } = await import('./init.js');
  const dir = mkdtempSync(join(tmpdir(), 'tf-undo-'));
  mkdirSync(join(dir, '.lanthra'));
  const write = (m) => writeFileSync(join(dir, '.lanthra', 'init.json'), JSON.stringify(m));
  write({ pm: 'calc.exe', files: {} });
  assert.throws(() => undo(dir, () => {}), /unknown package manager/);
  write({ pm: 'npm', files: { '../../outside.txt': null } });
  assert.throws(() => undo(dir, () => {}), /outside the project/);
  // Not a workspace, so no lockfile above it may be written.
  write({ pm: 'npm', files: {}, wsLock: { name: '../../evil.txt', before: 'x' } });
  assert.throws(() => undo(dir, () => {}), /workspace lockfile/);
});

const EXPO_LAYOUT = `import { Stack } from 'expo-router';
import { useFonts } from 'expo-font';

export default function RootLayout() {
  const [loaded] = useFonts({});
  if (!loaded) return null;
  return (
    <ThemeProvider value={theme}>
      <Stack screenOptions={{ title: "Dükkân (yeni)" }} />
    </ThemeProvider>
  );
}
`;

test('expo layout: the returned JSX is wrapped, imports added, early returns left alone', () => {
  const r = patchExpoLayout(EXPO_LAYOUT, 'dukkan');
  assert.ok(r.after, r.manual);
  assert.ok(r.after.includes("import { LanthraProvider } from '@lanthra/react-native';"));
  assert.ok(
    r.after.includes("import { LanthraExpoRouter } from '@lanthra/react-native/expo-router';"),
  );
  assert.ok(r.after.includes('if (!loaded) return null;'));
  const wrapped = [
    '  return (',
    '    <LanthraProvider',
    '      project="dukkan"',
    '      endpoint={process.env.EXPO_PUBLIC_LANTHRA_ENDPOINT}',
    '      ingestKey={process.env.EXPO_PUBLIC_LANTHRA_KEY}',
    '    >',
    '      <LanthraExpoRouter />',
    '      <ThemeProvider value={theme}>',
    '        <Stack screenOptions={{ title: "Dükkân (yeni)" }} />',
    '      </ThemeProvider>',
    '    </LanthraProvider>',
    '  );',
  ].join('\n');
  assert.ok(r.after.includes(wrapped), r.after);
  assert.deepEqual(patchExpoLayout(r.after, 'dukkan'), {
    skip: 'already wrapped in <LanthraProvider>',
  });
});

test('expo layout: a one-line return and an unusual file', () => {
  const r = patchExpoLayout(
    "import { Stack } from 'expo-router';\n\nexport default function L() {\n  return <Stack />;\n}\n",
    'a',
  );
  assert.ok(
    r.after.includes('<LanthraExpoRouter />\n      <Stack />\n    </LanthraProvider>\n  );'),
    r.after,
  );
  assert.ok(patchExpoLayout('const L = () => <Stack />;\nexport default L;\n', 'a').manual);
});

test('doctor tells where the Lanthra packages came from', async () => {
  const { mkdtempSync, writeFileSync } = await import('node:fs');
  const { tmpdir } = await import('node:os');
  const { join } = await import('node:path');
  const { installedFrom } = await import('./doctor.js');
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-doctor-'));
  const lock = (resolved, extra = {}) =>
    writeFileSync(
      join(dir, 'package-lock.json'),
      JSON.stringify({ packages: { 'node_modules/@lanthra/next': { resolved, ...extra } } }),
    );
  lock('https://npm.example.com/@lanthra/next/-/next-0.2.0-beta.1.tgz');
  assert.equal(installedFrom(dir, '@lanthra/next'), 'npm.example.com');
  lock('file:.lanthra/packages/lanthra-next-0.1.0.tgz');
  assert.equal(installedFrom(dir, '@lanthra/next'), 'a local copy');
  lock(undefined, { link: true });
  assert.equal(installedFrom(dir, '@lanthra/next'), 'a local copy');
  assert.equal(installedFrom(dir, '@lanthra/node'), undefined);
});
