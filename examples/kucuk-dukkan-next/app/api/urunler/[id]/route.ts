import { NextResponse } from 'next/server';
import { acikMi } from '@/lib/anahtarlar';
import { db, veriHatasi } from '@/lib/supabase';

// S2: tek ürünü getirir.
export async function GET(_: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const { data: urun, error } = await db()
    .from('urunler')
    .select('*')
    .eq('kimlik', id)
    .maybeSingle();
  if (error) throw veriHatasi(error);
  if (!urun) return NextResponse.json({ hata: 'Ürün bulunamadı' }, { status: 404 });

  // H1: eksik alanlı üründe boş değer üzerinde işlem. Anahtar kapalıyken boş alan korunur.
  const ozet: string = acikMi('H1') ? urun.aciklama.trim() : (urun.aciklama ?? '').trim();
  return NextResponse.json({ ...urun, ozet });
}
