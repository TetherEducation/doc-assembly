import { afterEach, describe, expect, it } from 'vitest'
import { Editor, type JSONContent } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import { InjectorExtension } from '../Injector'
import { DocumentLinkExtension } from './DocumentLinkExtension'

const RBD_URL = 'https://admision.mineduc.cl/vitrina-vue/establecimiento/{{rbd}}'

function paragraph(...content: JSONContent[]): JSONContent {
  return { type: 'doc', content: [{ type: 'paragraph', content }] }
}

function linkedText(text: string, href: string): JSONContent {
  return { type: 'text', text, marks: [{ type: 'link', attrs: { href } }] }
}

const editors: Editor[] = []

function createEditor(mode: 'edit' | 'view', content: JSONContent) {
  const editor = new Editor({
    extensions: [
      StarterKit.configure({ link: false }),
      DocumentLinkExtension.configure({ mode }),
      InjectorExtension,
    ],
    content,
    editable: mode === 'edit',
  })
  editors.push(editor)
  return editor
}

function firstLinkHref(editor: Editor): unknown {
  const json = editor.getJSON()
  return json.content?.[0]?.content?.[0]?.marks?.find((m) => m.type === 'link')?.attrs?.href
}

describe('DocumentLinkExtension', () => {
  afterEach(() => {
    editors.splice(0).forEach((editor) => editor.destroy())
  })

  it('keeps variable tokens in the stored href', () => {
    const editor = createEditor('edit', paragraph(linkedText('Ficha', RBD_URL)))
    expect(firstLinkHref(editor)).toBe(RBD_URL)
  })

  it('accepts tokenized addresses through setLink', () => {
    const editor = createEditor('edit', paragraph({ type: 'text', text: 'Ficha' }))
    editor.chain().selectAll().setLink({ href: RBD_URL }).run()
    expect(firstLinkHref(editor)).toBe(RBD_URL)
  })

  it('renders tokenized links as non-followable links in the editor', () => {
    const editor = createEditor('edit', paragraph(linkedText('Ficha', RBD_URL)))
    const anchor = editor.view.dom.querySelector('a')!
    expect(anchor).not.toBeNull()
    expect(anchor.hasAttribute('href')).toBe(false)
    expect(anchor.getAttribute('data-href')).toBe(RBD_URL)
    expect(anchor.getAttribute('data-has-variables')).toBe('true')
    expect(anchor.classList.contains('doc-link')).toBe(true)
  })

  it('renders static links with their href in the editor', () => {
    const editor = createEditor('edit', paragraph(linkedText('Mineduc', 'https://mineduc.cl')))
    const anchor = editor.view.dom.querySelector('a')!
    expect(anchor.getAttribute('href')).toBe('https://mineduc.cl')
    expect(anchor.classList.contains('doc-link')).toBe(true)
  })

  it('renders resolved links as clickable links in views', () => {
    const editor = createEditor(
      'view',
      paragraph(linkedText('Ficha', 'https://admision.mineduc.cl/vitrina-vue/establecimiento/123'))
    )
    const anchor = editor.view.dom.querySelector('a')!
    expect(anchor.getAttribute('href')).toBe(
      'https://admision.mineduc.cl/vitrina-vue/establecimiento/123'
    )
    expect(anchor.getAttribute('target')).toBe('_blank')
    expect(anchor.getAttribute('rel')).toContain('noopener')
    expect(anchor.classList.contains('doc-link')).toBe(true)
  })

  it.each([RBD_URL, 'javascript:alert(1)', 'ftp://x.cl', ''])(
    'renders the text without a link in views when the href is %j',
    (href) => {
      const editor = createEditor('view', paragraph(linkedText('Ficha', href)))
      expect(editor.view.dom.querySelector('a')).toBeNull()
      expect(editor.view.dom.textContent).toBe('Ficha')
    }
  )

  it('lets one link span text and an injector chip', () => {
    const editor = createEditor(
      'edit',
      paragraph(
        { type: 'text', text: 'Ficha ' },
        { type: 'injector', attrs: { variableId: 'rbd', label: 'RBD' } }
      )
    )
    editor.chain().selectAll().setLink({ href: RBD_URL }).run()
    const inline = editor.getJSON().content?.[0]?.content ?? []
    expect(inline.map((node) => node.type)).toEqual(['text', 'injector'])
    for (const node of inline) {
      expect(node.marks).toEqual([
        expect.objectContaining({ type: 'link', attrs: expect.objectContaining({ href: RBD_URL }) }),
      ])
    }
  })

  it('parses pasted editor HTML that carries the address in data-href', () => {
    const editor = createEditor('edit', paragraph({ type: 'text', text: 'x' }))
    editor.commands.setContent(`<p><a data-href="${RBD_URL}">Ficha</a></p>`)
    expect(firstLinkHref(editor)).toBe(RBD_URL)
  })
})
