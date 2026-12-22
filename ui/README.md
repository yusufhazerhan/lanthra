# Lanthra panel

The web screens of Lanthra: SvelteKit 3 and Svelte 5, built to static files and embedded in the
server binary.

From the repository root:

```
npm run build:ui                          # builds the panel into the server; then build the server
npm run check:ui                          # type check
npm run dev --workspace lanthra-ui        # http://localhost:5173, uses the API of a Lanthra on 4400
```

To try a build without rebuilding the server, point any Lanthra server at it:
`LANTHRA_UI_DIR=<path to ui/build>`.

Every visible text has an English and a Turkish entry in `src/lib/i18n.svelte.ts`. Colours, spacing
and type come only from the tokens in `src/lib/tokens.css`.
