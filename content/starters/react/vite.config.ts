import { fileURLToPath, URL } from 'node:url';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';
import { viteSingleFile } from 'vite-plugin-singlefile';

// πDesigner previews this app live from the dev server. `vite build` writes one
// self-contained dist/index.html, which renders, saved versions and exports
// open straight from disk. Import images, video and fonts from src/ so they are
// inlined; files in public/ are not.
export default defineConfig({
  base: './',
  plugins: [react(), tailwindcss(), viteSingleFile()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  build: { assetsInlineLimit: () => true, chunkSizeWarningLimit: 100_000 },
});
