import { NextResponse } from 'next/server';
import { oturumdakiKullanici } from '@/lib/oturum';
import { db, veriHatasi } from '@/lib/supabase';

// Sepeti getirir.
export async function GET() {
  const kullanici = await oturumdakiKullanici();
  if (!kullanici) return NextResponse.json({ hata: 'Önce giriş yap' }, { status: 401 });
  const { data, error } = await db()
    .from('sepet_kalemleri')
    .select('kimlik, adet, urun:urunler(kimlik, ad, fiyat)')
    .eq('kullanici', kullanici)
    .order('kimlik');
  if (error) throw veriHatasi(error);
  return NextResponse.json(data);
}

// S3: sepete ekler.
export async function POST(istek: Request) {
  const kullanici = await oturumdakiKullanici();
  if (!kullanici) return NextResponse.json({ hata: 'Önce giriş yap' }, { status: 401 });
  const { urun, adet = 1 } = (await istek.json()) as { urun?: number; adet?: number };
  if (!urun || adet < 1) {
    return NextResponse.json({ hata: 'Geçersiz ürün ya da adet' }, { status: 400 });
  }
  const { data, error } = await db()
    .from('sepet_kalemleri')
    .insert({ kullanici, urun, adet })
    .select('kimlik')
    .single();
  if (error) throw veriHatasi(error);
  return NextResponse.json(data, { status: 201 });
}
