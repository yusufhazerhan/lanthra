# @lanthra/browser

The browser part of Lanthra: clicks, screens, requests and errors, linked to your server's traces
with W3C `traceparent`. Next.js apps get it through `@lanthra/next/client`; elsewhere:

```js
import { lanthra } from '@lanthra/browser';
lanthra.init({ project: 'my-app', endpoint: 'http://localhost:4400' });
```

Never reads form values, cookies, `localStorage` or what your app keeps in `sessionStorage`. It stores one
value of its own there, `lanthra.session`: a random id that groups what happens in one tab.
[Privacy policy](https://github.com/yusufhazerhan/lanthra/blob/main/PRIVACY.md).

License: Apache-2.0
