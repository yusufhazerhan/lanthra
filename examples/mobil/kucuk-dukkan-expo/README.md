# Küçük Dükkân (Expo)

The example shop as a phone app (Expo Router), for testing `@lanthra/react-native`. It calls the
API of `../../kucuk-dukkan-next`, so one tap on the phone, the server request it causes and the
database call share one trace in Lanthra.

It is its own install, outside the repository's npm workspace: React Native needs its own exact
React version, and `metro.config.js` makes sure the linked package uses this app's copy.

```
npm install
npm run web                        # http://localhost:8081 in a browser
npx expo start                     # phone or emulator, see below
```

Start the Next.js example (port 3000, with `npm run db:start` there first) and Lanthra
(`npx lanthra dev`, or `go run ./cmd/lanthra` in `server/` with `LANTHRA_PROJECT=kucuk-dukkan`).

| Variable | Default | What it is |
| --- | --- | --- |
| `EXPO_PUBLIC_API` | `http://localhost:3000` | The Next.js example's address |
| `EXPO_PUBLIC_LANTHRA_ENDPOINT` | `http://localhost:4400` | Lanthra; on the Android emulator `http://10.0.2.2:4400` |
| `EXPO_PUBLIC_KD_ANAHTARLAR` | empty | Phone-side bug switches, e.g. `M1,M2` |

| Switch | What breaks |
| --- | --- |
| M1 | The product screen reads the price from a field that does not exist (TypeError on render) |
| M2 | "Sepete ekle" calls the wrong port; the request fails and the rejected promise is not caught |
| H1 (server) | Turn on in the Next.js example: opening a product without a description fails on the server |

"Sepete ekle" answers 401 here (the cart needs a signed-in website session): that is expected and
still shows the tap and its request as one flow.

`lanthra init` was run on this app to set it up (it wrapped `app/_layout.tsx`); the repository
then links the package from `packages/js/react-native` instead of the packed copy init installs.
