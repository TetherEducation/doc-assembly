import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { PDFPreview, PREVIEW_GRACE_MS } from './PDFPreview'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string) => key,
  }),
}))

// What the mocked pdf.js does when the page asks for the document.
type PdfBehaviour = 'loads' | 'fails' | 'throws' | 'never'
let pdfBehaviour: PdfBehaviour = 'loads'

vi.mock('react-pdf', () => ({
  pdfjs: { GlobalWorkerOptions: { workerSrc: '' } },
  Document: ({
    children,
    onLoadSuccess,
    onLoadError,
  }: {
    children: React.ReactNode
    onLoadSuccess: (result: { numPages: number }) => void
    onLoadError: (error: Error) => void
  }) => {
    if (pdfBehaviour === 'throws') {
      // What pdf.js 5's modern build did on iOS 16-17 and Chrome < 126.
      throw new TypeError('URL.parse is not a function')
    }
    if (pdfBehaviour === 'loads') setTimeout(() => onLoadSuccess({ numPages: 2 }), 0)
    if (pdfBehaviour === 'fails') setTimeout(() => onLoadError(new Error('Failed to fetch')), 0)
    return <div data-testid="pdf-document">{children}</div>
  },
  Page: ({ pageNumber }: { pageNumber: number }) => (
    <div data-testid="pdf-page">page {pageNumber}</div>
  ),
}))

vi.mock('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url', () => ({
  default: '/pdf.worker.min.mjs',
}))

function mockViewport(compact: boolean) {
  vi.spyOn(window, 'matchMedia').mockImplementation(
    (query: string) =>
      ({
        matches: compact,
        media: query,
        onchange: null,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
        addListener: vi.fn(),
        removeListener: vi.fn(),
        dispatchEvent: vi.fn(),
      }) as unknown as MediaQueryList,
  )
}

function renderPreview(onProceed = vi.fn()) {
  render(
    <PDFPreview
      token="sign-token"
      documentTitle="Comprobante"
      recipientName="Apoderado"
      onProceed={onProceed}
      isLoading={false}
    />,
  )
  return onProceed
}

const proceedButton = () =>
  screen.getByRole('button', { name: 'publicSigning.preview.proceedToSigning' })

describe('PDFPreview', () => {
  beforeEach(() => {
    pdfBehaviour = 'loads'
    mockViewport(false)
    vi.spyOn(console, 'error').mockImplementation(() => {})
  })

  afterEach(() => {
    cleanup()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('enables signing once the preview has loaded', async () => {
    renderPreview()

    expect(proceedButton().hasAttribute('disabled')).toBe(true)
    await waitFor(() => expect(proceedButton().hasAttribute('disabled')).toBe(false))
    expect(screen.getByTestId('pdf-page')).toBeTruthy()
  })

  it('keeps signing available when the preview fails, with a link to the PDF', async () => {
    pdfBehaviour = 'fails'
    const user = userEvent.setup()
    const onProceed = renderPreview()

    await waitFor(() => expect(screen.getByTestId('pdf-preview-fallback')).toBeTruthy())
    const link = screen.getByRole('link', { name: 'publicSigning.preview.openPdf' })
    expect(link.getAttribute('href')).toBe('/public/sign/sign-token/pdf')
    expect(link.getAttribute('target')).toBe('_blank')

    expect(proceedButton().hasAttribute('disabled')).toBe(false)
    await user.click(proceedButton())
    expect(onProceed).toHaveBeenCalledTimes(1)
  })

  it('survives pdf.js throwing while rendering (old browsers) and keeps signing available', async () => {
    pdfBehaviour = 'throws'
    renderPreview()

    await waitFor(() => expect(screen.getByTestId('pdf-preview-fallback')).toBeTruthy())
    expect(proceedButton().hasAttribute('disabled')).toBe(false)
  })

  it('stops waiting on a preview that never arrives', () => {
    vi.useFakeTimers()
    pdfBehaviour = 'never'
    renderPreview()

    expect(proceedButton().hasAttribute('disabled')).toBe(true)
    act(() => {
      vi.advanceTimersByTime(PREVIEW_GRACE_MS - 1)
    })
    expect(proceedButton().hasAttribute('disabled')).toBe(true)
    act(() => {
      vi.advanceTimersByTime(1)
    })
    expect(proceedButton().hasAttribute('disabled')).toBe(false)
  })

  it('docks the toolbar at the bottom on a small screen', () => {
    mockViewport(true)
    renderPreview()

    const toolbar = screen.getByTestId('preview-floating-toolbar')
    expect(toolbar.getAttribute('data-layout')).toBe('docked')
    expect(toolbar.getAttribute('style')).toBeNull()
    expect(screen.queryByLabelText('publicSigning.guidance.dragHandle')).toBeNull()
  })

  it('keeps the floating, draggable toolbar on a large screen', () => {
    renderPreview()

    const toolbar = screen.getByTestId('preview-floating-toolbar')
    expect(toolbar.getAttribute('data-layout')).toBe('floating')
    expect(toolbar.getAttribute('style')).toContain('right: 58px')
  })
})
