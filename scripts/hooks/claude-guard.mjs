// Claude Code PreToolUse hook (Edit, Write, MultiEdit): refuses edits that would write a secret,
// touch a .env file or change generated output. Exit 2 blocks the edit and shows the reason to the
// agent. Anything unexpected (bad input) lets the edit through: the hook must never wedge a session.
import { findSecret, forbiddenPath, isFixture } from './secrets.mjs';

let raw = '';
for await (const chunk of process.stdin) raw += chunk;

let input;
try {
  input = JSON.parse(raw);
} catch {
  process.exit(0);
}
const ti = input.tool_input ?? {};
const file = String(ti.file_path ?? '');
const root = (process.env.CLAUDE_PROJECT_DIR ?? process.cwd()).replaceAll('\\', '/');
const rel = file.replaceAll('\\', '/').replace(`${root}/`, '');

const why = forbiddenPath(rel);
if (why) {
  process.stderr.write(`Lanthra guard: ${rel}: ${why}.\n`);
  process.exit(2);
}

const text = [ti.content, ti.new_string, ...(ti.edits ?? []).map((e) => e.new_string)]
  .filter((v) => typeof v === 'string')
  .join('\n');
if (!isFixture(rel)) {
  const hit = findSecret(text);
  if (hit) {
    process.stderr.write(
      `Lanthra guard: ${rel} would contain a ${hit.name} (${hit.sample}). ` +
        'Read secrets from environment variables; never write them into files.\n',
    );
    process.exit(2);
  }
}
process.exit(0);
