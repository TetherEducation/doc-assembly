import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { CreateAssignmentDialog } from './CreateAssignmentDialog'

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (_key: string, fallback: string) => fallback,
  }),
}))

const mockCreate = vi.fn()
const mockExclude = vi.fn()

vi.mock('../hooks/useSystemInjectables', () => ({
  useCreateAssignment: () => ({ mutateAsync: mockCreate, isPending: false }),
  useExcludeAssignment: () => ({ mutateAsync: mockExclude, isPending: false }),
}))

function pagedQuery(items: Array<{ id: string; name: string; subtitle?: string }>) {
  return {
    data: { pages: [{ items }] },
    isLoading: false,
    isFetchingNextPage: false,
    hasNextPage: false,
    fetchNextPage: vi.fn(),
  }
}

vi.mock('../hooks/useInfiniteTenants', () => ({
  useInfiniteTenants: () =>
    pagedQuery([{ id: 'tenant-1', name: 'Tenant One', subtitle: 'T1' }]),
}))

vi.mock('../hooks/useInfiniteWorkspaces', () => ({
  useInfiniteWorkspaces: (tenantId: string | null) =>
    pagedQuery(tenantId ? [{ id: 'workspace-1', name: 'Workspace Alpha' }] : []),
}))

function renderDialog() {
  render(<CreateAssignmentDialog injectableKey="campus_logo" open onOpenChange={vi.fn()} />)
}

describe('CreateAssignmentDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockCreate.mockResolvedValue({ id: 'assignment-1' })
    mockExclude.mockResolvedValue(undefined)
    if (!('IntersectionObserver' in globalThis)) {
      vi.stubGlobal(
        'IntersectionObserver',
        class {
          observe() {}
          disconnect() {}
        }
      )
    }
  })

  it('sends only workspaceId for a workspace inclusion', async () => {
    const user = userEvent.setup()
    renderDialog()

    await user.click(screen.getByRole('button', { name: 'Workspace' }))
    await user.click(screen.getByRole('button', { name: /Tenant One/ }))
    await user.click(screen.getByRole('button', { name: /Workspace Alpha/ }))
    await user.click(screen.getByRole('button', { name: 'Add Inclusion' }))

    expect(mockCreate).toHaveBeenCalledTimes(1)
    expect(mockCreate.mock.calls[0][0]).toStrictEqual({
      scopeType: 'WORKSPACE',
      workspaceId: 'workspace-1',
    })
    expect(mockExclude).not.toHaveBeenCalled()
  })

  it('sends only workspaceId for a workspace exclusion, then excludes it', async () => {
    const user = userEvent.setup()
    renderDialog()

    await user.click(screen.getByRole('button', { name: 'Workspace' }))
    await user.click(screen.getByRole('button', { name: 'Exclude' }))
    await user.click(screen.getByRole('button', { name: /Tenant One/ }))
    await user.click(screen.getByRole('button', { name: /Workspace Alpha/ }))
    await user.click(screen.getByRole('button', { name: 'Add Exclusion' }))

    expect(mockCreate.mock.calls[0][0]).toStrictEqual({
      scopeType: 'WORKSPACE',
      workspaceId: 'workspace-1',
    })
    expect(mockExclude).toHaveBeenCalledWith('assignment-1')
  })

  it('sends only tenantId for a tenant inclusion', async () => {
    const user = userEvent.setup()
    renderDialog()

    await user.click(screen.getByRole('button', { name: /Tenant One/ }))
    await user.click(screen.getByRole('button', { name: 'Add Inclusion' }))

    expect(mockCreate.mock.calls[0][0]).toStrictEqual({
      scopeType: 'TENANT',
      tenantId: 'tenant-1',
    })
  })

  it('sends no target for a public inclusion', async () => {
    const user = userEvent.setup()
    renderDialog()

    await user.click(screen.getByRole('button', { name: 'Public' }))
    await user.click(screen.getByRole('button', { name: 'Add Inclusion' }))

    expect(mockCreate.mock.calls[0][0]).toStrictEqual({ scopeType: 'PUBLIC' })
  })
})
