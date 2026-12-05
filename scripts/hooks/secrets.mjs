// Shared rules for the editor and commit hooks: which paths must never be written or committed,
// and which strings look like real secrets. Test fixtures may hold fake secrets on purpose.

export const SECRET_PATTERNS = [
  { name: 'Lanthra secret key or token', re: /\blth_(?:sec|pat)_[A-Za-z0-9_-]{30,}/ },
  { name: 'Stripe live key', re: /\b(?:sk|rk)_live_[A-Za-z0-9]{16,}/ },
  { name: 'AWS access key', re: /\bAKIA[0-9A-Z]{16}\b/ },
  {
    name: 'GitHub token',
    re: /\b(?:ghp|gho|ghu|ghs)_[A-Za-z0-9]{30,}|\bgithub_pat_[A-Za-z0-9_]{40,}/,
  },
  { name: 'Anthropic or OpenAI key', re: /\bsk-(?:ant|proj)-[A-Za-z0-9_-]{30,}/ },
  { name: 'Slack token', re: /\bxox[abprs]-[A-Za-z0-9-]{20,}/ },
  { name: 'Private key block', re: /-----BEGIN [A-Z ]*PRIVATE KEY-----/ },
  {
    name: 'Supabase service role JWT',
    re: /\beyJ[A-Za-z0-9_-]{20,}\.eyJ[A-Za-z0-9_-]*cm9sZSI6InNlcnZpY2Vfcm9sZS[A-Za-z0-9_-]*\.[A-Za-z0-9_-]+/,
  },
];

/** Files that may contain fake secrets: tests and fixtures. */
export function isFixture(path) {
  const p = path.replaceAll('\\', '/');
  return (
    /(_test\.go|\.test\.[cm]?[jt]sx?|\.spec\.[cm]?[jt]sx?)$/.test(p) ||
    p.includes('/testdata/') ||
    p.startsWith('scripts/hooks/')
  );
}

/** Paths that must never be written by an agent or committed. */
export function forbiddenPath(path) {
  const p = path.replaceAll('\\', '/');
  const base = p.split('/').pop() ?? '';
  if (/^\.env(\..+)?$/.test(base) && base !== '.env.example') {
    return '.env files hold secrets and never go into the repository or through an agent edit';
  }
  if (/(^|\/)(server\/internal\/web\/dist|ui\/build|ui\/\.svelte-kit)\//.test(p)) {
    return 'generated output: change the source and rebuild (npm run build:ui)';
  }
  if (/(^|\/)packages\/js\/[^/]+\/dist\//.test(p)) {
    return 'generated output: change src/ and run npm run build:js';
  }
  return '';
}

/** First secret found in text, or null. */
export function findSecret(text) {
  for (const { name, re } of SECRET_PATTERNS) {
    const m = text.match(re);
    if (m) return { name, sample: `${m[0].slice(0, 12)}…` };
  }
  return null;
}
