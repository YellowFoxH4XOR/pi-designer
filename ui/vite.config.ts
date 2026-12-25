import { defineConfig } from 'vite';
import preact from '@preact/preset-vite';

export default defineConfig({
  plugins: [preact()],
  // macOS 13's WebKit runs ES2022. An older target makes esbuild rewrite `||=`
  // in xterm.js into code that throws when a CLI queries a terminal mode.
  build: { outDir: 'dist', emptyOutDir: true, target: 'es2022' },
  server: {
    port: 5174,
    proxy: {
      '/api': { target: 'http://127.0.0.1:7457', ws: true },
      '/preview': 'http://127.0.0.1:7457',
    },
  },
});
