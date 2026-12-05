'use client';

import Link from 'next/link';
import { useCallback, useEffect, useState } from 'react';
import { api, tl, useAnahtarlar } from '@/lib/istemci';

type Kalem = { kimlik: number; adet: number; urun: { kimlik: number; ad: string; fiyat: number } };

// Ekran: Sepet (/sepet). S7.
export default function Sepet() {
  const anahtarlar = useAnahtarlar();
  const [kalemler, setKalemler] = useState<Kalem[] | null>(null);
  const [ileti, setIleti] = useState<string | null>(null);

  const yukle = useCallback(() => {
    api<Kalem[]>('/api/sepet')
      .then(setKalemler)
      .catch((e: Error) => setIleti(e.message));
  }, []);

  useEffect(() => {
    yukle();
  }, [yukle]);

  async function kaldir(kalemId: number) {
    // H9: ön yüzün var olmayan bir isteği çağırması (404).
    const yol = anahtarlar.has('H9') ? `/api/sepet-kalemi/${kalemId}` : `/api/sepet/${kalemId}`;
    try {
      await api(yol, { method: 'DELETE' });
      yukle();
    } catch (e) {
      setIleti((e as Error).message);
    }
  }

  const toplam = kalemler?.reduce((t, k) => t + Number(k.urun.fiyat) * k.adet, 0) ?? 0;

  return (
    <>
      <h1>Sepet</h1>
      {ileti && <p className="hata">{ileti}</p>}
      {kalemler?.length === 0 && <p className="ileti">Sepetin boş.</p>}
      {kalemler?.map((k) => (
        <div className="satir" key={k.kimlik}>
          <span>
            {k.urun.ad} × {k.adet}
          </span>
          <span>{tl(Number(k.urun.fiyat) * k.adet)}</span>
          <button type="button" className="ikincil" onClick={() => kaldir(k.kimlik)}>
            Kaldır
          </button>
        </div>
      ))}
      {kalemler && kalemler.length > 0 && (
        <p>
          Toplam: <strong>{tl(toplam)}</strong> · <Link href="/odeme">Ödemeye geç</Link>
        </p>
      )}
    </>
  );
}
