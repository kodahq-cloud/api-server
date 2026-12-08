package domain

import "time"

type ProjectStatus string

const (
	ProjectStatusActive   ProjectStatus = "active"
	ProjectStatusInactive ProjectStatus = "in_active"
	ProjectStatusDeleted  ProjectStatus = "deleted"
)

type ProjectRole string

const (
	ProjectRoleOwner    ProjectRole = "owner"
	ProjectRoleAdmin    ProjectRole = "admin"
	ProjectRoleMember   ProjectRole = "member"
	ProjectRoleReadOnly ProjectRole = "read_only"
)

// Project entity
type Project struct {
	ID          string        `db:"id" json:"id"`
	WorkspaceID string        `db:"workspace_id" json:"workspace_id"`
	Name        string        `db:"name" json:"name"`
	Description string        `db:"description" json:"description"`
	Status      ProjectStatus `db:"status" json:"status"`
	CreatedAt   time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time     `db:"updated_at" json:"updated_at"`
}

// ProjectUser entity
type ProjectUser struct {
	ID        string      `db:"id" json:"id"`
	ProjectID string      `db:"project_id" json:"project_id"`
	UserID    string      `db:"user_id" json:"user_id"`
	Role      ProjectRole `db:"role" json:"role"`
	CreatedAt time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt time.Time   `db:"updated_at" json:"updated_at"`
}

// ProjectWithRole entity for response
type ProjectWithRole struct {
	ID          string        `db:"id" json:"id"`
	WorkspaceID string        `db:"workspace_id" json:"workspace_id"`
	Name        string        `db:"name" json:"name"`
	Description string        `db:"description" json:"description"`
	Role        ProjectRole   `db:"role" json:"role"`
	Status      ProjectStatus `db:"status" json:"status"`
	CreatedAt   time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time     `db:"updated_at" json:"updated_at"`
}

// MemberProjectAccess represents a project and the user's access status & role within it
type MemberProjectAccess struct {
	ProjectID          string      `json:"project_id"`
	ProjectName        string      `json:"project_name"`
	ProjectDescription string      `json:"project_description"`
	HasAccess          bool        `json:"has_access"`
	Role               ProjectRole `json:"role"`
	CanManage          bool        `json:"can_manage"`
}

// ProjectAccessAssignment input payload for setting user's project access
type ProjectAccessAssignment struct {
	ProjectID string      `json:"project_id"`
	HasAccess bool        `json:"has_access"`
	Role      ProjectRole `json:"role"`
}

// UserProjectAccessResult for response
type UserProjectAccessResult struct {
	TargetUserID   string                 `json:"target_user_id"`
	TargetUserName string                 `json:"target_user_name"`
	TargetUserRole string                 `json:"target_user_role"`
	Projects       []*MemberProjectAccess `json:"projects"`
	CanManage      bool                   `json:"can_manage"`
}

// ProjectMemberDetail represents a workspace member and their access status/role in a specific project
type ProjectMemberDetail struct {
	UserID        string        `json:"user_id"`
	Name          string        `json:"name"`
	Email         string        `json:"email"`
	WorkspaceRole WorkspaceRole `json:"workspace_role"`
	HasAccess     bool          `json:"has_access"`
	ProjectRole   ProjectRole   `json:"project_role"`
	CanManage     bool          `json:"can_manage"`
}

// ProjectMemberAssignment input payload for updating a member's access in a project
type ProjectMemberAssignment struct {
	UserID    string      `json:"user_id"`
	HasAccess bool        `json:"has_access"`
	Role      ProjectRole `json:"role"`
}

// ProjectMembersResult response payload for project members
type ProjectMembersResult struct {
	ProjectID   string                 `json:"project_id"`
	ProjectName string                 `json:"project_name"`
	CanManage   bool                   `json:"can_manage"`
	Members     []*ProjectMemberDetail `json:"members"`
}

// Environment entity
type Environment struct {
	ID        string              `db:"id" json:"id"`
	ProjectID string              `db:"project_id" json:"project_id"`
	Name      string              `db:"name" json:"name"`
	Color     string              `db:"color" json:"color"`
	Values    []*EnvironmentValue `json:"values"`
	CreatedAt time.Time           `db:"created_at" json:"created_at"`
	UpdatedAt time.Time           `db:"updated_at" json:"updated_at"`
}

// EnvironmentValue entity
type EnvironmentValue struct {
	ID        string    `db:"id" json:"id"`
	EnvID     string    `db:"env_id" json:"env_id"`
	Name      string    `db:"name" json:"name"`
	Value     string    `db:"value" json:"value"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// Folder entity
type Folder struct {
	ID        string    `db:"id" json:"id"`
	ParentID  *string   `db:"parent_id" json:"parent_id,omitempty"`
	ProjectID string    `db:"project_id" json:"project_id"`
	Name      string    `db:"name" json:"name"`
	Sort      int       `db:"sort" json:"sort"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// RequestType defines the type of API request
type RequestType string

const (
	RequestTypeRest      RequestType = "rest"
	RequestTypeGraphQL   RequestType = "graphql"
	RequestTypeGRPC      RequestType = "grpc"
	RequestTypeWebSocket RequestType = "websocket"
)

// Request entity
type Request struct {
	ID        string      `db:"id" json:"id"`
	FolderID  *string     `db:"folder_id" json:"folder_id,omitempty"`
	ProjectID string      `db:"project_id" json:"project_id"`
	Name      string      `db:"name" json:"name"`
	Type      RequestType `db:"type" json:"type"`
	Config    *string     `db:"config" json:"config,omitempty"`
	Sort      int         `db:"sort" json:"sort"`
	CreatedAt time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt time.Time   `db:"updated_at" json:"updated_at"`
}

type TestSuite struct {
	ID        string    `db:"id" json:"id"`
	ProjectID string    `db:"project_id" json:"project_id"`
	Name      string    `db:"name" json:"name"`
	Config    *string   `db:"config" json:"config,omitempty"`
	Sort      int       `db:"sort" json:"sort"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}



