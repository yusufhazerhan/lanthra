# Küçük Dükkân · Next.js + Supabase

Lanthra'nın örnek uygulaması. Tanım ve bağlayıcı adlar: [docs/16-test-stratejisi.md](../../docs/16-test-stratejisi.md). Bu sürüm F0.5'in iskeletidir; henüz Lanthra paketi takılı değil (F2).

## Gerekenler

- Node 20.9+ (depo kökünde `npm install`)
- Docker Desktop açık (yerel Supabase için)

## Çalıştırma

Üç ayrı terminalde, bu klasörde:

```
npm run db:start      # yerel Supabase; şema ve başlangıç verisi yüklenir
npm run odeme         # sahte ödeme servisi, http://127.0.0.1:4500
npm run dev           # uygulama, http://localhost:3000
```

İlk seferde `.env.example` dosyasını `.env.local` olarak kopyala ve `SUPABASE_SERVICE_ROLE_KEY` değerini `db:start` çıktısından al. Veriyi sıfırlamak için `npm run db:reset`.

Test kullanıcılarının e-posta ve parolaları `supabase/seed.sql` dosyasının başındaki yorumdadır.

## Hata ve yavaşlık anahtarları

Açılışta `KD_ANAHTARLAR=H1,Y2` gibi; çalışırken:

```
curl -X POST localhost:3000/api/anahtarlar -H "content-type: application/json" -d '{"H3":true}'
curl localhost:3000/api/anahtarlar
```

| Anahtar                                           | Nerede                            | Durum                              |
| ------------------------------------------------- | --------------------------------- | ---------------------------------- |
| H1, H2, H3, H4, H6, H7, H10, H11, H12             | Sunucu, veritabanı, ödeme servisi | Uygulandı                          |
| H5, H8, H9                                        | Tarayıcı                          | Uygulandı                          |
| Y1, Y2, Y3, Y4                                    | Sunucu, veritabanı, ödeme servisi | Uygulandı                          |
| Y6, Y7                                            | Tarayıcı                          | Uygulandı                          |
| Y5 (büyük görsel, kötü LCP), Y8 (soğuk başlangıç) | —                                 | F2'de, tarayıcı paketiyle birlikte |

## Supabase'e dair notlar (F0.18)

- Veri erişimi sunucu tarafında `@supabase/supabase-js` ile yapılır; bu yüzden veri adımları izde PostgREST'e giden HTTP çağrıları olarak görünür, doğrudan SQL olarak değil. Lanthra'nın bunları "veri: tablo" adımına çevirmesi F0.18 denemesinin konusudur.
- Oturum, örneği basit tutmak için kendi `kullanicilar` tablosu ve imzalı çerezle yapılır (tanım beş yığında aynı olmalı). Gerçek uygulamalarda Supabase Auth kullanılır; bu fark F2'de yeniden değerlendirilir.
- Tablolarda RLS açık ve politika yok: tarayıcıdan anon anahtarla doğrudan erişim kapalı, uygulama yalnız service role ile sunucudan erişir.

## İlk çalıştırmadan bulgular (2026-11-26)

- Uçtan uca akış çalışıyor: giriş, sepete ekleme, sipariş, ödeme bildirimiyle durumun `odendi` olması, siparişler. H1, H2, H3, H4, H11 ve Y2 beklenen hatayı ya da gecikmeyi veriyor.
- **F5 için not:** `AbortSignal.timeout` bir `DOMException` fırlatır. Next.js 16 bunu raporlarken mesajı değiştirmeye çalışıp `unhandledRejection: Cannot set property message` ile asıl hatayı gizliyor. Örnek uygulamada zaman aşımı sıradan bir `Error`'a çevrildi (`lib/odeme.ts`). Lanthra'nın sorun motoru `DOMException` türündeki hataları ve `cause` zincirini ayrıca ele almalı; kullanıcıların uygulamaları bu sarmalamayı yapmayacak.
- H2 ve H11'de sipariş satırı `bekliyor` durumunda kalıyor (ödeme ya da ikinci yazım başarısız). Bu bilinçli; gerçek uygulamalardaki yarım kalan işlemleri temsil ediyor.
