// Git pre-commit hook (installed by `npm install` through core.hooksPath). Checks only what is
// staged, so it stays fast: forbidden paths, secrets, Biome, gofmt and go vet. A failure prints what
// to fix; bypassing it with --no-verify is against the project rules (AGENTS.md).
import { spawnSync } from 'node:child_process';
import { findSecret, forbiddenPath, isFixture } from './secrets.mjs';

const git = (...args) => spawnSync('git', args, { encoding: 'utf8', maxBuffer: 64 << 20 });
const staged = git('diff', '--cached', '--name-only', '--diff-filter=ACMR')
  .stdout.split('\n')
  .filter(Boolean);
if (staged.length === 0) process.exit(0);

const problems = [];
for (const f of staged) {
  const why = forbiddenPath(f);
  // Generated panel output is ignored by git anyway; dist/.gitkeep is the one tracked file there.
  if (why && !f.endsWith('.gitkeep')) problems.push(`${f}: ${why}`);
  if (isFixture(f)) continue;
  const content = git('show', `:${f}`).stdout ?? '';
  const hit = findSecret(content);
  if (hit)
    problems.push(
      `${f}: looks like a ${hit.name} (${hit.sample}); move it to an environment variable`,
    );
}

const js = staged.filter((f) => /\.(?:[cm]?[jt]sx?|json|css)$/.test(f));
if (js.length) {
  const r = spawnSync(
    process.execPath,
    ['node_modules/@biomejs/biome/bin/biome', 'check', '--staged', '--no-errors-on-unmatched'],
    {
      encoding: 'utf8',
    },
  );
  if (r.status !== 0)
    problems.push(
      `Biome found problems; run: npm run format && npm run check\n${(r.stdout + r.stderr).trim()}`,
    );
}

const goFiles = staged.filter((f) => f.endsWith('.go'));
if (goFiles.length) {
  const fmt = spawnSync('gofmt', ['-l', ...goFiles], { encoding: 'utf8' });
  if (fmt.stdout.trim())
    problems.push(
      `gofmt needed: ${fmt.stdout.trim().split('\n').join(', ')} (run: gofmt -w <file>)`,
    );
  const vet = spawnSync('go', ['vet', './...'], { cwd: 'server', encoding: 'utf8' });
  if (vet.status !== 0) problems.push(`go vet failed:\n${(vet.stdout + vet.stderr).trim()}`);
}

if (problems.length) {
  process.stderr.write(
    `\nCommit blocked by the Lanthra pre-commit hook:\n\n- ${problems.join('\n- ')}\n\n`,
  );
  process.exit(1);
}
