// Node-only helpers for @lanthra/next. Loaded with a dynamic import behind a
// NEXT_RUNTIME === 'nodejs' check, so the Edge build never pulls in node: modules.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

export function packageName(): string | undefined {
  try {
    const pkg = JSON.parse(readFileSync(join(process.cwd(), 'package.json'), 'utf8'));
    return typeof pkg.name === 'string' ? pkg.name : undefined;
  } catch {
    return undefined;
  }
}

/** Repo root, commit and dirty flag: map stack frames to files, answer "which change broke it". */
export function gitInfo(): Record<string, string> {
  // app_root: where the app runs (its .next/ and source maps live here). repo_root: the git
  // top level, which stack paths are shown relative to. They differ in monorepos.
  const out: Record<string, string> = {
    'lanthra.app_root': process.cwd(),
    'lanthra.repo_root': process.cwd(),
  };
  const run = (args: string[]) =>
    execFileSync('git', args, {
      cwd: process.cwd(),
      encoding: 'utf8',
      timeout: 2000,
      stdio: ['ignore', 'pipe', 'ignore'],
    }).trim();
  try {
    out['lanthra.repo_root'] = run(['rev-parse', '--show-toplevel']);
    out['lanthra.commit'] = run(['rev-parse', 'HEAD']);
    out['lanthra.dirty'] = String(run(['status', '--porcelain']).length > 0);
  } catch {
    // Not a git repo or git missing: keep cwd as the root, skip commit.
  }
  return out;
}
