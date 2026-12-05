import { NextResponse } from 'next/server';
import { acikMi } from '@/lib/anahtarlar';
import { odemeAl } from '@/lib/odeme';
import { oturumdakiKullanici } from '@/lib/oturum';
import { db, veriHatasi } from '@/lib/supabase';

type Kalem = { urun: number; adet: number; urunler: { fiyat: number } | null };

// S5: sipariş oluşturur, ödeme alır.
export async function POST(istek: Request) {
  // H4: oturumsuz sipariş denemesi. Anahtar açıkken oturum yok sayılır.
  const kullanici = acikMi('H4') ? null : await oturumdakiKullanici();
  if (!kullanici) {
    return NextResponse.json({ hata: 'Sipariş için giriş yapmalısın' }, { status: 401 });
  }

  const { tekil_anahtar } = (await istek.json()) as { tekil_anahtar?: string };
  if (!tekil_anahtar) return NextResponse.json({ hata: 'tekil_anahtar gerekli' }, { status: 400 });

  const { data: kalemler, error: e1 } = await db()
    .from('sepet_kalemleri')
    .select('urun, adet, urunler(fiyat)')
    .eq('kullanici', kullanici)
    .returns<Kalem[]>();
  if (e1) throw veriHatasi(e1);
  if (!kalemler.length) return NextResponse.json({ hata: 'Sepet boş' }, { status: 400 });

  const tutar = kalemler.reduce((t, k) => t + Number(k.urunler?.fiyat ?? 0) * k.adet, 0);
  const yeniSiparis = { kullanici, tutar, tekil_anahtar };

  const { data: siparis, error: e2 } = await db()
    .from('siparisler')
    .insert(yeniSiparis)
    .select('kimlik')
    .single();
  if (e2) throw veriHatasi(e2);

  // H2: aynı siparişin iki kez yazılması; tekil_anahtar benzersizlik kısıtı ihlal edilir.
  if (acikMi('H2')) {
    const { error } = await db().from('siparisler').insert(yeniSiparis);
    if (error) throw veriHatasi(error);
  }

  const odeme = await odemeAl(tutar, siparis.kimlik);

  const { error: e3 } = await db()
    .from('siparis_kalemleri')
    .insert(
      kalemler.map((k) => ({
        siparis: siparis.kimlik,
        urun: k.urun,
        adet: k.adet,
        fiyat: k.urunler?.fiyat ?? 0,
      })),
    );
  if (e3) throw veriHatasi(e3);

  const { error: e4 } = await db().from('sepet_kalemleri').delete().eq('kullanici', kullanici);
  if (e4) throw veriHatasi(e4);

  return NextResponse.json(
    { siparis: siparis.kimlik, odeme: odeme.odeme_kimligi },
    { status: 201 },
  );
}
