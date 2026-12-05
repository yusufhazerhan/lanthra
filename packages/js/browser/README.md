# @lanthra/browser

The browser part of Lanthra: clicks, screens, requests and errors, linked to your server's traces
with W3C `traceparent`. Next.js apps get it through `@lanthra/next/client`; elsewhere:

```js
import { lanthra } from '@lanthra/browser';
lanthra.init({ project: 'my-app', endpoint: 'http://localhost:4400' });
```

Never reads form values, cookies or storage. License: Apache-2.0
