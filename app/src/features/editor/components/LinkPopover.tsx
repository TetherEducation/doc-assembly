import { useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import type { Editor } from '@tiptap/react'
import { ArrowLeft, Braces, Link2, Unlink } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'
import { useInjectablesStore } from '../stores/injectables-store'
import type { VariableDragData } from '../types/drag'
import {
  hrefVariableToken,
  isNavigableHrefTemplate,
  splitHrefSegments,
} from '../utils/link-href'
import { InjectablePickerContent } from './InjectablePickerContent'

interface LinkPopoverProps {
  editor: Editor
  disabled?: boolean
}

/**
 * Toolbar control to add, edit or remove a link. The address may contain
 * variables (`{{variableId}}`) that are replaced with each document's value.
 */
export function LinkPopover({ editor, disabled = false }: LinkPopoverProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [href, setHref] = useState('')
  const [text, setText] = useState('')
  const [needsText, setNeedsText] = useState(false)
  const [pickingVariable, setPickingVariable] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)
  const caretRef = useRef<number | null>(null)
  const variables = useInjectablesStore((s) => s.variables)

  const isActive = editor.isActive('link')
  const trimmedHref = href.trim()
  const showInvalid = trimmedHref !== '' && !isNavigableHrefTemplate(trimmedHref)
  const segments = splitHrefSegments(trimmedHref)
  const hasVariables = segments.some((segment) => segment.type === 'variable')

  const handleOpenChange = (next: boolean) => {
    if (next) {
      const linkActive = editor.isActive('link')
      setHref((editor.getAttributes('link').href as string | undefined) ?? '')
      setText('')
      setNeedsText(editor.state.selection.empty && !linkActive)
      setPickingVariable(false)
      caretRef.current = null
    }
    setOpen(next)
  }

  const rememberCaret = () => {
    caretRef.current = inputRef.current?.selectionStart ?? null
  }

  const handleSelectVariable = (data: VariableDragData) => {
    const token = hrefVariableToken(data.variableId)
    const position = Math.min(caretRef.current ?? href.length, href.length)
    const nextHref = href.slice(0, position) + token + href.slice(position)
    const nextCaret = position + token.length
    setHref(nextHref)
    setPickingVariable(false)
    caretRef.current = nextCaret
    requestAnimationFrame(() => {
      inputRef.current?.focus()
      inputRef.current?.setSelectionRange(nextCaret, nextCaret)
    })
  }

  const removeLink = () => {
    editor.chain().focus().extendMarkRange('link').unsetLink().run()
    setOpen(false)
  }

  const applyLink = () => {
    if (!trimmedHref) {
      removeLink()
      return
    }
    if (showInvalid) return

    if (needsText) {
      const label = text.trim() || trimmedHref
      editor
        .chain()
        .focus()
        .insertContent({
          type: 'text',
          text: label,
          marks: [{ type: 'link', attrs: { href: trimmedHref } }],
        })
        .unsetMark('link')
        .run()
    } else {
      editor.chain().focus().extendMarkRange('link').setLink({ href: trimmedHref }).run()
    }
    setOpen(false)
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      event.preventDefault()
      applyLink()
    }
  }

  const variableLabel = (variableId: string) =>
    variables.find((variable) => variable.variableId === variableId)?.label ?? variableId

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <Tooltip>
        <TooltipTrigger asChild>
          <PopoverTrigger asChild>
            <Button
              type="button"
              variant={isActive ? 'secondary' : 'ghost'}
              size="sm"
              className="h-8 w-8 p-0"
              disabled={disabled}
              onMouseDown={(e) => e.preventDefault()}
              aria-label={t('editor.toolbar.link')}
            >
              <Link2 className="h-4 w-4" />
            </Button>
          </PopoverTrigger>
        </TooltipTrigger>
        <TooltipContent side="bottom" className="text-xs">
          {t('editor.toolbar.link')}
        </TooltipContent>
      </Tooltip>

      <PopoverContent
        className="w-[360px] max-w-[calc(100vw-2rem)] p-3"
        align="start"
        sideOffset={8}
        onCloseAutoFocus={(e) => e.preventDefault()}
      >
        {pickingVariable ? (
          <div className="flex flex-col gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 w-fit gap-1 px-2 text-xs"
              onClick={() => setPickingVariable(false)}
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              {t('editor.link.back')}
            </Button>
            <InjectablePickerContent onSelect={handleSelectVariable} className="h-[300px]" />
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            <div className="flex flex-col gap-1.5">
              <label
                htmlFor="editor-link-href"
                className="text-[10px] font-mono uppercase tracking-widest text-muted-foreground"
              >
                {t('editor.link.url')}
              </label>
              <div className="flex items-center gap-2">
                <Input
                  id="editor-link-href"
                  ref={inputRef}
                  value={href}
                  placeholder={t('editor.link.urlPlaceholder')}
                  onChange={(e) => {
                    setHref(e.target.value)
                    caretRef.current = e.target.selectionStart
                  }}
                  onSelect={rememberCaret}
                  onKeyUp={rememberCaret}
                  onClick={rememberCaret}
                  onKeyDown={handleKeyDown}
                  className="h-8 font-mono text-xs"
                  autoComplete="off"
                  spellCheck={false}
                />
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-8 shrink-0 gap-1 px-2 text-xs"
                  onClick={() => {
                    rememberCaret()
                    setPickingVariable(true)
                  }}
                >
                  <Braces className="h-3.5 w-3.5" />
                  {t('editor.link.insertVariable')}
                </Button>
              </div>

              {hasVariables && (
                <div
                  className="flex flex-wrap items-center gap-y-1 rounded-md border border-border bg-muted/40 px-2 py-1.5 font-mono text-xs break-all"
                  data-testid="link-href-preview"
                >
                  {segments.map((segment, index) =>
                    segment.type === 'text' ? (
                      <span key={index}>{segment.value}</span>
                    ) : (
                      <span
                        key={index}
                        className="mx-0.5 rounded border border-border bg-background px-1 font-sans font-medium text-foreground"
                        title={hrefVariableToken(segment.variableId)}
                      >
                        {variableLabel(segment.variableId)}
                      </span>
                    )
                  )}
                </div>
              )}

              <p
                className={cn(
                  'text-xs',
                  showInvalid ? 'text-destructive' : 'text-muted-foreground'
                )}
              >
                {showInvalid ? t('editor.link.invalid') : t('editor.link.variablesHint')}
              </p>
            </div>

            {needsText && (
              <div className="flex flex-col gap-1.5">
                <label
                  htmlFor="editor-link-text"
                  className="text-[10px] font-mono uppercase tracking-widest text-muted-foreground"
                >
                  {t('editor.link.text')}
                </label>
                <Input
                  id="editor-link-text"
                  value={text}
                  placeholder={t('editor.link.textPlaceholder')}
                  onChange={(e) => setText(e.target.value)}
                  onKeyDown={handleKeyDown}
                  className="h-8 text-sm"
                  autoComplete="off"
                />
              </div>
            )}

            <div className="flex items-center justify-between gap-2">
              {isActive ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="h-8 gap-1 px-2 text-xs text-destructive hover:text-destructive"
                  onClick={removeLink}
                >
                  <Unlink className="h-3.5 w-3.5" />
                  {t('editor.link.remove')}
                </Button>
              ) : (
                <span />
              )}
              <Button
                type="button"
                size="sm"
                className="h-8 px-3 text-xs"
                onClick={applyLink}
                disabled={!trimmedHref || showInvalid}
              >
                {t('editor.link.apply')}
              </Button>
            </div>
          </div>
        )}
      </PopoverContent>
    </Popover>
  )
}
