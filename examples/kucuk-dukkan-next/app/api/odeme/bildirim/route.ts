import { NextResponse } from 'next/server';
import { acikMi } from '@/lib/anahtarlar';
import { db, veriHatasi } from '@/lib/supabase';

type Bildirim = { siparis: number; durum: 'odendi' | 'basarisiz' };

// S8: ödeme servisinden gelen bildirim (kullanıcı eylemi olmayan akış).
export async function POST(istek: Request) {
  const { siparis: gelen, durum } = (await istek.json()) as Bildirim;
  // H12: bildirim işlenirken sipariş bulunamıyor; boş değer üzerinde işlem.
  const siparisKimlik = acikMi('H12') ? -1 : gelen;
  const { data, error } = await db()
    .from('siparisler')
    .select('kimlik, durum')
    .eq('kimlik', siparisKimlik)
    .maybeSingle();
  if (error) throw veriHatasi(error);

  if (!data && !acikMi('H12')) {
    return NextResponse.json({ hata: 'Sipariş bulunamadı' }, { status: 404 });
  }
  // Anahtar açıkken data null; aşağıdaki erişim TypeError fırlatır.
  const siparis = data as { kimlik: number; durum: string };
  if (siparis.durum !== durum) {
    const { error: e } = await db()
      .from('siparisler')
      .update({ durum })
      .eq('kimlik', siparis.kimlik);
    if (e) throw veriHatasi(e);
  }
  return NextResponse.json({ tamam: true });
}
