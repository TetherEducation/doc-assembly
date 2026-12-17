import { fireEvent, render, screen } from '@testing-library/react'
import type { ComponentType } from 'react'
import { expect, it, vi } from 'vitest'
import { Route } from '@/routes/select-tenant'

const { refetch, setTenant } = vi.hoisted(() => ({ refetch: vi.fn(), setTenant: vi.fn() }))

vi.mock('@tanstack/react-router', () => ({
  createFileRoute: () => (options: unknown) => ({ options }),
  useNavigate: () => vi.fn(),
}))
vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (key: string, fallback?: string) => fallback ?? key }),
}))
vi.mock('@/components/common/LanguageSelector', () => ({ LanguageSelector: () => null }))
vi.mock('@/components/common/ThemeToggle', () => ({ ThemeToggle: () => null }))
vi.mock('@/components/common/BrandIcon', () => ({ BrandIcon: () => null }))
vi.mock('@/lib/brand', () => ({ APP_NAME: 'Test' }))
vi.mock('@/features/auth', () => ({ recordAccess: vi.fn() }))
vi.mock('@/features/tenants', () => ({ useMyTenants: () => ({ data: { data: [] } }) }))
vi.mock('@/features/workspaces', () => ({
  useSelectableWorkspaces: () => ({ isError: true, isLoading: false, refetch }),
}))
vi.mock('@/stores/app-context-store', () => ({
  useAppContextStore: () => ({
    currentTenant: { id: 'saved', role: '', name: 'Team' },
    setCurrentTenant: setTenant,
  }),
}))

it('lets a saved workspace-only member retry or leave a failed workspace list', async () => {
  const Picker = Route.options.component as ComponentType
  render(<Picker />)
  const alert = await screen.findByRole('alert', {}, { timeout: 4000 })
  expect(alert.textContent).toBe('selectTenant.workspaceLoadError')
  expect(screen.queryByText(/Loading workspaces/)).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(refetch).toHaveBeenCalledOnce()
  fireEvent.click(screen.getByRole('button', { name: /Back to organizations/ }))
  expect(setTenant).toHaveBeenCalledWith(null)
})
