'use client';

import { useParams, useRouter } from 'next/navigation';
import { useEffect, useState } from 'react';
import { api, IstekHatasi, tl, useAnahtarlar } from '@/lib/istemci';

type Urun = { kimlik: number; ad: string; fiyat: number; gorsel: string | null; ozet: string };

// Ekran: Ürün ayrıntısı (/urun/[id]). S2, S3.
export default function UrunAyrintisi() {
  const { id } = useParams<{ id: string }>();
  const yonlendir = useRouter();
  const anahtarlar = useAnahtarlar();
  const [urun, setUrun] = useState<Urun | null>(null);
  const [ileti, setIleti] = useState<string | null>(null);

  useEffect(() => {
    api<Urun>(`/api/urunler/${id}`)
      .then(setUrun)
      .catch((e: Error) => setIleti(e.message));
  }, [id]);

  async function sepeteEkle() {
    // Y6: tıklamada uzun süren tarayıcı işi (kötü INP).
    if (anahtarlar.has('Y6')) {
      const bitis = performance.now() + 400;
      while (performance.now() < bitis) {
        /* ana iş parçacığını meşgul et */
      }
    }
    // H5: "Sepete ekle" düğmesinde tanımsız değer. Gövde try dışında hazırlanır: hata yakalanmaz,
    // tarayıcıya "işlenmemiş hata" olarak düşer (gerçek uygulamalardaki gibi).
    const secim = anahtarlar.has('H5') ? (undefined as unknown as { adet: number }) : { adet: 1 };
    const govde = JSON.stringify({ urun: urun?.kimlik, adet: secim.adet });
    try {
      await api('/api/sepet', { method: 'POST', body: govde });
      setIleti('Sepete eklendi.');
    } catch (e) {
      if (e instanceof IstekHatasi && e.durum === 401) yonlendir.push('/giris');
      else setIleti((e as Error).message);
    }
  }

  if (!urun) return <p className={ileti ? 'hata' : 'ileti'}>{ileti ?? 'Yükleniyor…'}</p>;
  return (
    <>
      <h1>{urun.ad}</h1>
      {urun.gorsel ? <img src={urun.gorsel} alt="" width={320} height={240} /> : null}
      <p>{urun.ozet || 'Açıklama yok.'}</p>
      <p>
        <strong>{tl(urun.fiyat)}</strong>
      </p>
      <button type="button" onClick={sepeteEkle}>
        Sepete ekle
      </button>
      {ileti && <p className="ileti">{ileti}</p>}
    </>
  );
}
