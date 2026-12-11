import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, render, screen, fireEvent } from '@testing-library/react'
import { Editor, type JSONContent } from '@tiptap/react'
import StarterKit from '@tiptap/starter-kit'
import { TooltipProvider } from '@/components/ui/tooltip'
import { DocumentLinkExtension } from '../extensions/Link'
import { useInjectablesStore } from '../stores/injectables-store'
import { LinkPopover } from './LinkPopover'

vi.mock('react-i18next', () => ({
  initReactI18next: {
    type: '3rdParty',
    init: () => {},
  },
  useTranslation: () => ({
    t: (key: string) => key,
  }),
}))

const editors: Editor[] = []

function createEditor(content: JSONContent) {
  const editor = new Editor({
    extensions: [StarterKit.configure({ link: false }), DocumentLinkExtension],
    content,
  })
  editors.push(editor)
  return editor
}

function renderPopover(editor: Editor) {
  render(
    <TooltipProvider>
      <LinkPopover editor={editor} />
    </TooltipProvider>
  )
  fireEvent.click(screen.getByRole('button', { name: 'editor.toolbar.link' }))
}

function linkHrefs(editor: Editor): unknown[] {
  const hrefs: unknown[] = []
  editor.state.doc.descendants((node) => {
    node.marks
      .filter((mark) => mark.type.name === 'link')
      .forEach((mark) => hrefs.push(mark.attrs.href))
  })
  return hrefs
}

describe('LinkPopover', () => {
  beforeEach(() => {
    useInjectablesStore.getState().setVariables([
      {
        id: 'var-rbd',
        variableId: 'rbd',
        label: 'RBD',
        type: 'TEXT',
        sourceType: 'EXTERNAL',
      },
    ])
  })

  afterEach(() => {
    editors.splice(0).forEach((editor) => editor.destroy())
    useInjectablesStore.getState().setVariables([])
  })

  it('inserts a variable token into the address and links the selection', async () => {
    const editor = createEditor({
      type: 'doc',
      content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Ficha' }] }],
    })
    editor.commands.selectAll()
    renderPopover(editor)

    const input = screen.getByLabelText('editor.link.url') as HTMLInputElement
    fireEvent.change(input, {
      target: { value: 'https://admision.mineduc.cl/vitrina-vue/establecimiento/' },
    })

    fireEvent.click(screen.getByRole('button', { name: /editor\.link\.insertVariable/ }))
    fireEvent.click(await screen.findByText('RBD'))

    const updatedInput = (await screen.findByLabelText('editor.link.url')) as HTMLInputElement
    expect(updatedInput.value).toBe(
      'https://admision.mineduc.cl/vitrina-vue/establecimiento/{{rbd}}'
    )
    expect(screen.getByTestId('link-href-preview').textContent).toContain('RBD')

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'editor.link.apply' }))
    })

    expect(linkHrefs(editor)).toEqual([
      'https://admision.mineduc.cl/vitrina-vue/establecimiento/{{rbd}}',
    ])
  })

  it('blocks addresses that can never become a link', () => {
    const editor = createEditor({
      type: 'doc',
      content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Ficha' }] }],
    })
    editor.commands.selectAll()
    renderPopover(editor)

    fireEvent.change(screen.getByLabelText('editor.link.url'), {
      target: { value: 'javascript:alert(1)' },
    })

    expect(screen.getByText('editor.link.invalid')).toBeTruthy()
    expect(
      (screen.getByRole('button', { name: 'editor.link.apply' }) as HTMLButtonElement).disabled
    ).toBe(true)
  })

  it('inserts linked text when nothing is selected', async () => {
    const editor = createEditor({ type: 'doc', content: [{ type: 'paragraph' }] })
    renderPopover(editor)

    fireEvent.change(screen.getByLabelText('editor.link.url'), {
      target: { value: '{{portal}}' },
    })
    fireEvent.change(screen.getByLabelText('editor.link.text'), {
      target: { value: 'Portal' },
    })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'editor.link.apply' }))
    })

    expect(editor.getText()).toBe('Portal')
    expect(linkHrefs(editor)).toEqual(['{{portal}}'])
  })

  it('removes an existing link', async () => {
    const editor = createEditor({
      type: 'doc',
      content: [
        {
          type: 'paragraph',
          content: [
            { type: 'text', text: 'Ficha', marks: [{ type: 'link', attrs: { href: 'https://x.cl' } }] },
          ],
        },
      ],
    })
    editor.commands.setTextSelection(2)
    renderPopover(editor)

    expect((screen.getByLabelText('editor.link.url') as HTMLInputElement).value).toBe(
      'https://x.cl'
    )
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /editor\.link\.remove/ }))
    })

    expect(linkHrefs(editor)).toEqual([])
  })
})
