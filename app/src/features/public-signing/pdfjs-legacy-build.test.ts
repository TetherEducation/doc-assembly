import { describe, expect, it } from 'vitest'
import viteConfig from '../../../vite.config.ts?raw'

/**
 * pdf.js's modern build throws (URL.parse is not a function) before fetching
 * anything on iOS 16-17, Chrome < 126 and Samsung Internet < 28. In 2026-12 that
 * took the whole signing page down for families on those phones. The app must
 * keep using the legacy build: the library through the Vite alias, and every
 * worker import by name (the library and its worker must be the same build).
 */
const sources = import.meta.glob('/src/**/*.{ts,tsx}', {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>

describe('pdf.js stays on the legacy build', () => {
  it('aliases pdfjs-dist (also imported by react-pdf) to the legacy build', () => {
    expect(viteConfig).toContain(
      "{ find: /^pdfjs-dist$/, replacement: 'pdfjs-dist/legacy/build/pdf.mjs' }",
    )
  })

  it('never imports the modern build or its worker', () => {
    const offenders = Object.entries(sources)
      .filter(([file]) => !file.endsWith('pdfjs-legacy-build.test.ts'))
      .filter(([, text]) => /['"]pdfjs-dist\/(build|web)\//.test(text))
      .map(([file]) => file)

    expect(offenders).toEqual([])
  })
})
