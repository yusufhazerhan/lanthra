// Claude Code PostToolUse hook (Edit, Write, MultiEdit): formats the file just edited, so agent
// changes always match the project style. Go: gofmt. TS/JS/JSON/CSS: Biome format and safe fixes. Never fails the edit.
import { spawnSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { join } from 'node:path';

let raw = '';
for await (const chunk of process.stdin) raw += chunk;
let file = '';
try {
  file = String(JSON.parse(raw).tool_input?.file_path ?? '');
} catch {
  process.exit(0);
}
if (!file || !existsSync(file)) process.exit(0);

const root = process.env.CLAUDE_PROJECT_DIR ?? process.cwd();
const run = (cmd, args) => spawnSync(cmd, args, { cwd: root, stdio: 'ignore', timeout: 20_000 });

if (file.endsWith('.go')) {
  run('gofmt', ['-w', file]);
} else if (/\.(?:[cm]?[jt]sx?|json|css)$/.test(file)) {
  const biome = join(root, 'node_modules', '@biomejs', 'biome', 'bin', 'biome');
  if (existsSync(biome))
    run(process.execPath, [biome, 'check', '--write', '--no-errors-on-unmatched', file]);
}
process.exit(0);
