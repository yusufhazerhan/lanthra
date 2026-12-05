// `node --import @lanthra/node/register app.js`: starts Lanthra before the app's own code.
// For ESM apps the import hook lets instrumentation see `import express from 'express'`.
import { register } from 'node:module';
import { startLanthra } from './index.js';

/**
 * The only modules the hook may wrap: the ones Lanthra's instrumentations patch. Wrapping every
 * module breaks packages that keep state in live `export let` bindings (seen with openai v4
 * failed on start). Undici is traced through diagnostics channels and needs no hook.
 */
export const HOOKED_MODULES = [
  'express',
  'pg',
  'pg-pool',
  'http',
  'https',
  'node:http',
  'node:https',
];

try {
  register('@opentelemetry/instrumentation/hook.mjs', import.meta.url, {
    data: { include: HOOKED_MODULES },
  });
} catch {
  // Older Node without module.register: CommonJS apps are still instrumented.
}
startLanthra();
