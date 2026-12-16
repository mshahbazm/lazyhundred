import { defineConfig } from 'astro/config'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  site: 'https://lazyhundred.com',
  vite: { plugins: [tailwindcss()] },
  // /privacy.html, not /privacy/index.html: pages answer at /privacy itself
  // (Caddy tries {path}.html), with no redirect to a trailing slash.
  build: { format: 'file' },
  server: { port: 4321 },
})
