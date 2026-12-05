// What a touch landed on, read from React's tree: the nearest pressable element and its name.
// The name is an explicit `lanthra` prop, an accessibility label, or the text inside it; never
// a text field's value. React's internals are not a public API, so every step is guarded and a
// touch we cannot name is "dokunuş".

type Fiber = {
  memoizedProps?: Record<string, unknown> | null;
  return?: Fiber | null;
  child?: Fiber | null;
  sibling?: Fiber | null;
  elementType?: unknown;
};

function nameOfType(t: unknown): string {
  if (typeof t === 'string') return t;
  if (t && typeof t === 'object' && 'displayName' in t)
    return String((t as { displayName?: string }).displayName ?? '');
  if (typeof t === 'function')
    return (t as { displayName?: string; name?: string }).displayName || t.name || '';
  return '';
}

function isTextInput(f: Fiber): boolean {
  const n = nameOfType(f.elementType);
  const p = f.memoizedProps ?? {};
  return /TextInput/.test(n) || 'onChangeText' in p;
}

function pressable(p: Record<string, unknown>): boolean {
  return (
    typeof p.onPress === 'function' ||
    typeof p.onLongPress === 'function' ||
    p.accessibilityRole === 'button' ||
    p.role === 'button' ||
    p.accessibilityRole === 'link'
  );
}

// textOf collects the strings shown inside f (Text children), skipping text fields. A <Text>
// and the host element it renders hold the same children, so a repeat of the strings just
// collected is skipped.
function textOf(f: Fiber | null | undefined, out: string[], depth = 0): void {
  if (!f || depth > 12 || out.join(' ').length > 80) return;
  if (isTextInput(f)) return;
  const c = f.memoizedProps?.children;
  const own: string[] = [];
  if (typeof c === 'string' || typeof c === 'number') own.push(String(c));
  else if (Array.isArray(c))
    for (const x of c) if (typeof x === 'string' || typeof x === 'number') own.push(String(x));
  if (own.length && out.slice(-own.length).join('\u0000') !== own.join('\u0000')) out.push(...own);
  textOf(f.child, out, depth + 1);
  if (depth > 0) textOf(f.sibling, out, depth); // siblings of children, not of the pressable itself
}

/** label and target of the pressable element under a touch, or null when it is not one. */
export function describeTouch(event: unknown): { label: string; target: string } | null {
  try {
    const e = event as { _targetInst?: Fiber; nativeEvent?: unknown };
    let f: Fiber | null | undefined = e._targetInst;
    for (let i = 0; f && i < 30; i++, f = f.return) {
      const p = f.memoizedProps;
      if (!p) continue;
      if (isTextInput(f)) return { label: 'TextInput', target: 'touch:TextInput' };
      const explicit = p.lanthra ?? p.accessibilityLabel ?? p['aria-label'];
      if (typeof p.lanthra === 'string' || pressable(p)) {
        let label = typeof explicit === 'string' ? explicit : '';
        if (!label) {
          const words: string[] = [];
          textOf(f.child, words);
          label = words.join(' ');
        }
        if (!label && typeof p.testID === 'string') label = p.testID;
        const type = nameOfType(f.elementType) || 'View';
        return { label: label.replace(/\s+/g, ' ').trim().slice(0, 80), target: `touch:${type}` };
      }
    }
  } catch {
    /* React internals changed: an unnamed touch */
  }
  return null;
}
