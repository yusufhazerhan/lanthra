# @lanthra/next

Lanthra for Next.js: records requests, database calls (Supabase shows up as data steps), clicks,
screens and errors, and sends them to your local Lanthra server.

`npx lanthra init` sets this up for you. By hand:

```ts
// instrumentation.ts
import { registerLanthra } from '@lanthra/next';
export async function register() {
  await registerLanthra({ project: 'my-app' });
}
```

```tsx
// app/layout.tsx, inside <body>
import { LanthraBrowser } from '@lanthra/next/client';
<LanthraBrowser project="my-app" />
```

Production: set `LANTHRA_ENDPOINT`, `LANTHRA_KEY`, `NEXT_PUBLIC_LANTHRA_ENDPOINT`,
`NEXT_PUBLIC_LANTHRA_KEY` (see the deployment guide). License: Apache-2.0
