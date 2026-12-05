import { createHmac, scryptSync, timingSafeEqual } from 'node:crypto';
import { cookies } from 'next/headers';

// Örnek uygulama için basit, imzalı çerez oturumu. Gerçek uygulamalarda Supabase Auth
// ya da olgun bir oturum kitaplığı kullanılmalı; burada amaç akış üretmektir.

const CEREZ = 'kd_oturum';

function sir(): string {
  return process.env.KD_OTURUM_SIRRI ?? 'yerel-test-sirri';
}

function imzala(deger: string): string {
  return createHmac('sha256', sir()).update(deger).digest('base64url');
}

export function parolaDogruMu(parola: string, ozet: string): boolean {
  const [tur, tuz, beklenen] = ozet.split('$');
  if (tur !== 'scrypt' || !tuz || !beklenen) return false;
  const hesap = scryptSync(parola, tuz, 32);
  const b = Buffer.from(beklenen, 'hex');
  return b.length === hesap.length && timingSafeEqual(b, hesap);
}

export async function oturumAc(kullaniciKimlik: number): Promise<void> {
  const deger = String(kullaniciKimlik);
  (await cookies()).set(CEREZ, `${deger}.${imzala(deger)}`, {
    httpOnly: true,
    sameSite: 'lax',
    path: '/',
  });
}

export async function oturumdakiKullanici(): Promise<number | null> {
  const ham = (await cookies()).get(CEREZ)?.value;
  if (!ham) return null;
  const [deger, imza] = ham.split('.');
  if (!deger || !imza || imzala(deger) !== imza) return null;
  const n = Number(deger);
  return Number.isSafeInteger(n) ? n : null;
}
