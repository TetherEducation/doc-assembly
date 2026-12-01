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

	t.Run("sandbox workspaces never list a tenant or appear in /me/workspaces", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-sandbox@test.com", "Sandbox", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		sandboxOnly := testhelper.CreateTestTenant(t, pool, "Tenant SandboxOnly", "WMTF06")
		defer testhelper.CleanupTenant(t, pool, sandboxOnly)
		parent := testhelper.CreateTestWorkspace(t, pool, &sandboxOnly, "Parent WS", entity.WorkspaceTypeClient)
		sandbox := testhelper.CreateTestSandboxWorkspace(t, pool, parent)
		testhelper.CreateTestWorkspaceMember(t, pool, sandbox, user.ID, entity.WorkspaceRoleOperator, nil)

		both := testhelper.CreateTestTenant(t, pool, "Tenant SandboxBoth", "WMTG07")
		defer testhelper.CleanupTenant(t, pool, both)
		realWS := testhelper.CreateTestWorkspace(t, pool, &both, "Real WS", entity.WorkspaceTypeClient)
		realSandbox := testhelper.CreateTestSandboxWorkspace(t, pool, realWS)
		testhelper.CreateTestWorkspaceMember(t, pool, realWS, user.ID, entity.WorkspaceRoleOperator, nil)
		testhelper.CreateTestWorkspaceMember(t, pool, realSandbox, user.ID, entity.WorkspaceRoleOperator, nil)

		resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/tenants")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		tenants := decodeTenants(t, body)
		assert.Nil(t, tenantByID(tenants, sandboxOnly), "a sandbox-only membership must not list the tenant")
		assert.NotNil(t, tenantByID(tenants, both))
		assert.Equal(t, int64(1), tenants.Pagination.Total)

		resp, body = clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?tenantId=" + both)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		workspaces := decodeWorkspaces(t, body)
		require.Len(t, workspaces.Data, 1)
		assert.Equal(t, realWS, workspaces.Data[0].ID)
	})

	t.Run("several workspaces in one tenant list the tenant once", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-several@test.com", "Several", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		tenantID := testhelper.CreateTestTenant(t, pool, "Tenant Several", "WMTH08")
		defer testhelper.CleanupTenant(t, pool, tenantID)
		for _, name := range []string{"WS One", "WS Two", "WS Three"} {
			ws := testhelper.CreateTestWorkspace(t, pool, &tenantID, name, entity.WorkspaceTypeClient)
			testhelper.CreateTestWorkspaceMember(t, pool, ws, user.ID, entity.WorkspaceRoleOperator, nil)
		}

		resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/tenants")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		tenants := decodeTenants(t, body)
		assert.Len(t, tenants.Data, 1)
		assert.Equal(t, int64(1), tenants.Pagination.Total)

		resp, body = clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?tenantId=" + tenantID + "&perPage=2")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		workspaces := decodeWorkspaces(t, body)
		assert.Len(t, workspaces.Data, 2)
		assert.Equal(t, int64(3), workspaces.Pagination.Total)
	})

	t.Run("a member of one tenant gets nothing for another tenant", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-cross@test.com", "Cross", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		tenantA := testhelper.CreateTestTenant(t, pool, "Tenant CrossA", "WMTI09")
		defer testhelper.CleanupTenant(t, pool, tenantA)
		wsA := testhelper.CreateTestWorkspace(t, pool, &tenantA, "A WS", entity.WorkspaceTypeClient)
		testhelper.CreateTestWorkspaceMember(t, pool, wsA, user.ID, entity.WorkspaceRoleOperator, nil)

		tenantB := testhelper.CreateTestTenant(t, pool, "Tenant CrossB", "WMTJ10")
		defer testhelper.CleanupTenant(t, pool, tenantB)
		testhelper.CreateTestWorkspace(t, pool, &tenantB, "B WS", entity.WorkspaceTypeClient)

		resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?tenantId=" + tenantB)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		workspaces := decodeWorkspaces(t, body)
		assert.Empty(t, workspaces.Data)
		assert.Equal(t, int64(0), workspaces.Pagination.Total)
	})

	t.Run("only ACTIVE workspaces of an ACTIVE tenant, whatever status is asked for", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-status@test.com", "Status", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		tenantID := testhelper.CreateTestTenant(t, pool, "Tenant Status", "WMTK11")
		defer testhelper.CleanupTenant(t, pool, tenantID)
		active := testhelper.CreateTestWorkspace(t, pool, &tenantID, "Active WS", entity.WorkspaceTypeClient)
		suspended := testhelper.CreateTestWorkspace(t, pool, &tenantID, "Suspended WS", entity.WorkspaceTypeClient)
		testhelper.CreateTestWorkspaceMember(t, pool, active, user.ID, entity.WorkspaceRoleOperator, nil)
		testhelper.CreateTestWorkspaceMember(t, pool, suspended, user.ID, entity.WorkspaceRoleOperator, nil)
		_, err := pool.Exec(context.Background(),
			`UPDATE tenancy.workspaces SET status = 'SUSPENDED' WHERE id = $1`, suspended)
		require.NoError(t, err)

		for _, query := range []string{"", "&status=SUSPENDED"} {
			resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?tenantId=" + tenantID + query)
			require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
			workspaces := decodeWorkspaces(t, body)
			require.Len(t, workspaces.Data, 1, "query %q", query)
			assert.Equal(t, active, workspaces.Data[0].ID)
		}

		_, err = pool.Exec(context.Background(),
			`UPDATE tenancy.tenants SET status = 'SUSPENDED' WHERE id = $1`, tenantID)
		require.NoError(t, err)
		resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?tenantId=" + tenantID)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		assert.Empty(t, decodeWorkspaces(t, body).Data, "a suspended tenant lists nothing")

		resp, body = clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/tenants")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		assert.Nil(t, tenantByID(decodeTenants(t, body), tenantID), "a suspended tenant is not listed")
	})

	t.Run("bad paging is a 400, not a 500", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-paging@test.com", "Paging", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		tenantID := testhelper.CreateTestTenant(t, pool, "Tenant Paging", "WMTL12")
		defer testhelper.CleanupTenant(t, pool, tenantID)

		for _, query := range []string{"&perPage=0", "&page=0", "&perPage=-1", "&perPage=101"} {
			resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/workspaces?tenantId=" + tenantID + query)
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "query %q: %s", query, string(body))
		}
	})

	t.Run("search and totals across organization roles and workspace-only tenants", func(t *testing.T) {
		user := testhelper.CreateTestUser(t, pool, "ws-search@test.com", "Search", nil)
		defer testhelper.CleanupUser(t, pool, user.ID)

		withRole := testhelper.CreateTestTenant(t, pool, "Zeta Alpha Corp", "WMTM13")
		defer testhelper.CleanupTenant(t, pool, withRole)
		testhelper.CreateTestTenantMember(t, pool, withRole, user.ID, entity.TenantRoleAdmin, nil)

		wsOnly := testhelper.CreateTestTenant(t, pool, "Zeta Alpha Labs", "WMTN14")
		defer testhelper.CleanupTenant(t, pool, wsOnly)
		ws := testhelper.CreateTestWorkspace(t, pool, &wsOnly, "Labs WS", entity.WorkspaceTypeClient)
		testhelper.CreateTestWorkspaceMember(t, pool, ws, user.ID, entity.WorkspaceRoleOperator, nil)

		other := testhelper.CreateTestTenant(t, pool, "Zeta Beta", "WMTO15")
		defer testhelper.CleanupTenant(t, pool, other)
		wsOther := testhelper.CreateTestWorkspace(t, pool, &other, "Beta WS", entity.WorkspaceTypeClient)
		testhelper.CreateTestWorkspaceMember(t, pool, wsOther, user.ID, entity.WorkspaceRoleOperator, nil)

		resp, body := clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/tenants?q=Zeta%20Alpha")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		tenants := decodeTenants(t, body)
		assert.Equal(t, int64(2), tenants.Pagination.Total)
		require.NotNil(t, tenantByID(tenants, withRole))
		assert.Equal(t, string(entity.TenantRoleAdmin), tenantByID(tenants, withRole).Role)
		require.NotNil(t, tenantByID(tenants, wsOnly))
		assert.Empty(t, tenantByID(tenants, wsOnly).Role)
		assert.Nil(t, tenantByID(tenants, other))

		resp, body = clientOn.WithAuth(user.BearerHeader).GET("/api/v1/me/tenants?perPage=1")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		tenants = decodeTenants(t, body)
		assert.Len(t, tenants.Data, 1)
		assert.Equal(t, int64(3), tenants.Pagination.Total)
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
