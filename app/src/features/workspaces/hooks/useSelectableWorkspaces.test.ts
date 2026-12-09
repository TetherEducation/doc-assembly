import { describe, it, expect, vi, beforeEach } from 'vitest'
import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createElement } from 'react'

vi.mock('../api/workspaces-api', () => ({
  getWorkspaces: vi.fn(),
  getMyWorkspaces: vi.fn(),
  createWorkspace: vi.fn(),
  fetchCurrentWorkspace: vi.fn(),
  updateCurrentWorkspace: vi.fn(),
  updateWorkspaceStatus: vi.fn(),
}))

import { getWorkspaces, getMyWorkspaces } from '../api/workspaces-api'
import { isWorkspaceOnlyTenant, useSelectableWorkspaces } from './useWorkspaces'

const page = {
  data: [{ id: 'ws-1', name: 'Team Contracts' }],
  pagination: { page: 1, perPage: 10, total: 1, totalPages: 1 },
}

function createWrapper() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return function Wrapper({ children }: { children: React.ReactNode }) {
    return createElement(QueryClientProvider, { client: queryClient }, children)
  }
}

describe('isWorkspaceOnlyTenant', () => {
  it('is true only for a selected tenant with an empty role', () => {
    expect(isWorkspaceOnlyTenant({ role: '' })).toBe(true)
    expect(isWorkspaceOnlyTenant({ role: null })).toBe(true)
    expect(isWorkspaceOnlyTenant({ role: 'TENANT_ADMIN' })).toBe(false)
    expect(isWorkspaceOnlyTenant({ role: 'TENANT_OWNER' })).toBe(false)
    expect(isWorkspaceOnlyTenant(null)).toBe(false)
    expect(isWorkspaceOnlyTenant(undefined)).toBe(false)
  })
})

describe('useSelectableWorkspaces', () => {
  beforeEach(() => {
    vi.mocked(getWorkspaces).mockReset().mockResolvedValue(page as never)
    vi.mocked(getMyWorkspaces).mockReset().mockResolvedValue(page as never)
  })

  it('uses /tenant/workspaces (accessible only) for a tenant member', async () => {
    const { result } = renderHook(
      () => useSelectableWorkspaces({ id: 't-1', role: 'TENANT_ADMIN' }, 1, 10, undefined, 'ACTIVE'),
      { wrapper: createWrapper() }
    )
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(getWorkspaces).toHaveBeenCalledWith(1, 10, undefined, 'ACTIVE', true)
    expect(getMyWorkspaces).not.toHaveBeenCalled()
    expect(result.current.data).toEqual(page)
  })

  it('uses /me/workspaces for a workspace-only member (empty tenant role)', async () => {
    const { result } = renderHook(
      () => useSelectableWorkspaces({ id: 't-1', role: '' }, 2, 10, 'team', 'ACTIVE'),
      { wrapper: createWrapper() }
    )
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(getMyWorkspaces).toHaveBeenCalledWith('t-1', 2, 10, 'team', 'ACTIVE')
    expect(getWorkspaces).not.toHaveBeenCalled()
    expect(result.current.data).toEqual(page)
  })

  it('fetches nothing until a tenant is selected', () => {
    const { result } = renderHook(() => useSelectableWorkspaces(null, 1, 10), {
      wrapper: createWrapper(),
    })
    expect(result.current.isLoading).toBe(false)
    expect(getWorkspaces).not.toHaveBeenCalled()
    expect(getMyWorkspaces).not.toHaveBeenCalled()
  })
})
