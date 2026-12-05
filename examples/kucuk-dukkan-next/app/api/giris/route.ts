import { NextResponse } from 'next/server';
import { oturumAc, parolaDogruMu } from '@/lib/oturum';
import { db, veriHatasi } from '@/lib/supabase';

// S4: oturum açar.
export async function POST(istek: Request) {
  const { eposta, parola } = (await istek.json()) as { eposta?: string; parola?: string };
  if (!eposta || !parola) {
    return NextResponse.json({ hata: 'E-posta ve parola gerekli' }, { status: 400 });
  }
  const { data: k, error } = await db()
    .from('kullanicilar')
    .select('kimlik, parola_ozeti')
    .eq('eposta', eposta.trim().toLowerCase())
    .maybeSingle();
  if (error) throw veriHatasi(error);
  if (!k || !parolaDogruMu(parola, k.parola_ozeti)) {
    return NextResponse.json({ hata: 'E-posta ya da parola yanlış' }, { status: 401 });
  }
  await oturumAc(k.kimlik);
  return NextResponse.json({ tamam: true });
}
