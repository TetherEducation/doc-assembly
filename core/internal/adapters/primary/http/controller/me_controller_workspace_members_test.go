//go:build integration

package controller_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/TetherEducation/doc-assembly/core/internal/adapters/primary/http/dto"
	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/testing/testhelper"
)

func decodeTenants(t *testing.T, body []byte) dto.PaginatedTenantsWithRoleResponse {
	t.Helper()
	var resp dto.PaginatedTenantsWithRoleResponse
	require.NoError(t, json.Unmarshal(body, &resp))
	return resp
}

func decodeWorkspaces(t *testing.T, body []byte) dto.PaginatedWorkspacesResponse {
	t.Helper()
	var resp dto.PaginatedWorkspacesResponse
	require.NoError(t, json.Unmarshal(body, &resp))
	return resp
}

func tenantByID(resp dto.PaginatedTenantsWithRoleResponse, id string) *dto.TenantWithRoleResponse {
	for _, tenant := range resp.Data {
		if tenant.ID == id {
			return tenant
		}
	}
	return nil
}

// TestMeController_WorkspaceMemberTenants covers membership.workspace_member_tenants:
// a person invited only to a workspace (no organization-level role) can find the
// organization in the picker and list the workspaces they can enter.
func TestMeController_WorkspaceMemberTenants(t *testing.T) {
	pool := testhelper.GetTestPool(t)
	on := testhelper.NewTestServerWithOptions(t, pool, testhelper.TestServerOptions{WorkspaceMemberTenants: true})
	off := testhelper.NewTestServer(t, pool)
	clientOn := testhelper.NewHTTPClient(t, on.URL())
	clientOff := testhelper.NewHTTPClient(t, off.URL())

	t.Run("workspace-only member sees the tenant with an empty role and only their workspace", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-only-on@test.com", "Workspace Only", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		tenantID := testhelper.CreateTestTenant(t, pool, "Tenant WsOnly", "WMTA01")
		defer testhelper.CleanupTenant(t, pool, tenantID)
		mine := testhelper.CreateTestWorkspace(t, pool, &tenantID, "Team Contracts", entity.WorkspaceTypeClient)
		other := testhelper.CreateTestWorkspace(t, pool, &tenantID, "Other Team", entity.WorkspaceTypeClient)
		testhelper.CreateTestWorkspaceMember(t, pool, mine, user.ID, entity.WorkspaceRoleOperator, nil)

		resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/tenants")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		tenants := decodeTenants(t, body)
		assert.Equal(t, int64(1), tenants.Pagination.Total)
		got := tenantByID(tenants, tenantID)
		require.NotNil(t, got, "workspace-only member should see the tenant")
		assert.Empty(t, got.Role, "no organization-level role")

		resp, body = clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?tenantId=" + tenantID)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		workspaces := decodeWorkspaces(t, body)
		require.Len(t, workspaces.Data, 1, "only the workspace they belong to (not the other one, not the system workspace)")
		assert.Equal(t, mine, workspaces.Data[0].ID)
		assert.NotEqual(t, other, workspaces.Data[0].ID)
		assert.Equal(t, int64(1), workspaces.Pagination.Total)

		// accessibleOnly cannot be turned off from the query string.
		resp, body = clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?accessibleOnly=false&tenantId=" + tenantID)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		assert.Len(t, decodeWorkspaces(t, body).Data, 1)
	})

	t.Run("tenant member keeps their role and the tenant is listed once", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-and-tenant@test.com", "Both", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		tenantID := testhelper.CreateTestTenant(t, pool, "Tenant Both", "WMTB02")
		defer testhelper.CleanupTenant(t, pool, tenantID)
		ws := testhelper.CreateTestWorkspace(t, pool, &tenantID, "Both WS", entity.WorkspaceTypeClient)
		testhelper.CreateTestTenantMember(t, pool, tenantID, user.ID, entity.TenantRoleAdmin, nil)
		testhelper.CreateTestWorkspaceMember(t, pool, ws, user.ID, entity.WorkspaceRoleOperator, nil)

		resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/tenants")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		tenants := decodeTenants(t, body)
		assert.Equal(t, int64(1), tenants.Pagination.Total)
		require.Len(t, tenants.Data, 1)
		assert.Equal(t, string(entity.TenantRoleAdmin), tenants.Data[0].Role)
	})

	t.Run("membership only in a suspended workspace does not list the tenant", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-suspended@test.com", "Suspended", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		tenantID := testhelper.CreateTestTenant(t, pool, "Tenant Suspended", "WMTC03")
		defer testhelper.CleanupTenant(t, pool, tenantID)
		ws := testhelper.CreateTestWorkspace(t, pool, &tenantID, "Suspended WS", entity.WorkspaceTypeClient)
		testhelper.CreateTestWorkspaceMember(t, pool, ws, user.ID, entity.WorkspaceRoleOperator, nil)
		_, err := pool.Exec(context.Background(),
			`UPDATE tenancy.workspaces SET status = 'SUSPENDED' WHERE id = $1`, ws)
		require.NoError(t, err)

		resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/tenants")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		assert.Nil(t, tenantByID(decodeTenants(t, body), tenantID))
	})

	t.Run("an outsider gets an empty workspace list for any tenant", func(t *testing.T) {
		outsider := testhelper.CreateTestUser(t, pool, "ws-outsider@test.com", "Outsider", nil)
		defer testhelper.CleanupUser(t, pool, outsider.ID)

		tenantID := testhelper.CreateTestTenant(t, pool, "Tenant Private", "WMTD04")
		defer testhelper.CleanupTenant(t, pool, tenantID)
		testhelper.CreateTestWorkspace(t, pool, &tenantID, "Private WS", entity.WorkspaceTypeClient)

		resp, body := clientOn.WithAuth(outsider.BearerHeader).GET("/api/v1/me/workspaces?tenantId=" + tenantID)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		workspaces := decodeWorkspaces(t, body)
		assert.Empty(t, workspaces.Data)
		assert.Equal(t, int64(0), workspaces.Pagination.Total)

		resp, body = clientOn.WithAuth(outsider.BearerHeader).GET("/api/v1/me/tenants")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		assert.Nil(t, tenantByID(decodeTenants(t, body), tenantID))
	})

	t.Run("tenantId is required and must be a UUID", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-badreq@test.com", "Bad Request", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		resp, _ := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces")
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		resp, _ = clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?tenantId=not-a-uuid")
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("setting off: no tenant for a workspace-only member and no /me/workspaces", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-only-off@test.com", "Workspace Only Off", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		tenantID := testhelper.CreateTestTenant(t, pool, "Tenant WsOff", "WMTE05")
		defer testhelper.CleanupTenant(t, pool, tenantID)
		ws := testhelper.CreateTestWorkspace(t, pool, &tenantID, "Team Off", entity.WorkspaceTypeClient)
		testhelper.CreateTestWorkspaceMember(t, pool, ws, user.ID, entity.WorkspaceRoleOperator, nil)

		resp, body := clientOff.WithAuth(user.BearerHeader).GET("/api/v1/me/tenants")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		assert.Nil(t, tenantByID(decodeTenants(t, body), tenantID))

		resp, _ = clientOff.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?tenantId=" + tenantID)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}
