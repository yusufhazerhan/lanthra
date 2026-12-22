-- Küçük Dükkân starting data. Test data only; no real people or products.
-- Test users (for this local example app only; e-mail / password):
--   deniz@kucukdukkan.test / Rh5mebvkJZLz
--   emre@kucukdukkan.test / pkBqd76k_yib

insert into public.products (name, price, stock, image, description) values
  ('Ceramic mug', 14.90, 25, '/products/mug.svg', 'Handmade, 350 ml.'),
  ('Linen bag', 24.00, 12, '/products/bag.svg', 'Natural linen, with an inside pocket.'),
  ('Notebook set', 9.50, 40, '/products/notebook.svg', 'Set of three, dotted pages.'),
  ('Bamboo pen', 3.50, 100, '/products/pen.svg', 'Blue ink.'),
  ('Mystery box', 19.00, 5, null, null); -- H1: missing fields on purpose

insert into public.users (email, password_hash) values
  ('deniz@kucukdukkan.test', 'scrypt$c8a760f6a5d51e569d9cf29da8b031cb$2db28fd47df0839edaab3205d2c87c4045eb0c5f0f2edafce41e43045ecf46f5'),
  ('emre@kucukdukkan.test', 'scrypt$8db5ddbda9f905184e72bd53d9a7aa4f$e4690a3fa92c434d394834d017093e6ab643210e938069350a2d57ba97f0ba22');
