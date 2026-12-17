import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import path from 'path'

export default defineConfig(() => {
  const appName = process.env.VITE_APP_NAME || 'Doc-Assembly'
  const basePath = process.env.VITE_BASE_PATH || ''
  const normalizedBase = basePath ? `${basePath}/` : '/'
  const proxyPrefix = basePath || ''

  return {
    base: normalizedBase,
    plugins: [
      tanstackRouter({ target: 'react', autoCodeSplitting: true }),
      react(),
      tailwindcss(),
      {
        name: 'app-name-html',
        transformIndexHtml(html: string) {
          return html
            .replace(/<title>[^<]*<\/title>/, `<title>${appName}</title>`)
            .replace(
              /(<meta name="description" content=")[^"]*/,
              `$1${appName} - Document Assembly Platform`
            )
        },
      },
    ],
    resolve: {
      alias: [
        { find: '@', replacement: path.resolve(__dirname, './src') },
        // pdf.js's modern build calls URL.parse, Uint8Array.toHex and other recent
        // APIs without a fallback, so it throws before fetching anything on
        // Chrome < 126, Safari < 18 and Samsung Internet < 28: families with those
        // phones could not get past the document preview (2026-12). The legacy
        // build of the same version ships the polyfills. This sends the library
        // (also imported by react-pdf) there; every worker import names
        // pdfjs-dist/legacy/build/pdf.worker.min.mjs, because the library and
        // its worker must come from the same build.
        { find: /^pdfjs-dist$/, replacement: 'pdfjs-dist/legacy/build/pdf.mjs' },
      ],
    },
    optimizeDeps: {
      include: [
        '@tiptap/extension-table',
        '@tiptap/extension-table-row',
        '@tiptap/extension-table-header',
        '@tiptap/extension-table-cell',
      ],
    },
    define: {
      __APP_NAME__: JSON.stringify(appName),
      __BUILD_TIMESTAMP__: JSON.stringify(new Date().toISOString()),
    },
    server: {
      port: 3000,
      host: true,
      allowedHosts: true,
      proxy: {
        [`${proxyPrefix}/api`]: {
          target: 'http://localhost:8080',
          changeOrigin: true,
        },
        [`${proxyPrefix}/public/sign`]: {
          target: 'http://localhost:8080',
          changeOrigin: true,
          // Only proxy XHR/fetch requests (not browser navigation)
          bypass(req) {
            if (req.headers.accept?.includes('text/html')) {
              return req.url // Skip proxy, let Vite serve the SPA
            }
          },
        },
        [`${proxyPrefix}/public/doc`]: {
          target: 'http://localhost:8080',
          changeOrigin: true,
          bypass(req) {
            if (req.headers.accept?.includes('text/html')) {
              return req.url
            }
          },
        },
        [`${proxyPrefix}/public/view`]: {
          target: 'http://localhost:8080',
          changeOrigin: true,
          bypass(req) {
            if (req.headers.accept?.includes('text/html')) {
              return req.url
            }
          },
        },
        [`${proxyPrefix}/health`]: {
          target: 'http://localhost:8080',
        },
        [`${proxyPrefix}/ready`]: {
          target: 'http://localhost:8080',
        },
        [`${proxyPrefix}/swagger`]: {
          target: 'http://localhost:8080',
        },
      },
    },
  }
})
