import { NextResponse } from 'next/server';
import { db, dbError } from '@/lib/supabase';
import { isOn } from '@/lib/switches';

type Notification = { order: number; status: 'paid' | 'failed' };

// S8: notification from the payment service (a flow without a user action).
export async function POST(request: Request) {
  const { order: incoming, status } = (await request.json()) as Notification;
  // H12: the order is not found while handling the notification; work on an empty value.
  const orderId = isOn('H12') ? -1 : incoming;
  const { data, error } = await db()
    .from('orders')
    .select('id, status')
    .eq('id', orderId)
    .maybeSingle();
  if (error) throw dbError(error);

  if (!data && !isOn('H12')) {
    return NextResponse.json({ error: 'Order not found' }, { status: 404 });
  }
  // With the switch on, data is null and the access below throws a TypeError.
  const order = data as { id: number; status: string };
  if (order.status !== status) {
    const { error: e } = await db().from('orders').update({ status }).eq('id', order.id);
    if (e) throw dbError(e);
  }
  return NextResponse.json({ ok: true });
}
