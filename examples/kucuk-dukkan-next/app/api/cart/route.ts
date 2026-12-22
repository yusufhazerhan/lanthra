import { NextResponse } from 'next/server';
import { currentUser } from '@/lib/session';
import { db, dbError } from '@/lib/supabase';

// Returns the cart.
export async function GET() {
  const userId = await currentUser();
  if (!userId) return NextResponse.json({ error: 'Sign in first' }, { status: 401 });
  const { data, error } = await db()
    .from('cart_items')
    .select('id, quantity, product:products(id, name, price)')
    .eq('user_id', userId)
    .order('id');
  if (error) throw dbError(error);
  return NextResponse.json(data);
}

// S3: adds to the cart.
export async function POST(request: Request) {
  const userId = await currentUser();
  if (!userId) return NextResponse.json({ error: 'Sign in first' }, { status: 401 });
  const { product, quantity = 1 } = (await request.json()) as {
    product?: number;
    quantity?: number;
  };
  if (!product || quantity < 1) {
    return NextResponse.json({ error: 'Invalid product or quantity' }, { status: 400 });
  }
  const { data, error } = await db()
    .from('cart_items')
    .insert({ user_id: userId, product_id: product, quantity })
    .select('id')
    .single();
  if (error) throw dbError(error);
  return NextResponse.json(data, { status: 201 });
}
