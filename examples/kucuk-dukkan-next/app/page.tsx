'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { api, tl, useAnahtarlar } from '@/lib/istemci';

type Urun = { kimlik: number; ad: string; fiyat: number; gorsel: string | null };

// Ekran: Ürünler (/). S1.
export default function Urunler() {
  const anahtarlar = useAnahtarlar();
  const [urunler, setUrunler] = useState<Urun[] | null>(null);
  const [hata, setHata] = useState<string | null>(null);
  const [duyuru, setDuyuru] = useState(false);

  useEffect(() => {
    api<Urun[]>('/api/urunler')
      .then(setUrunler)
      .catch((e: Error) => setHata(e.message));
  }, []);

  // Y7: sonradan yüklenen içerik sayfayı aşağı kaydırır (kötü CLS).
  useEffect(() => {
    if (!anahtarlar.has('Y7')) return;
    const t = setTimeout(() => setDuyuru(true), 1200);
    return () => clearTimeout(t);
  }, [anahtarlar]);

  return (
    <>
      {duyuru && <div className="duyuru">Kargo bu hafta ücretsiz!</div>}
      <h1>Ürünler</h1>
      {hata && <p className="hata">{hata}</p>}
      {!urunler && !hata && <p className="ileti">Yükleniyor…</p>}
      <div className="izgara">
        {urunler?.map((u, i) => (
          <Link key={`${u.kimlik}-${i}`} href={`/urun/${u.kimlik}`} className="kart">
            {u.gorsel ? <img src={u.gorsel} alt="" width={200} height={150} /> : null}
            <strong>{u.ad}</strong>
            <div>{tl(u.fiyat)}</div>
          </Link>
        ))}
      </div>
    </>
  );
}
