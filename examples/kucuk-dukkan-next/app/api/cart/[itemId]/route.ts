import { NextResponse } from 'next/server';
import { currentUser } from '@/lib/session';
import { db, dbError } from '@/lib/supabase';

// S7: removes from the cart.
export async function DELETE(_: Request, { params }: { params: Promise<{ itemId: string }> }) {
  const userId = await currentUser();
  if (!userId) return NextResponse.json({ error: 'Sign in first' }, { status: 401 });
  const { itemId } = await params;
  const { error } = await db().from('cart_items').delete().eq('id', itemId).eq('user_id', userId);
  if (error) throw dbError(error);
  return new NextResponse(null, { status: 204 });
}
