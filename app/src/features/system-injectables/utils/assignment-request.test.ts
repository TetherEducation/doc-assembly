import { describe, expect, it } from 'vitest'
import { buildCreateAssignmentRequest } from './assignment-request'

const tenant = { id: 'tenant-1', name: 'Tenant One' }
const workspace = { id: 'workspace-1', name: 'Workspace Alpha' }

describe('buildCreateAssignmentRequest', () => {
  it('sends no target for PUBLIC, whatever was picked before', () => {
    expect(buildCreateAssignmentRequest('PUBLIC', tenant, workspace)).toStrictEqual({
      scopeType: 'PUBLIC',
    })
  })

  it('sends only tenantId for TENANT', () => {
    expect(buildCreateAssignmentRequest('TENANT', tenant, workspace)).toStrictEqual({
      scopeType: 'TENANT',
      tenantId: 'tenant-1',
    })
  })

  it('sends only workspaceId for WORKSPACE, never the tenant used to find it', () => {
    expect(buildCreateAssignmentRequest('WORKSPACE', tenant, workspace)).toStrictEqual({
      scopeType: 'WORKSPACE',
      workspaceId: 'workspace-1',
    })
  })

  it('returns null until the scope target is picked', () => {
    expect(buildCreateAssignmentRequest('TENANT', null, null)).toBeNull()
    expect(buildCreateAssignmentRequest('WORKSPACE', tenant, null)).toBeNull()
  })
})
