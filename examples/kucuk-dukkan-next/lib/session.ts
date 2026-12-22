import { createHmac, scryptSync, timingSafeEqual } from 'node:crypto';
import { cookies } from 'next/headers';

// A simple signed-cookie session for the example app. Real apps should use Supabase Auth or a
// mature session library; the point here is to produce flows.

const COOKIE = 'kd_session';

function secret(): string {
  return process.env.KD_SESSION_SECRET ?? 'local-test-secret';
}

function sign(value: string): string {
  return createHmac('sha256', secret()).update(value).digest('base64url');
}

export function passwordMatches(password: string, hash: string): boolean {
  const [kind, salt, expected] = hash.split('$');
  if (kind !== 'scrypt' || !salt || !expected) return false;
  const computed = scryptSync(password, salt, 32);
  const b = Buffer.from(expected, 'hex');
  return b.length === computed.length && timingSafeEqual(b, computed);
}

export async function startSession(userId: number): Promise<void> {
  const value = String(userId);
  (await cookies()).set(COOKIE, `${value}.${sign(value)}`, {
    httpOnly: true,
    sameSite: 'lax',
    path: '/',
  });
}

export async function currentUser(): Promise<number | null> {
  const raw = (await cookies()).get(COOKIE)?.value;
  if (!raw) return null;
  const [value, signature] = raw.split('.');
  if (!value || !signature || sign(value) !== signature) return null;
  const n = Number(value);
  return Number.isSafeInteger(n) ? n : null;
}
