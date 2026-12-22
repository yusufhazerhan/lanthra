// Lanthra's server-side recording. LANTHRA_DISABLED=1 turns it off.
import { registerLanthra } from '@lanthra/next';

export async function register() {
  await registerLanthra({ project: 'kucuk-dukkan' });
}
