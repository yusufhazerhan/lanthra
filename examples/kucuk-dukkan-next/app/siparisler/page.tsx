'use client';

import { useEffect, useState } from 'react';
import { api, tl, useAnahtarlar } from '@/lib/istemci';

type Siparis = {
  kimlik: number;
  tutar: number;
  durum: string;
  olusturma: string;
  siparis_kalemleri: { urun: number; adet: number; fiyat: number }[];
};

// Ekran: Siparişlerim (/siparisler). S6.
export default function Siparisler() {
  const anahtarlar = useAnahtarlar();
  const [siparisler, setSiparisler] = useState<Siparis[] | null>(null);
  const [hata, setHata] = useState<string | null>(null);

  useEffect(() => {
    const istek = api<Siparis[]>('/api/siparisler');
    // H8: tarayıcıda işlenmeyen söz reddi. Anahtar açıkken her yüklemede reddedilir ve yakalanmaz.
    if (anahtarlar.has('H8')) {
      istek.then((s) => {
        setSiparisler(s);
        throw new Error('Sipariş özeti hesaplanamadı');
      });
      return;
    }
    istek.then(setSiparisler).catch((e: Error) => setHata(e.message));
  }, [anahtarlar]);

  return (
    <>
      <h1>Siparişlerim</h1>
      {hata && <p className="hata">{hata}</p>}
      {siparisler?.length === 0 && <p className="ileti">Henüz siparişin yok.</p>}
      {siparisler?.map((s) => (
        <div className="satir" key={s.kimlik}>
          <span>#{s.kimlik}</span>
          <span>{new Date(s.olusturma).toLocaleString('tr-TR')}</span>
          <span>{s.siparis_kalemleri.length} kalem</span>
          <span>{tl(s.tutar)}</span>
          <span>{s.durum}</span>
        </div>
      ))}
    </>
  );
}
