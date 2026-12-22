import { NextResponse } from 'next/server';
import { currentUser } from '@/lib/session';
import { db, dbError } from '@/lib/supabase';
import { isOn } from '@/lib/switches';

// S6: lists the orders.
export async function GET() {
  const userId = await currentUser();
  if (!userId) return NextResponse.json({ error: 'Sign in first' }, { status: 401 });

  if (!isOn('Y1')) {
    const { data, error } = await db()
      .from('orders')
      .select('id, total, status, created_at, order_items(product_id, quantity, price)')
      .eq('user_id', userId)
      .order('created_at', { ascending: false });
    if (error) throw dbError(error);
    return NextResponse.json(data);
  }

  // Y1: the items of each order are read with a separate query (repeated query).
  const { data: orders, error } = await db()
    .from('orders')
    .select('id, total, status, created_at')
    .eq('user_id', userId)
    .order('created_at', { ascending: false });
  if (error) throw dbError(error);
  const result = [];
  for (const s of orders) {
    const { data: items, error: e } = await db()
      .from('order_items')
      .select('product_id, quantity, price')
      .eq('order_id', s.id);
    if (e) throw dbError(e);
    result.push({ ...s, order_items: items });
  }
  return NextResponse.json(result);
}
