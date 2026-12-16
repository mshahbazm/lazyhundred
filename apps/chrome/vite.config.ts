import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { crx } from '@crxjs/vite-plugin'
import manifest from './manifest.config'

// This app is only the Chrome wrapper. The extension's code lives in
// packages/extension, so Vite's root points there: the manifest's entry paths
// (src/background/index.ts, ...) and public/ (icons) resolve against it.
// Output lands back here, in apps/chrome/dist.
const extensionRoot = fileURLToPath(new URL('../../packages/extension', import.meta.url))
const here = fileURLToPath(new URL('.', import.meta.url))
const repoRoot = fileURLToPath(new URL('../..', import.meta.url))

export default defineConfig(({ mode }) => ({
  root: extensionRoot,
  // .env (VITE_API_URL, dev builds only) stays at the repo root.
  envDir: repoRoot,
  // Tailwind only ever reaches the side panel: styles.css is imported by
  // sidepanel/main.tsx and nothing else. The on-page overlay renders into a
  // closed shadow root with its own injected <style>, so no utility class or
  // preflight rule can leak onto a page we are filling.
  plugins: [react(), tailwindcss(), crx({ manifest })],
  build: {
    target: 'es2022',
    emptyOutDir: true,
    // Dev and prod builds MUST NOT share an output folder. dist/ is what you
    // load unpacked while developing; a production build landing there
    // silently swaps the loaded extension. Sending production elsewhere makes
    // `bun run build` safe to run at any time.
    outDir: `${here}${mode === 'production' ? 'dist-prod' : 'dist'}`,
  },
  server: {
    port: 5199,
    strictPort: true,
    hmr: { port: 5199 },
  },
}))
