import inertia from '@inertiajs/vite'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import laravel from 'laravel-vite-plugin'
import { fileURLToPath } from 'node:url'
import { defineConfig, lazyPlugins } from 'vite-plus'

// The CV templates and the CV editor are the workspace packages packages/cv
// and packages/cv-editor, shared with the extension; this app reaches them,
// and the profile types they use (packages/shared), by path. Their libraries
// (jsPDF, pdf.js, React, lucide) are this app's own dependencies, resolved
// from here (dedupe), so the editor runs on this app's one React.
const packages = fileURLToPath(new URL('../../packages', import.meta.url))

export default defineConfig({
  lint: {
    ignorePatterns: ['public/**', 'bootstrap/ssr/**', 'storage/**'],
    options: { denyWarnings: true, typeAware: true, typeCheck: true },
  },
  fmt: {
    printWidth: 120,
    tabWidth: 2,
    semi: false,
    singleQuote: true,
    ignorePatterns: ['**/*.md', '**/*.json', 'resources/views/**'],
  },
  plugins: lazyPlugins(() => [
    laravel({
      input: ['resources/css/app.css', 'resources/js/app.tsx'],
      refresh: false,
      detectTls: false,
    }),
    inertia(),
    react(),
    tailwindcss(),
  ]),
  resolve: {
    alias: [
      { find: /^@lazyhundred\/cv-editor$/, replacement: `${packages}/cv-editor/src/index.ts` },
      { find: /^@lazyhundred\/cv$/, replacement: `${packages}/cv/src/index.ts` },
      { find: /^@lazyhundred\/cv\/(catalogue|preview)$/, replacement: `${packages}/cv/src/$1.ts` },
      { find: /^@lazyhundred\/shared\/profile$/, replacement: `${packages}/shared/src/profile.ts` },
    ],
    dedupe: ['jspdf', 'pdfjs-dist', 'react', 'react-dom', 'lucide-react'],
  },
  server: {
    host: 'localhost',
    watch: { ignored: ['**/storage/**'] },
  },
})
