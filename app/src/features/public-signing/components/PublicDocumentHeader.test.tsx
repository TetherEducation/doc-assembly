import { render, screen, cleanup, waitFor } from '@testing-library/react'
import { describe, it, expect, afterEach } from 'vitest'
import { PublicDocumentHeader, HEADER_IMAGE_MAX_HEIGHT_PX } from './PublicDocumentHeader'

const headerText = {
  type: 'doc',
  content: [
    {
      type: 'paragraph',
      content: [{ type: 'text', text: 'Colegio Del Pino' }],
    },
  ],
}

describe('PublicDocumentHeader', () => {
  afterEach(() => {
    cleanup()
  })

  it('renders the logo and resolved text for image-left', async () => {
    render(
      <PublicDocumentHeader
        header={{
          layout: 'image-left',
          imageUrl: 'https://cdn.example.com/logo.png',
          imageAlt: 'Logo del colegio',
          imageWidth: 140,
          imageHeight: 64,
          content: headerText,
        }}
      />,
    )

    const header = screen.getByTestId('public-document-header')
    expect(header.getAttribute('data-layout')).toBe('image-left')

    const image = screen.getByRole('img', { name: 'Logo del colegio' })
    expect(image.getAttribute('src')).toBe('https://cdn.example.com/logo.png')
    expect(image.className).toContain('object-contain')
    expect(image.style.height).toBe('64px')
    expect(image.style.width).toBe('140px')
    expect(image.style.maxWidth).toBe('100%')

    await waitFor(() => {
      expect(header.textContent).toContain('Colegio Del Pino')
    })
    expect(header.firstElementChild?.className).not.toContain('flex-row-reverse')
  })

  it('places the image on the right for image-right', () => {
    render(
      <PublicDocumentHeader
        header={{
          layout: 'image-right',
          imageUrl: 'data:image/png;base64,AAAA',
          content: headerText,
        }}
      />,
    )

    const header = screen.getByTestId('public-document-header')
    expect(header.firstElementChild?.className).toContain('flex-row-reverse')
  })

  it('caps the image height at the PDF header slot', () => {
    render(
      <PublicDocumentHeader
        header={{
          layout: 'image-center',
          imageUrl: 'https://cdn.example.com/logo.png',
          imageHeight: 400,
        }}
      />,
    )

    const image = screen.getByTestId('public-document-header').querySelector('img')!
    expect(image.style.height).toBe(`${HEADER_IMAGE_MAX_HEIGHT_PX}px`)
    expect(image.style.width).toBe('auto')
  })

  it('renders only the image for image-center, like the PDF', () => {
    render(
      <PublicDocumentHeader
        header={{
          layout: 'image-center',
          imageUrl: 'https://cdn.example.com/logo.png',
          content: headerText,
        }}
      />,
    )

    expect(screen.getByTestId('public-document-header').querySelector('img')).not.toBeNull()
    expect(screen.getByTestId('public-document-header').textContent).not.toContain(
      'Colegio Del Pino',
    )
  })

  it('renders text alone when there is no image', async () => {
    render(<PublicDocumentHeader header={{ layout: 'image-left', content: headerText }} />)

    expect(screen.getByTestId('public-document-header').querySelector('img')).toBeNull()
    await waitFor(() => {
      expect(screen.getByTestId('public-document-header').textContent).toContain(
        'Colegio Del Pino',
      )
    })
  })

  it('renders nothing when the header has neither image nor text', () => {
    const { container } = render(
      <PublicDocumentHeader
        header={{ layout: 'image-left', content: { type: 'doc', content: [] } }}
      />,
    )

    expect(container.innerHTML).toBe('')
  })
})
