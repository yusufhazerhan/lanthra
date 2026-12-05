'use client';

import Link from 'next/link';
import { useState } from 'react';
import { api } from '@/lib/istemci';

// Ekran: Ödeme (/odeme). S5.
export default function Odeme() {
  const [durum, setDurum] = useState<'hazir' | 'gonderiliyor' | 'tamam'>('hazir');
  const [ileti, setIleti] = useState<string | null>(null);

  async function tamamla() {
    setDurum('gonderiliyor');
    setIleti(null);
    try {
      const sonuc = await api<{ siparis: number }>('/api/siparis', {
        method: 'POST',
        body: JSON.stringify({ tekil_anahtar: crypto.randomUUID() }),
      });
      setDurum('tamam');
      setIleti(`Siparişin alındı (#${sonuc.siparis}).`);
    } catch (e) {
      setDurum('hazir');
      setIleti((e as Error).message);
    }
  }

  return (
    <>
      <h1>Ödeme</h1>
      {durum === 'tamam' ? (
        <p>
          {ileti} <Link href="/siparisler">Siparişlerim</Link>
        </p>
      ) : (
        <>
          <p className="ileti">Kart bilgisi istenmez; ödeme sahte servisle alınır.</p>
          <button type="button" onClick={tamamla} disabled={durum === 'gonderiliyor'}>
            Siparişi tamamla
          </button>
          {ileti && <p className="hata">{ileti}</p>}
        </>
      )}
    </>
  );
}
