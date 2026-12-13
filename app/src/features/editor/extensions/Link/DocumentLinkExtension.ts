import { mergeAttributes } from '@tiptap/core'
import { Link, type LinkOptions } from '@tiptap/extension-link'
import { hasHrefVariables, isNavigableHref } from '../../utils/link-href'

export interface DocumentLinkOptions extends LinkOptions {
  /**
   * `edit`: template authoring. Links keep their link styling even when the
   * address holds `{{variable}}` tokens, but only plain http(s)/mailto/tel
   * addresses get a real `href`.
   * `view`: rendered document content. A link whose address is not navigable
   * (unresolved tokens, empty, other protocols) renders as plain text.
   */
  mode: 'edit' | 'view'
}

export const DOCUMENT_LINK_CLASS = 'doc-link'

/**
 * The `link` mark used for document content. Same storage format as TipTap's
 * Link (`{ type: 'link', attrs: { href } }`); `href` may contain variable
 * tokens that the renderer resolves.
 */
export const DocumentLinkExtension = Link.extend<DocumentLinkOptions>({
  addOptions() {
    return {
      ...this.parent!(),
      mode: 'edit' as const,
      openOnClick: false,
      HTMLAttributes: {
        target: '_blank',
        rel: 'noopener noreferrer nofollow',
        class: null,
      },
    }
  },

  addAttributes() {
    const parentAttributes = this.parent?.() ?? {}
    return {
      ...parentAttributes,
      href: {
        default: null,
        // Tokenized links copied from the editor carry their address in data-href.
        parseHTML: (element: HTMLElement) =>
          element.getAttribute('href') ?? element.getAttribute('data-href'),
      },
    }
  },

  parseHTML() {
    return [{ tag: 'a[href]' }, { tag: 'a[data-href]' }]
  },

  renderHTML({ HTMLAttributes }) {
    const { href, ...rest } = HTMLAttributes as Record<string, unknown> & {
      href?: string | null
    }
    const navigable = isNavigableHref(href)

    if (this.options.mode === 'view') {
      if (!navigable) return ['span', {}, 0]
      return [
        'a',
        mergeAttributes(this.options.HTMLAttributes, rest, {
          href: href!.trim(),
          class: DOCUMENT_LINK_CLASS,
        }),
        0,
      ]
    }

    return [
      'a',
      mergeAttributes(this.options.HTMLAttributes, rest, {
        href: navigable ? href!.trim() : null,
        'data-href': href ?? null,
        'data-has-variables': hasHrefVariables(href) ? 'true' : null,
        title: href ?? null,
        class: DOCUMENT_LINK_CLASS,
      }),
      0,
    ]
  },
})
