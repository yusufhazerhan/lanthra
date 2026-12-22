// Bug and slowness switches (docs/16). Tests turn them on and off through /api/switches; the
// starting values come from the KD_SWITCHES environment variable.

export const BUG_SWITCHES = [
  'H1',
  'H2',
  'H3',
  'H4',
  'H5',
  'H6',
  'H7',
  'H8',
  'H9',
  'H10',
  'H11',
  'H12',
] as const;
export const SLOW_SWITCHES = ['Y1', 'Y2', 'Y3', 'Y4', 'Y5', 'Y6', 'Y7', 'Y8'] as const;
export type Switch = (typeof BUG_SWITCHES)[number] | (typeof SLOW_SWITCHES)[number];

const VALID = new Set<string>([...BUG_SWITCHES, ...SLOW_SWITCHES]);

// Kept on the global object so the state survives module reloads in the dev server.
const g = globalThis as unknown as { __kdSwitches?: Set<Switch> };

function status(): Set<Switch> {
  if (!g.__kdSwitches) {
    g.__kdSwitches = new Set(
      (process.env.KD_SWITCHES ?? '')
        .split(',')
        .map((s) => s.trim().toUpperCase())
        .filter((s): s is Switch => VALID.has(s)),
    );
  }
  return g.__kdSwitches;
}

export function isOn(a: Switch): boolean {
  return status().has(a);
}

export function enabledSwitches(): Switch[] {
  return [...status()].sort();
}

export function setSwitches(changes: Record<string, boolean>): Switch[] {
  const d = status();
  for (const [k, v] of Object.entries(changes)) {
    const a = k.toUpperCase();
    if (!VALID.has(a)) throw new Error(`Unknown switch: ${k}`);
    if (v) d.add(a as Switch);
    else d.delete(a as Switch);
  }
  return enabledSwitches();
}

export function wait(ms: number): Promise<void> {
  return new Promise((r) => setTimeout(r, ms));
}
