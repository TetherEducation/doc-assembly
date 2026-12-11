/**
 * Link addresses (`link` mark `href`) may contain variable tokens such as
 * `https://example.org/school/{{rbd}}`. The token's id is the same variableId
 * an injector chip uses. The Typst renderer resolves them with the same rules
 * implemented here.
 */

/** Token grammar shared with the backend renderer. */
const HREF_TOKEN_SOURCE = String.raw`\{\{\s*([A-Za-z0-9_.:-]+)\s*\}\}`

function hrefTokenRegex(): RegExp {
  return new RegExp(HREF_TOKEN_SOURCE, 'g')
}

const WHOLE_TOKEN_REGEX = new RegExp(`^\\s*${HREF_TOKEN_SOURCE}\\s*$`)

const NAVIGABLE_HREF_REGEX = /^(?:https?:\/\/|mailto:|tel:)/i

/** Builds the token that stands for a variable inside a link address. */
export function hrefVariableToken(variableId: string): string {
  return `{{${variableId}}}`
}

/** True when the href contains at least one variable token. */
export function hasHrefVariables(href: string | null | undefined): boolean {
  return !!href && hrefTokenRegex().test(href)
}

/** Variable ids referenced by the href, in order of first appearance. */
export function extractHrefVariableIds(href: string | null | undefined): string[] {
  if (!href) return []
  const ids: string[] = []
  for (const match of href.matchAll(hrefTokenRegex())) {
    if (!ids.includes(match[1])) ids.push(match[1])
  }
  return ids
}

export type HrefSegment =
  | { type: 'text'; value: string }
  | { type: 'variable'; variableId: string }

/** Splits an href into literal text and variable segments (for display). */
export function splitHrefSegments(href: string): HrefSegment[] {
  const segments: HrefSegment[] = []
  let lastIndex = 0
  for (const match of href.matchAll(hrefTokenRegex())) {
    const index = match.index ?? 0
    if (index > lastIndex) {
      segments.push({ type: 'text', value: href.slice(lastIndex, index) })
    }
    segments.push({ type: 'variable', variableId: match[1] })
    lastIndex = index + match[0].length
  }
  if (lastIndex < href.length) {
    segments.push({ type: 'text', value: href.slice(lastIndex) })
  }
  return segments
}

/**
 * Replaces the href's tokens with resolved values.
 * A token that is the whole href takes the value raw (it may hold a full URL);
 * otherwise the value is percent-encoded as a URL component.
 * Missing values become empty strings.
 */
export function resolveHrefVariables(
  href: string,
  valueOf: (variableId: string) => string | null | undefined,
): string {
  const whole = href.match(WHOLE_TOKEN_REGEX)
  if (whole) {
    return (valueOf(whole[1]) ?? '').trim()
  }
  return href.replace(hrefTokenRegex(), (_token, variableId: string) =>
    encodeURIComponent(valueOf(variableId) ?? ''),
  )
}

/**
 * True when the href can be followed as is: no unresolved tokens and an
 * http(s), mailto or tel address. Anything else renders as plain text.
 */
export function isNavigableHref(href: string | null | undefined): href is string {
  if (!href) return false
  const trimmed = href.trim()
  if (!trimmed || hasHrefVariables(trimmed)) return false
  return NAVIGABLE_HREF_REGEX.test(trimmed)
}

/**
 * True when the href would become navigable once its tokens are resolved,
 * judged with a sample value in place of each token. Used to warn template
 * authors about addresses that will never produce a link.
 */
export function isNavigableHrefTemplate(href: string | null | undefined): boolean {
  if (!href) return false
  const trimmed = href.trim()
  if (WHOLE_TOKEN_REGEX.test(trimmed)) return true
  return isNavigableHref(resolveHrefVariables(trimmed, () => 'x'))
}
