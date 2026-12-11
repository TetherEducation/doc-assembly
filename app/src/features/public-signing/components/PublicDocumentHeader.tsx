import type { CSSProperties, ReactNode } from 'react'
import { useEditor, EditorContent, type JSONContent } from '@tiptap/react'
import StarterKit from '@tiptap/starter-kit'
import { TextStyle, FontFamily, FontSize } from '@tiptap/extension-text-style'
import { Color } from '@tiptap/extension-color'
import TextAlign from '@tiptap/extension-text-align'
import { cn } from '@/lib/utils'
import { hasMeaningfulHeaderContent } from '@/features/editor/utils/document-header'
import { DocumentLinkExtension } from '@/features/editor/extensions/Link'
import type { PreSigningHeader } from '../types'

/** Height of the PDF header image slot (px); larger images are scaled down to fit. */
export const HEADER_IMAGE_MAX_HEIGHT_PX = 96

interface PublicDocumentHeaderProps {
  header: PreSigningHeader
}

/**
 * Read-only letterhead shown above the pre-signing document content.
 * Mirrors the PDF header layout: image left/right of the text, or a centered image.
 */
export function PublicDocumentHeader({ header }: PublicDocumentHeaderProps) {
  const imageUrl = header.imageUrl?.trim() ?? ''
  const hasImage = imageUrl.length > 0
  const hasText = hasMeaningfulHeaderContent(header.content as JSONContent | undefined)
  const layout = header.layout ?? 'image-left'

  if (!hasImage && !hasText) {
    return null
  }

  const image = hasImage ? (
    <HeaderImage
      src={imageUrl}
      alt={header.imageAlt ?? ''}
      width={header.imageWidth}
      height={header.imageHeight}
    />
  ) : null
  const text = hasText ? (
    <HeaderText content={header.content as JSONContent} />
  ) : null

  if (layout === 'image-center') {
    // The PDF renders only the image when a centered image exists.
    return (
      <HeaderSurface layout={layout}>
        <div className="flex w-full justify-center">{image ?? text}</div>
      </HeaderSurface>
    )
  }

  const imageRight = layout === 'image-right'
  return (
    <HeaderSurface layout={layout}>
      <div
        className={cn(
          'flex w-full min-w-0 items-center gap-4',
          imageRight && 'flex-row-reverse',
        )}
      >
        {image && <div className="shrink-0 max-w-[50%]">{image}</div>}
        {text && <div className="min-w-0 flex-1">{text}</div>}
      </div>
    </HeaderSurface>
  )
}

function HeaderSurface({
  layout,
  children,
}: {
  layout: string
  children: ReactNode
}) {
  return (
    <header
      data-testid="public-document-header"
      data-layout={layout}
      className="mb-6 border-b border-border pb-4"
    >
      {children}
    </header>
  )
}

function HeaderImage({
  src,
  alt,
  width,
  height,
}: {
  src: string
  alt: string
  width?: number
  height?: number
}) {
  const heightPx = Math.min(
    height && height > 0 ? height : HEADER_IMAGE_MAX_HEIGHT_PX,
    HEADER_IMAGE_MAX_HEIGHT_PX,
  )
  const style: CSSProperties = {
    height: `${heightPx}px`,
    width: width && width > 0 ? `${width}px` : 'auto',
    maxWidth: '100%',
  }
  return (
    <img
      src={src}
      alt={alt}
      style={style}
      className="block object-contain"
      draggable={false}
    />
  )
}

function HeaderText({ content }: { content: JSONContent }) {
  const editor = useEditor({
    immediatelyRender: false,
    editable: false,
    content,
    extensions: [
      StarterKit.configure({ heading: { levels: [1, 2, 3] }, link: false }),
      DocumentLinkExtension.configure({ mode: 'view' }),
      TextStyle,
      Color,
      FontFamily.configure({ types: ['textStyle'] }),
      FontSize.configure({ types: ['textStyle'] }),
      TextAlign.configure({ types: ['heading', 'paragraph'] }),
    ],
    editorProps: {
      attributes: {
        class:
          'prose prose-sm dark:prose-invert max-w-none focus:outline-none [&_p]:my-0',
      },
    },
  })

  if (!editor) {
    return null
  }
  return <EditorContent editor={editor} />
}
