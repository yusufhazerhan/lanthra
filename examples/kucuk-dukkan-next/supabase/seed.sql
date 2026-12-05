-- Küçük Dükkân başlangıç verisi. Yalnızca test verisi; gerçek kişi ya da ürün yok.
-- Test kullanıcıları (yalnız bu yerel örnek uygulama için; e-posta / parola):
--   deniz@kucukdukkan.test / Rh5mebvkJZLz
--   emre@kucukdukkan.test / pkBqd76k_yib

insert into public.urunler (ad, fiyat, stok, gorsel, aciklama) values
  ('Seramik kupa', 149.90, 25, '/urunler/kupa.svg', 'El yapımı, 350 ml.'),
  ('Keten çanta', 229.00, 12, '/urunler/canta.svg', 'Doğal keten, iç cepli.'),
  ('Defter seti', 89.50, 40, '/urunler/defter.svg', 'Üçlü set, noktalı sayfa.'),
  ('Bambu kalem', 34.90, 100, '/urunler/kalem.svg', 'Mavi mürekkep.'),
  ('Gizemli kutu', 199.00, 5, null, null); -- H1: kasıtlı eksik alanlı ürün

insert into public.kullanicilar (eposta, parola_ozeti) values
  ('deniz@kucukdukkan.test', 'scrypt$c8a760f6a5d51e569d9cf29da8b031cb$2db28fd47df0839edaab3205d2c87c4045eb0c5f0f2edafce41e43045ecf46f5'),
  ('emre@kucukdukkan.test', 'scrypt$8db5ddbda9f905184e72bd53d9a7aa4f$e4690a3fa92c434d394834d017093e6ab643210e938069350a2d57ba97f0ba22');
