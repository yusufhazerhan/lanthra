import { acikMi } from './anahtarlar';

// Sahte ödeme servisine çağrı (dış servis adımı). Servis: examples/ortak/odeme-servisi.mjs

export type OdemeSonucu = { durum: 'onaylandi'; odeme_kimligi: string };

export async function odemeAl(tutar: number, siparisKimlik: number): Promise<OdemeSonucu> {
  // H6: ödeme servisi adresini taşıyan ortam değişkeni eksik.
  const taban = acikMi('H6') ? undefined : process.env.ODEME_SERVISI_URL;
  if (!taban) throw new Error('ODEME_SERVISI_URL tanımlı değil');

  // Servise hangi davranışı göstereceği anahtarlardan söylenir (H3, H10, H11, Y3).
  const senaryo = (['H3', 'H10', 'H11', 'Y3'] as const).find((a) => acikMi(a)) ?? 'normal';
  const bildirimAdresi = `${process.env.KD_UYGULAMA_URL ?? 'http://127.0.0.1:3000'}/api/odeme/bildirim`;

  let yanit: Response;
  try {
    yanit = await fetch(`${taban}/odeme?senaryo=${senaryo}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ tutar, siparis: siparisKimlik, bildirim_adresi: bildirimAdresi }),
      // H3: servis 10 sn bekler; istemci 3 sn sonra vazgeçer (zaman aşımı).
      signal: AbortSignal.timeout(3000),
    });
  } catch (e) {
    // AbortSignal.timeout bir DOMException fırlatır; Next.js onu düzgün raporlayamıyor.
    // Sıradan bir Error'a çevrilir, özgün hata `cause` içinde korunur.
    if (e instanceof Error && e.name === 'TimeoutError') {
      throw new Error('Ödeme servisi 3 sn içinde yanıt vermedi (zaman aşımı)', { cause: e });
    }
    throw e;
  }
  if (!yanit.ok) throw new Error(`Ödeme servisi ${yanit.status} döndü`);
  // H10: servis bozuk JSON döner; burada ayrıştırma hatası oluşur.
  return (await yanit.json()) as OdemeSonucu;
}
