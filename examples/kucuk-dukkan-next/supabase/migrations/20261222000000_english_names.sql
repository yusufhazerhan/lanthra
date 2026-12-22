-- English names for the example shop's tables, columns and stored values, so what Lanthra shows
-- ("select products") reads the same as the rest of the example.

alter table public.urunler rename to products;
alter table public.products rename column kimlik to id;
alter table public.products rename column ad to name;
alter table public.products rename column fiyat to price;
alter table public.products rename column stok to stock;
alter table public.products rename column gorsel to image;
alter table public.products rename column aciklama to description;

alter table public.kullanicilar rename to users;
alter table public.users rename column kimlik to id;
alter table public.users rename column eposta to email;
alter table public.users rename column parola_ozeti to password_hash;

alter table public.sepet_kalemleri rename to cart_items;
alter table public.cart_items rename column kimlik to id;
alter table public.cart_items rename column kullanici to user_id;
alter table public.cart_items rename column urun to product_id;
alter table public.cart_items rename column adet to quantity;

alter table public.siparisler rename to orders;
alter table public.orders rename column kimlik to id;
alter table public.orders rename column kullanici to user_id;
alter table public.orders rename column tutar to total;
alter table public.orders rename column durum to status;
alter table public.orders rename column tekil_anahtar to unique_key;
alter table public.orders rename column olusturma to created_at;
alter table public.orders drop constraint siparisler_durum_check;
update public.orders
set status = case status when 'bekliyor' then 'waiting' when 'odendi' then 'paid' else 'failed' end;
alter table public.orders alter column status set default 'waiting';
alter table public.orders
add constraint orders_status_check check (status in ('waiting', 'paid', 'failed'));

alter table public.siparis_kalemleri rename to order_items;
alter table public.order_items rename column kimlik to id;
alter table public.order_items rename column siparis to order_id;
alter table public.order_items rename column urun to product_id;
alter table public.order_items rename column adet to quantity;
alter table public.order_items rename column fiyat to price;

-- Y2: an artificially delayed query on the product list.
drop function public.yavas_urunler(double precision);
create function public.slow_products(wait_s double precision default 1.5)
returns setof public.products
language sql
as $$
  select pg_sleep(wait_s);
  select * from public.products order by id;
$$;
