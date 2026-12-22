import { NextResponse } from 'next/server';
import { enabledSwitches, setSwitches } from '@/lib/switches';

// Switch panel: tests turn bugs and slowness on and off here. Local use only.
export async function GET() {
  return NextResponse.json({ on: enabledSwitches() });
}

export async function POST(request: Request) {
  const changes = (await request.json()) as Record<string, boolean>;
  try {
    return NextResponse.json({ on: setSwitches(changes) });
  } catch (e) {
    return NextResponse.json({ error: (e as Error).message }, { status: 400 });
  }
}
