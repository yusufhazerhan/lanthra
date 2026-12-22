import { NextResponse } from 'next/server';
import { db, dbError } from '@/lib/supabase';
import { isOn } from '@/lib/switches';

// S1: lists the products.
export async function GET() {
  // Y2: an artificially delayed query (pg_sleep in the database).
  const { data, error } = isOn('Y2')
    ? await db().rpc('slow_products', { wait_s: 1.5 })
    : await db().from('products').select('*').order('id');
  if (error) throw dbError(error);

  // Y4: the product list returns a very large response.
  if (isOn('Y4') && data.length) {
    const padding = 'x'.repeat(2000);
    const large = Array.from({ length: 2000 }, (_, i) => ({ ...data[i % data.length], padding }));
    return NextResponse.json(large);
  }
  return NextResponse.json(data);
}
