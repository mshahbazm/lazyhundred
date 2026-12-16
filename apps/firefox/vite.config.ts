import { fileURLToPath } from 'node:url'
import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { crx } from '@crxjs/vite-plugin'
import { contentScript, panelPage } from '../../packages/extension/manifest'
import manifest from './manifest.config'

const root = fileURLToPath(new URL('../../packages/extension/', import.meta.url))

const envDir = fileURLToPath(new URL('../..', import.meta.url))

export default defineConfig(({ mode }) => {
  // CRXJS runs a second, standalone build for the page script. It inherits
  // define, but not envDir. Give it the same dashboard origin as the panel.
  const env = loadEnv(mode, envDir)
  return {
    root,
    envDir,
    // Use the promise-based WebExtension API in every Firefox context.
    define: {
      chrome: 'browser',
      'import.meta.env.FIREFOX': true,
      'import.meta.env.VITE_API_URL': JSON.stringify(env.VITE_API_URL ?? ''),
      'import.meta.env.VITE_APP_URL': JSON.stringify(env.VITE_APP_URL ?? ''),
    },
    plugins: [
      react(), tailwindcss(),
      crx({ browser: 'firefox', manifest, contentScripts: { standaloneFiles: [contentScript] } }),
    ],
    build: {
      target: 'es2022',
      emptyOutDir: true,
      outDir: fileURLToPath(new URL(mode === 'production' ? 'dist-prod' : 'dist', import.meta.url)),
      rollupOptions: {
        // CRXJS doesn't discover sidebar_action automatically.
        input: [root + panelPage],
        // Our CV renderer draws text and images directly. Omit jsPDF's
        // optional HTML/SVG converters and their browser polyfills.
        external: ['canvg', 'html2canvas', 'dompurify'],
      },
    },
  }
})
