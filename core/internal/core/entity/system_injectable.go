package entity

import "time"

// InjectableScopeType represents the scope level for a system injectable assignment.
type InjectableScopeType string

const (
	InjectableScopePublic    InjectableScopeType = "PUBLIC"
	InjectableScopeTenant    InjectableScopeType = "TENANT"
	InjectableScopeWorkspace InjectableScopeType = "WORKSPACE"
)

// IsValid checks if the scope type is valid.
func (s InjectableScopeType) IsValid() bool {
	switch s {
	case InjectableScopePublic, InjectableScopeTenant, InjectableScopeWorkspace:
		return true
	default:
		return false
	}
}

// SystemInjectableInfo represents a system injector with its active state.
// Used for listing all available system injectors.
type SystemInjectableInfo struct {
	Key         string             `json:"key"`
	Label       map[string]string  `json:"label"`
	Description map[string]string  `json:"description"`
	DataType    InjectableDataType `json:"dataType"`
	Group       *string            `json:"group,omitempty"`
	IsActive    bool               `json:"isActive"`
	IsPublic    bool               `json:"isPublic"`
}

// SystemInjectableAssignment represents the assignment of a system injector to a scope.
type SystemInjectableAssignment struct {
	ID            string              `json:"id"`
	InjectableKey string              `json:"injectableKey"`
	ScopeType     InjectableScopeType `json:"scopeType"`
	TenantID      *string             `json:"tenantId,omitempty"`
	TenantName    *string             `json:"tenantName,omitempty"`
	WorkspaceID   *string             `json:"workspaceId,omitempty"`
	WorkspaceName *string             `json:"workspaceName,omitempty"`
	IsActive      bool                `json:"isActive"`
	CreatedAt     time.Time           `json:"createdAt"`
}

// Validate checks if the assignment data is valid for creation.
//
// Each scope carries exactly its own target, as the database's
// chk_scope_target_consistency constraint requires: PUBLIC carries neither id,
// TENANT only a tenant ID, WORKSPACE only a workspace ID (its tenant comes from
// the workspace). Rejecting the extra id here returns a validation error instead
// of letting the insert fail on the constraint.
//
// Only call it on an assignment being created: FindAssignmentsByKey fills TenantID
// on WORKSPACE rows from the workspace's tenant for display.
func (a *SystemInjectableAssignment) Validate() error {
	if a.InjectableKey == "" {
		return ErrRequiredField
	}
	if !a.ScopeType.IsValid() {
		return ErrInvalidScopeType
	}

	switch a.ScopeType {
	case InjectableScopeTenant:
		if a.TenantID == nil {
			return ErrTenantIDRequired
		}
		if a.WorkspaceID != nil {
			return ErrWorkspaceIDNotAllowedForTenantScope
		}
	case InjectableScopeWorkspace:
		if a.WorkspaceID == nil {
			return ErrWorkspaceIDRequired
		}
		if a.TenantID != nil {
			return ErrTenantIDNotAllowedForWorkspaceScope
		}
	case InjectableScopePublic:
		if a.TenantID != nil || a.WorkspaceID != nil {
			return ErrTargetNotAllowedForPublicScope
		}
	}

	return nil
}
