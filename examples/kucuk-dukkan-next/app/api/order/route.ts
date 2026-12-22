import { NextResponse } from 'next/server';
import { charge } from '@/lib/payment';
import { currentUser } from '@/lib/session';
import { db, dbError } from '@/lib/supabase';
import { isOn } from '@/lib/switches';

type Item = { product_id: number; quantity: number; products: { price: number } | null };

// S5: creates the order and takes the payment.
export async function POST(request: Request) {
  // H4: an order attempt without a session. With the switch on, the session is ignored.
  const userId = isOn('H4') ? null : await currentUser();
  if (!userId) {
    return NextResponse.json({ error: 'Sign in to place an order' }, { status: 401 });
  }

  const { unique_key } = (await request.json()) as { unique_key?: string };
  if (!unique_key) return NextResponse.json({ error: 'unique_key is required' }, { status: 400 });

  const { data: items, error: e1 } = await db()
    .from('cart_items')
    .select('product_id, quantity, products(price)')
    .eq('user_id', userId)
    .returns<Item[]>();
  if (e1) throw dbError(e1);
  if (!items.length) return NextResponse.json({ error: 'The cart is empty' }, { status: 400 });

  const total = items.reduce((t, k) => t + Number(k.products?.price ?? 0) * k.quantity, 0);
  const newOrder = { user_id: userId, total, unique_key };

  const { data: order, error: e2 } = await db()
    .from('orders')
    .insert(newOrder)
    .select('id')
    .single();
  if (e2) throw dbError(e2);

  // H2: the same order is written twice; the unique_key constraint is violated.
  if (isOn('H2')) {
    const { error } = await db().from('orders').insert(newOrder);
    if (error) throw dbError(error);
  }

  const payment = await charge(total, order.id);

  const { error: e3 } = await db()
    .from('order_items')
    .insert(
      items.map((k) => ({
        order_id: order.id,
        product_id: k.product_id,
        quantity: k.quantity,
        price: k.products?.price ?? 0,
      })),
    );
  if (e3) throw dbError(e3);

  const { error: e4 } = await db().from('cart_items').delete().eq('user_id', userId);
  if (e4) throw dbError(e4);

  return NextResponse.json({ order: order.id, payment: payment.payment_id }, { status: 201 });
}
