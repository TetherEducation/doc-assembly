import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import {
  getWorkspaces,
  getMyWorkspaces,
  createWorkspace,
  fetchCurrentWorkspace,
  updateCurrentWorkspace,
  updateWorkspaceStatus,
} from '../api/workspaces-api'
import type {
  CreateWorkspaceRequest,
  UpdateWorkspaceRequest,
  WorkspaceStatus,
} from '../types'

export function useWorkspaces(
  tenantId: string | null,
  page = 1,
  perPage = 20,
  query?: string,
  status?: string,
  accessibleOnly?: boolean
) {
  return useQuery({
    queryKey: ['workspaces', tenantId, page, perPage, query, status, accessibleOnly],
    queryFn: () => getWorkspaces(page, perPage, query, status, accessibleOnly),
    enabled: !!tenantId,
    staleTime: 0,
    gcTime: 0,
  })
}

/**
 * Workspaces the current user can enter in a tenant, via GET /me/workspaces
 * (no tenant role needed).
 */
export function useMyWorkspaces(
  tenantId: string | null,
  page = 1,
  perPage = 20,
  query?: string,
  status?: string
) {
  return useQuery({
    queryKey: ['my-workspaces', tenantId, page, perPage, query, status],
    queryFn: () => getMyWorkspaces(tenantId as string, page, perPage, query, status),
    enabled: !!tenantId,
    staleTime: 0,
    gcTime: 0,
  })
}

/**
 * A tenant listed with an empty role is one the user reaches only through a
 * workspace membership (engine setting membership.workspace_member_tenants).
 * Such a user cannot call GET /tenant/workspaces (it needs a tenant role), so
 * the picker lists their workspaces through GET /me/workspaces instead.
 */
export function isWorkspaceOnlyTenant(tenant: { role?: string | null } | null | undefined): boolean {
  return !!tenant && !tenant.role
}

/**
 * Workspaces to offer in the tenant picker for the selected tenant: the
 * tenant's accessible workspaces for tenant members, or the user's own
 * workspaces for workspace-only members.
 */
export function useSelectableWorkspaces(
  tenant: { id: string; role?: string | null } | null,
  page = 1,
  perPage = 20,
  query?: string,
  status?: string
) {
  const workspaceOnly = isWorkspaceOnlyTenant(tenant)
  const tenantWorkspaces = useWorkspaces(
    workspaceOnly ? null : (tenant?.id ?? null),
    page,
    perPage,
    query,
    status,
    true
  )
  const myWorkspaces = useMyWorkspaces(
    workspaceOnly ? (tenant?.id ?? null) : null,
    page,
    perPage,
    query,
    status
  )
  return workspaceOnly ? myWorkspaces : tenantWorkspaces
}

export function useCurrentWorkspace() {
  return useQuery({
    queryKey: ['current-workspace'],
    queryFn: fetchCurrentWorkspace,
  })
}

export function useCreateWorkspace() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (data: CreateWorkspaceRequest) => createWorkspace(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['workspaces'] })
    },
  })
}

export function useUpdateWorkspace() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (data: UpdateWorkspaceRequest) => updateCurrentWorkspace(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['current-workspace'] })
      queryClient.invalidateQueries({ queryKey: ['workspaces'] })
    },
  })
}

export function useUpdateWorkspaceStatus() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ id, status }: { id: string; status: WorkspaceStatus }) =>
      updateWorkspaceStatus(id, { status }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['workspaces'] })
    },
  })
}
