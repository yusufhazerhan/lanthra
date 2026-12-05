// init's plan on real folders: where the root layout is and which project name wins.
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { plan } from './init.js';

const LAYOUT = `export default function RootLayout({ children }) {
  return (
    <html lang="en">
      <body>
        {children}
      </body>
    </html>
  );
}
`;

function nextApp(files) {
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-init-'));
  writeFileSync(
    join(dir, 'package.json'),
    JSON.stringify({ name: 'shop', dependencies: { next: '16.0.0', react: '19.0.0' } }),
  );
  for (const [rel, text] of Object.entries(files)) {
    mkdirSync(join(dir, rel, '..'), { recursive: true });
    writeFileSync(join(dir, rel), text);
  }
  return dir;
}

const change = (p, path) => p.changes.find((c) => c.path === path);

test('a root layout inside a route group is found and patched', () => {
  const p = plan(nextApp({ 'app/(site)/layout.tsx': LAYOUT, 'app/(site)/page.tsx': '' }));
  const c = change(p, 'app/(site)/layout.tsx');
  assert.equal(c?.action, 'patch');
  assert.match(c.after, /<LanthraBrowser project="shop" \/>/);
});

test('several root layouts, or none, become a step to do by hand instead of a crash', () => {
  const p = plan(nextApp({ 'app/(a)/layout.tsx': LAYOUT, 'app/(b)/layout.tsx': LAYOUT }));
  assert.equal(change(p, 'app/layout.tsx')?.action, 'manual');
  const none = plan(nextApp({ 'app/page.tsx': '' }));
  assert.equal(change(none, 'app/layout.tsx')?.action, 'manual');
});

test('a project name already in instrumentation.ts wins over package.json', () => {
  const p = plan(
    nextApp({
      'app/layout.tsx': LAYOUT,
      'instrumentation.ts': `import { registerLanthra } from '@lanthra/next';\nexport function register() {\n  registerLanthra({ project: 'other' });\n}\n`,
    }),
  );
  assert.match(change(p, 'app/layout.tsx').after, /project="other"/);
});
