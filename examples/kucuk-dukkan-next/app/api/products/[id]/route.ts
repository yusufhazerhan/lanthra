import { NextResponse } from 'next/server';
import { db, dbError } from '@/lib/supabase';
import { isOn } from '@/lib/switches';

// S2: returns one product.
export async function GET(_: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const { data: product, error } = await db()
    .from('products')
    .select('*')
    .eq('id', id)
    .maybeSingle();
  if (error) throw dbError(error);
  if (!product) return NextResponse.json({ error: 'Product not found' }, { status: 404 });

  // H1: work on an empty value for a product with a missing field. Guarded while the switch is off.
  const summary: string = isOn('H1')
    ? product.description.trim()
    : (product.description ?? '').trim();
  return NextResponse.json({ ...product, summary });
}
