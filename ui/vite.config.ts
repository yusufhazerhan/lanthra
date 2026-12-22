import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [
    sveltekit({
      // Single-page app: the Go server serves index.html for every screen path.
      adapter: adapter({ pages: 'build', assets: 'build', fallback: 'index.html', strict: false }),
      alias: { $lib: 'src/lib' },
    }),
  ],
  server: {
    // During UI development the API comes from a running Lanthra server.
    proxy: {
      '/api': 'http://127.0.0.1:4400',
      '/readyz': 'http://127.0.0.1:4400',
      '/mcp': 'http://127.0.0.1:4400',
    },
  },
});
