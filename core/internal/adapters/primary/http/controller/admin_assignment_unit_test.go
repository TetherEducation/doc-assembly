package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/TetherEducation/doc-assembly/core/internal/adapters/primary/http/dto"
	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/port"
	injectablesvc "github.com/TetherEducation/doc-assembly/core/internal/core/service/injectable"
)

// assignmentRepoStub stands in for the Postgres repository. Methods the tests
// don't call fall through to the nil embedded interface and panic.
type assignmentRepoStub struct {
	port.SystemInjectableRepository
	created []*entity.SystemInjectableAssignment
}

func (s *assignmentRepoStub) CreateAssignment(_ context.Context, a *entity.SystemInjectableAssignment) error {
	s.created = append(s.created, a)
	return nil
}

func (s *assignmentRepoStub) SetAssignmentActive(context.Context, string, bool) error {
	return entity.ErrAssignmentNotFound
}

type injectorRegistryStub struct {
	port.InjectorRegistry
}

func (injectorRegistryStub) Get(code string) (port.Injector, bool) {
	return nil, code == "campus_logo"
}

func newAssignmentController(repo *assignmentRepoStub) *AdminController {
	return &AdminController{
		systemInjectableUC: injectablesvc.NewSystemInjectableService(repo, injectorRegistryStub{}),
	}
}

func postAssignment(t *testing.T, ctrl *AdminController, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost,
		"/api/v1/system/injectables/"+key+"/assignments", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Params = gin.Params{{Key: "key", Value: key}}

	ctrl.CreateAssignment(ctx)
	return rec
}

// The admin UI sent tenantId with every non-PUBLIC scope. The insert then failed
// on chk_scope_target_consistency and the user saw a 500 with nothing saved.
func TestCreateAssignment_WorkspaceWithTenantIsBadRequest(t *testing.T) {
	repo := &assignmentRepoStub{}
	ctrl := newAssignmentController(repo)

	rec := postAssignment(t, ctrl, "campus_logo",
		`{"scopeType":"WORKSPACE","tenantId":"11111111-1111-1111-1111-111111111111","workspaceId":"22222222-2222-2222-2222-222222222222"}`)

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	var body dto.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, entity.ErrTenantIDNotAllowedForWorkspaceScope.Error(), body.Error)
	assert.Empty(t, repo.created)
}

func TestCreateAssignment_WorkspaceOnlyIsCreated(t *testing.T) {
	repo := &assignmentRepoStub{}
	ctrl := newAssignmentController(repo)

	rec := postAssignment(t, ctrl, "campus_logo",
		`{"scopeType":"WORKSPACE","workspaceId":"22222222-2222-2222-2222-222222222222"}`)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Len(t, repo.created, 1)
	assert.Nil(t, repo.created[0].TenantID)
}

func TestCreateAssignment_ScopeTargetErrorsAreBadRequest(t *testing.T) {
	cases := map[string]string{
		"tenant with workspace": `{"scopeType":"TENANT","tenantId":"11111111-1111-1111-1111-111111111111","workspaceId":"22222222-2222-2222-2222-222222222222"}`,
		"tenant without tenant": `{"scopeType":"TENANT"}`,
		"public with tenant":    `{"scopeType":"PUBLIC","tenantId":"11111111-1111-1111-1111-111111111111"}`,
		"workspace without id":  `{"scopeType":"WORKSPACE"}`,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &assignmentRepoStub{}
			rec := postAssignment(t, newAssignmentController(repo), "campus_logo", payload)

			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Empty(t, repo.created)
		})
	}
}

func TestCreateAssignment_UnknownInjectableIsNotFound(t *testing.T) {
	repo := &assignmentRepoStub{}
	rec := postAssignment(t, newAssignmentController(repo), "no_such_injector", `{"scopeType":"PUBLIC"}`)

	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
}

func TestExcludeAssignment_UnknownAssignmentIsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := newAssignmentController(&assignmentRepoStub{})
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPatch,
		"/api/v1/system/injectables/campus_logo/assignments/33333333-3333-3333-3333-333333333333/exclude", nil)
	ctx.Params = gin.Params{
		{Key: "key", Value: "campus_logo"},
		{Key: "assignmentId", Value: "33333333-3333-3333-3333-333333333333"},
	}

	ctrl.ExcludeAssignment(ctx)

	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
}
