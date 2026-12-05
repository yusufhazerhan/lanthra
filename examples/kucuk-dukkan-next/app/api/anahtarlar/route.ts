import { NextResponse } from 'next/server';
import { acikAnahtarlar, ayarla } from '@/lib/anahtarlar';

// Anahtar paneli: testler hata ve yavaşlıkları buradan açıp kapatır. Yalnız yerel kullanım.
export async function GET() {
  return NextResponse.json({ acik: acikAnahtarlar() });
}

export async function POST(istek: Request) {
  const degisiklikler = (await istek.json()) as Record<string, boolean>;
  try {
    return NextResponse.json({ acik: ayarla(degisiklikler) });
  } catch (e) {
    return NextResponse.json({ hata: (e as Error).message }, { status: 400 });
  }
}
