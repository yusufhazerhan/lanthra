// Lanthra sunucu tarafı kaydı (F2). LANTHRA_DISABLED=1 ile kapatılır.
import { registerLanthra } from '@lanthra/next';

export async function register() {
  await registerLanthra({ project: 'kucuk-dukkan' });
}
