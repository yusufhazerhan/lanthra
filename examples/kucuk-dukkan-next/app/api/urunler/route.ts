import { NextResponse } from 'next/server';
import { acikMi } from '@/lib/anahtarlar';
import { db, veriHatasi } from '@/lib/supabase';

// S1: ürünleri listeler.
export async function GET() {
  // Y2: yapay olarak bekletilen sorgu (veritabanında pg_sleep).
  const { data, error } = acikMi('Y2')
    ? await db().rpc('yavas_urunler', { bekleme_sn: 1.5 })
    : await db().from('urunler').select('*').order('kimlik');
  if (error) throw veriHatasi(error);

  // Y4: ürün listesinin çok büyük yanıt dönmesi.
  if (acikMi('Y4') && data.length) {
    const dolgu = 'x'.repeat(2000);
    const buyuk = Array.from({ length: 2000 }, (_, i) => ({ ...data[i % data.length], dolgu }));
    return NextResponse.json(buyuk);
  }
  return NextResponse.json(data);
}
