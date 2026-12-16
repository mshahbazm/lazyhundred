import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite-plus'

// A resource has no surrounding website or asset server. Keep JS and styles
// inside the document so every host can use the same restrictive CSP.
export default defineConfig({
  publicDir: false,
  plugins: [
    react(),
    tailwindcss(),
    {
      name: 'mcp-document',
      enforce: 'post',
      generateBundle(_, bundle) {
        let css = ''
        let js = ''
        for (const [name, file] of Object.entries(bundle)) {
          if (file.type === 'chunk' && file.isEntry) js = file.code
          else if (file.type === 'asset' && name.endsWith('.css')) css += file.source
          else this.error(`Unexpected external MCP asset: ${name}`)
          delete bundle[name]
        }
        if (!css || !js) this.error('Missing MCP script or styles')
        this.emitFile({
          type: 'asset',
          fileName: 'app.html',
          source: `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>LazyHundred</title><style>${css}</style></head><body><div id="root"></div><script>${js.replace(/<\/script/gi, '<\\/script')}</script></body></html>`,
        })
      },
    },
  ],
  build: {
    outDir: 'public/build/mcp',
    lib: { entry: 'resources/js/mcp/main.tsx', name: 'LazyHundred', formats: ['iife'] },
    minify: true,
  },
  define: { 'process.env.NODE_ENV': '"production"' },
})
