import { NextResponse } from 'next/server';
import { passwordMatches, startSession } from '@/lib/session';
import { db, dbError } from '@/lib/supabase';

// S4: signs in.
export async function POST(request: Request) {
  const { email, password } = (await request.json()) as { email?: string; password?: string };
  if (!email || !password) {
    return NextResponse.json({ error: 'E-mail and password are required' }, { status: 400 });
  }
  const { data: k, error } = await db()
    .from('users')
    .select('id, password_hash')
    .eq('email', email.trim().toLowerCase())
    .maybeSingle();
  if (error) throw dbError(error);
  if (!k || !passwordMatches(password, k.password_hash)) {
    return NextResponse.json({ error: 'Wrong e-mail or password' }, { status: 401 });
  }
  await startSession(k.id);
  return NextResponse.json({ ok: true });
}
