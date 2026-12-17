import { useMediaQuery } from '@/hooks/use-media-query'

/**
 * Screens too small for the floating signing panels: phones (below Tailwind's `sm`)
 * and any screen held sideways (short viewport).
 *
 * On these screens the floating guidance panel (430px tall, 145px from the top)
 * and the PDF toolbar cover half the screen and the field a task scrolls to.
 * In 2026-12 families on phones saw only the last option of a required radio
 * field, never answered it, and could not continue. Below this size both panels
 * dock to the bottom edge instead.
 */
export const COMPACT_VIEWPORT_QUERY = '(max-width: 639px), (max-height: 560px)'

export function useCompactViewport(): boolean {
  return useMediaQuery(COMPACT_VIEWPORT_QUERY)
}
