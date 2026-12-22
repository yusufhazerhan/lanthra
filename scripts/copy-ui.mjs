#!/usr/bin/env node
// Copies the panel build (ui/build) into the Go server's embed folder.
import { cpSync, existsSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const from = join(root, 'ui', 'build');
const to = join(root, 'server', 'internal', 'web', 'dist');
if (!existsSync(join(from, 'index.html'))) {
  console.error('No panel build in ui/build; run: npm run build:ui');
  process.exit(1);
}
rmSync(to, { recursive: true, force: true });
cpSync(from, to, { recursive: true });
// The tracked placeholder keeps `go:embed all:dist` compiling in a fresh clone without the panel.
writeFileSync(join(to, '.gitkeep'), '');
console.log('Panel copied to server/internal/web/dist');
