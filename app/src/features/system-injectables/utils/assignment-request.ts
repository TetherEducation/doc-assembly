import type { ApiScopeType, CreateAssignmentRequest, SelectedScope } from '../types'

/**
 * Builds the body for POST /system/injectables/{key}/assignments.
 *
 * Each scope carries exactly its own target, as the API (and the database's
 * chk_scope_target_consistency constraint) requires:
 * - PUBLIC: no tenantId, no workspaceId
 * - TENANT: tenantId only
 * - WORKSPACE: workspaceId only. The tenant picked in the dialog only narrows the
 *   workspace list; the workspace already determines its tenant, and sending
 *   tenantId too is rejected.
 *
 * Returns null when the scope's target has not been picked yet.
 */
export function buildCreateAssignmentRequest(
  scopeType: ApiScopeType,
  tenant: SelectedScope | null,
  workspace: SelectedScope | null
): CreateAssignmentRequest | null {
  switch (scopeType) {
    case 'PUBLIC':
      return { scopeType }
    case 'TENANT':
      return tenant ? { scopeType, tenantId: tenant.id } : null
    case 'WORKSPACE':
      return workspace ? { scopeType, workspaceId: workspace.id } : null
  }
}
