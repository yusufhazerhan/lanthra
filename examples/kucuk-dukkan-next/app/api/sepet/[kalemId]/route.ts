import { NextResponse } from 'next/server';
import { oturumdakiKullanici } from '@/lib/oturum';
import { db, veriHatasi } from '@/lib/supabase';

// S7: sepetten siler.
export async function DELETE(_: Request, { params }: { params: Promise<{ kalemId: string }> }) {
  const kullanici = await oturumdakiKullanici();
  if (!kullanici) return NextResponse.json({ hata: 'Önce giriş yap' }, { status: 401 });
  const { kalemId } = await params;
  const { error } = await db()
    .from('sepet_kalemleri')
    .delete()
    .eq('kimlik', kalemId)
    .eq('kullanici', kullanici);
  if (error) throw veriHatasi(error);
  return new NextResponse(null, { status: 204 });
}
