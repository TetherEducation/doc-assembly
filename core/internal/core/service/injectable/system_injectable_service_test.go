package injectable

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/port"
	injectableuc "github.com/TetherEducation/doc-assembly/core/internal/core/usecase/injectable"
)

// fakeAssignmentRepo records created assignments. Methods the tests don't call
// fall through to the nil embedded interface and panic.
type fakeAssignmentRepo struct {
	port.SystemInjectableRepository
	created []*entity.SystemInjectableAssignment
}

func (f *fakeAssignmentRepo) CreateAssignment(_ context.Context, a *entity.SystemInjectableAssignment) error {
	f.created = append(f.created, a)
	return nil
}

// fakeKeyRegistry knows a fixed set of injector codes.
type fakeKeyRegistry struct {
	port.InjectorRegistry
	codes map[string]bool
}

func (f *fakeKeyRegistry) Get(code string) (port.Injector, bool) {
	return nil, f.codes[code]
}

func newAssignmentService(repo *fakeAssignmentRepo) injectableuc.SystemInjectableUseCase {
	return NewSystemInjectableService(repo, &fakeKeyRegistry{codes: map[string]bool{"campus_logo": true}})
}

func TestCreateAssignment_WorkspaceScopeWithTenantIsRejectedBeforeInsert(t *testing.T) {
	repo := &fakeAssignmentRepo{}
	svc := newAssignmentService(repo)
	tenantID := "11111111-1111-1111-1111-111111111111"
	workspaceID := "22222222-2222-2222-2222-222222222222"

	_, err := svc.CreateAssignment(context.Background(), injectableuc.CreateAssignmentCommand{
		InjectableKey: "campus_logo",
		ScopeType:     entity.InjectableScopeWorkspace,
		TenantID:      &tenantID,
		WorkspaceID:   &workspaceID,
	})

	require.ErrorIs(t, err, entity.ErrTenantIDNotAllowedForWorkspaceScope)
	assert.Empty(t, repo.created, "the insert would hit chk_scope_target_consistency")
}

func TestCreateAssignment_TenantScopeWithWorkspaceIsRejectedBeforeInsert(t *testing.T) {
	repo := &fakeAssignmentRepo{}
	svc := newAssignmentService(repo)
	tenantID := "11111111-1111-1111-1111-111111111111"
	workspaceID := "22222222-2222-2222-2222-222222222222"

	_, err := svc.CreateAssignment(context.Background(), injectableuc.CreateAssignmentCommand{
		InjectableKey: "campus_logo",
		ScopeType:     entity.InjectableScopeTenant,
		TenantID:      &tenantID,
		WorkspaceID:   &workspaceID,
	})

	require.ErrorIs(t, err, entity.ErrWorkspaceIDNotAllowedForTenantScope)
	assert.Empty(t, repo.created)
}

func TestCreateAssignment_WorkspaceScopeStoresWorkspaceOnly(t *testing.T) {
	repo := &fakeAssignmentRepo{}
	svc := newAssignmentService(repo)
	workspaceID := "22222222-2222-2222-2222-222222222222"

	got, err := svc.CreateAssignment(context.Background(), injectableuc.CreateAssignmentCommand{
		InjectableKey: "campus_logo",
		ScopeType:     entity.InjectableScopeWorkspace,
		WorkspaceID:   &workspaceID,
	})

	require.NoError(t, err)
	require.Len(t, repo.created, 1)
	assert.Same(t, got, repo.created[0])
	assert.Equal(t, entity.InjectableScopeWorkspace, got.ScopeType)
	assert.Nil(t, got.TenantID)
	require.NotNil(t, got.WorkspaceID)
	assert.Equal(t, workspaceID, *got.WorkspaceID)
	assert.True(t, got.IsActive)
}

func TestCreateAssignment_UnknownKeyIsNotFound(t *testing.T) {
	repo := &fakeAssignmentRepo{}
	svc := newAssignmentService(repo)

	_, err := svc.CreateAssignment(context.Background(), injectableuc.CreateAssignmentCommand{
		InjectableKey: "no_such_injector",
		ScopeType:     entity.InjectableScopePublic,
	})

	require.ErrorIs(t, err, entity.ErrSystemInjectableNotFound)
	assert.Empty(t, repo.created)
}
