package organization

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/port"
)

// recordingTenantMemberRepo records which tenant-listing query the service used.
type recordingTenantMemberRepo struct {
	fakeTenantMemberRepo
	calls []string
}

func (r *recordingTenantMemberRepo) FindTenantsWithRoleByUserPaginated(context.Context, string, port.TenantMemberFilters) ([]*entity.TenantWithRole, int64, error) {
	r.calls = append(r.calls, "tenant-members-only")
	return []*entity.TenantWithRole{}, 0, nil
}

func (r *recordingTenantMemberRepo) FindTenantsIncludingWorkspaceMembersPaginated(context.Context, string, port.TenantMemberFilters) ([]*entity.TenantWithRole, int64, error) {
	r.calls = append(r.calls, "including-workspace-members")
	return []*entity.TenantWithRole{}, 0, nil
}

// noSystemRoleRepo reports that the user has no system role (a regular user).
type noSystemRoleRepo struct{ port.SystemRoleRepository }

func (noSystemRoleRepo) FindByUserID(context.Context, string) (*entity.SystemRoleAssignment, error) {
	return nil, entity.ErrSystemRoleNotFound
}

type emptyAccessHistoryRepo struct {
	port.UserAccessHistoryRepository
}

func (emptyAccessHistoryRepo) GetAccessTimesForEntities(context.Context, string, entity.AccessEntityType, []string) (map[string]time.Time, error) {
	return map[string]time.Time{}, nil
}

func TestTenantService_ListUserTenantsPaginated_WorkspaceMemberTenantsOption(t *testing.T) {
	tests := []struct {
		name string
		opts []TenantServiceOption
		want string
	}{
		{name: "default lists tenant members only", opts: nil, want: "tenant-members-only"},
		{name: "option off lists tenant members only", opts: []TenantServiceOption{WithWorkspaceMemberTenants(false)}, want: "tenant-members-only"},
		{name: "option on includes workspace-only members", opts: []TenantServiceOption{WithWorkspaceMemberTenants(true)}, want: "including-workspace-members"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &recordingTenantMemberRepo{}
			svc := NewTenantService(nil, nil, repo, noSystemRoleRepo{}, emptyAccessHistoryRepo{}, tt.opts...)

			_, _, err := svc.ListUserTenantsPaginated(context.Background(), "user-1", port.TenantMemberFilters{Limit: 10})

			require.NoError(t, err)
			assert.Equal(t, []string{tt.want}, repo.calls)
		})
	}
}
