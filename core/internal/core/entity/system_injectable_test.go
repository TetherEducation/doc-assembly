package entity

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSystemInjectableAssignmentValidate_ScopeTargets(t *testing.T) {
	tenantID := "11111111-1111-1111-1111-111111111111"
	workspaceID := "22222222-2222-2222-2222-222222222222"

	tests := []struct {
		name        string
		scope       InjectableScopeType
		tenantID    *string
		workspaceID *string
		want        error
	}{
		{name: "public with no target", scope: InjectableScopePublic},
		{name: "public with tenant", scope: InjectableScopePublic, tenantID: &tenantID, want: ErrTargetNotAllowedForPublicScope},
		{name: "public with workspace", scope: InjectableScopePublic, workspaceID: &workspaceID, want: ErrTargetNotAllowedForPublicScope},

		{name: "tenant with tenant only", scope: InjectableScopeTenant, tenantID: &tenantID},
		{name: "tenant without tenant", scope: InjectableScopeTenant, want: ErrTenantIDRequired},
		{name: "tenant with workspace too", scope: InjectableScopeTenant, tenantID: &tenantID, workspaceID: &workspaceID, want: ErrWorkspaceIDNotAllowedForTenantScope},

		{name: "workspace with workspace only", scope: InjectableScopeWorkspace, workspaceID: &workspaceID},
		{name: "workspace without workspace", scope: InjectableScopeWorkspace, want: ErrWorkspaceIDRequired},
		// The admin UI used to send this: tenant picked to narrow the list, then a workspace.
		{name: "workspace with tenant too", scope: InjectableScopeWorkspace, tenantID: &tenantID, workspaceID: &workspaceID, want: ErrTenantIDNotAllowedForWorkspaceScope},

		{name: "unknown scope", scope: InjectableScopeType("GLOBAL"), want: ErrInvalidScopeType},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &SystemInjectableAssignment{
				InjectableKey: "campus_logo",
				ScopeType:     tt.scope,
				TenantID:      tt.tenantID,
				WorkspaceID:   tt.workspaceID,
			}

			err := a.Validate()

			if tt.want == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestSystemInjectableAssignmentValidate_RequiresKey(t *testing.T) {
	a := &SystemInjectableAssignment{ScopeType: InjectableScopePublic}

	assert.ErrorIs(t, a.Validate(), ErrRequiredField)
}
