import { NextResponse } from 'next/server';
import { acikMi } from '@/lib/anahtarlar';
import { oturumdakiKullanici } from '@/lib/oturum';
import { db, veriHatasi } from '@/lib/supabase';

// S6: siparişleri listeler.
export async function GET() {
  const kullanici = await oturumdakiKullanici();
  if (!kullanici) return NextResponse.json({ hata: 'Önce giriş yap' }, { status: 401 });

  if (!acikMi('Y1')) {
    const { data, error } = await db()
      .from('siparisler')
      .select('kimlik, tutar, durum, olusturma, siparis_kalemleri(urun, adet, fiyat)')
      .eq('kullanici', kullanici)
      .order('olusturma', { ascending: false });
    if (error) throw veriHatasi(error);
    return NextResponse.json(data);
  }

  // Y1: her sipariş için kalemlerin ayrı sorguyla çekilmesi (tekrarlayan sorgu).
  const { data: siparisler, error } = await db()
    .from('siparisler')
    .select('kimlik, tutar, durum, olusturma')
    .eq('kullanici', kullanici)
    .order('olusturma', { ascending: false });
  if (error) throw veriHatasi(error);
  const sonuc = [];
  for (const s of siparisler) {
    const { data: kalemler, error: e } = await db()
      .from('siparis_kalemleri')
      .select('urun, adet, fiyat')
      .eq('siparis', s.kimlik);
    if (e) throw veriHatasi(e);
    sonuc.push({ ...s, siparis_kalemleri: kalemler });
  }
  return NextResponse.json(sonuc);
}
