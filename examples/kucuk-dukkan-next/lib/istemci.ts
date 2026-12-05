'use client';

import { useEffect, useState } from 'react';

// Tarayıcı tarafı yardımcılar. Bütün istekler aynı kökenden /api/... yollarına gider.

export class IstekHatasi extends Error {
  constructor(
    public durum: number,
    mesaj: string,
  ) {
    super(mesaj);
  }
}

// İz bağlama (traceparent) artık @lanthra/browser'ın işi; burada yalnız düz fetch var.
export async function api<T>(yol: string, secenek?: RequestInit): Promise<T> {
  const yanit = await fetch(yol, {
    ...secenek,
    headers: { 'content-type': 'application/json', ...(secenek?.headers ?? {}) },
  });
  if (yanit.status === 204) return undefined as T;
  const govde = await yanit.json().catch(() => ({}));
  if (!yanit.ok)
    throw new IstekHatasi(yanit.status, govde.hata ?? `İstek başarısız (${yanit.status})`);
  return govde as T;
}

// Açık hata/yavaşlık anahtarları; tarayıcıda oluşan hatalar (H5, H8, H9, Y6, Y7) için gerekir.
export function useAnahtarlar(): Set<string> {
  const [acik, setAcik] = useState<Set<string>>(new Set());
  useEffect(() => {
    api<{ acik: string[] }>('/api/anahtarlar')
      .then((d) => setAcik(new Set(d.acik)))
      .catch(() => {});
  }, []);
  return acik;
}

export function tl(tutar: number | string): string {
  return `${Number(tutar).toLocaleString('tr-TR', { minimumFractionDigits: 2 })} TL`;
}
