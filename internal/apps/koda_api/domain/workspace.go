package domain

import "time"

type WorkspaceStatus string

const (
	WorkspaceStatusActive   WorkspaceStatus = "active"
	WorkspaceStatusPending  WorkspaceStatus = "pending"
	WorkspaceStatusInactive WorkspaceStatus = "inactive"
	WorkspaceStatusExpired  WorkspaceStatus = "expired"
	WorkspaceStatusDeleted  WorkspaceStatus = "deleted"
)

type WorkspaceType string

const (
	WorkspaceTypeFree WorkspaceType = "free"
	WorkspaceTypePro  WorkspaceType = "pro"
)

type WorkspaceRole string

const (
	WorkspaceRoleOwner  WorkspaceRole = "owner"
	WorkspaceRoleAdmin  WorkspaceRole = "admin"
	WorkspaceRoleMember WorkspaceRole = "member"
)

// Workspace entity
type Workspace struct {
	ID                 string          `db:"id" json:"id"`
	Name               string          `db:"name" json:"name"`
	Type               WorkspaceType   `db:"type" json:"type"`
	Seats              int             `db:"seats" json:"seats"`
	CurrentPeriodStart *time.Time      `db:"current_period_start" json:"current_period_start,omitempty"`
	SubscriptionEndAt  *time.Time      `db:"subscription_end_at" json:"subscription_end_at,omitempty"`
	Status             WorkspaceStatus `db:"status" json:"status"`
	DeletedAt          *time.Time      `db:"deleted_at" json:"deleted_at,omitempty"`
	CreatedAt          time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt          time.Time       `db:"updated_at" json:"updated_at"`
}

// IsExpired checks if a pro workspace subscription has expired
func (w *Workspace) IsExpired() bool {
	if w.Type == WorkspaceTypeFree {
		return false
	}
	if w.SubscriptionEndAt == nil {
		return false
	}
	return time.Now().UTC().After(*w.SubscriptionEndAt)
}

// EnsureWritable returns ErrWorkspaceExpired when the workspace is read-only because its subscription expired
func (w *Workspace) EnsureWritable() error {
	if w.IsExpired() {
		return ErrWorkspaceExpired
	}
	return nil
}

// WorkspaceUser entity
type WorkspaceUser struct {
	ID           string          `db:"id" json:"id"`
	WorkspaceID  string          `db:"workspace_id" json:"workspace_id"`
	UserID       string          `db:"user_id" json:"user_id"`
	Role         WorkspaceRole   `db:"role" json:"role"`
	InviteKey    string          `db:"invite_key" json:"invite_key,omitempty"`
	DEKEncrypted string          `db:"dek_encrypted" json:"dek_encrypted"`
	Status       WorkspaceStatus `db:"status" json:"status"`
	CreatedAt    time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time       `db:"updated_at" json:"updated_at"`
}

// WorkspaceWithUser details for responses
type WorkspaceWithUser struct {
	Workspace
	Role         WorkspaceRole   `json:"role"`
	DEKEncrypted string          `json:"dek_encrypted"`
	MemberStatus WorkspaceStatus `json:"member_status"`
}

const InvitationExpiryDuration = 48 * time.Hour

// TeamMember represents a workspace member along with accessible projects
type TeamMember struct {
	ID            string          `db:"id" json:"id"`
	UserID        string          `db:"user_id" json:"user_id"`
	Name          string          `db:"name" json:"name"`
	Email         string          `db:"email" json:"email"`
	Role          WorkspaceRole   `db:"role" json:"role"`
	Status        WorkspaceStatus `db:"status" json:"status"`
	Projects      []string        `json:"projects"`
	ExpiresAtUnix int64           `json:"expires_at_unix,omitempty"`
	IsExpired     bool            `json:"is_expired"`
}

// WorkspaceTeamsResponse contains workspace details and team members
type WorkspaceTeamsResponse struct {
	WorkspaceID        string         `json:"workspace_id"`
	WorkspaceName      string         `json:"workspace_name"`
	Type               WorkspaceType  `json:"type"`
	SeatsLimit         int            `json:"seats_limit"`
	SeatsUsed          int            `json:"seats_used"`
	CurrentPeriodStart *time.Time     `json:"current_period_start,omitempty"`
	SubscriptionEndAt  *time.Time     `json:"subscription_end_at,omitempty"`
	IsExpired          bool           `json:"is_expired"`
	Members            []*TeamMember  `json:"members"`
}

// WorkspaceInvitation represents a pending workspace invite for a user
type WorkspaceInvitation struct {
	ID            string          `db:"id" json:"id"`
	WorkspaceID   string          `db:"workspace_id" json:"workspace_id"`
	WorkspaceName string          `db:"workspace_name" json:"workspace_name"`
	InviterName   string          `db:"inviter_name" json:"inviter_name"`
	Role          WorkspaceRole   `db:"role" json:"role"`
	DEKEncrypted  string          `db:"dek_encrypted" json:"dek_encrypted"`
	InviteKey     string          `db:"invite_key" json:"invite_key,omitempty"`
	CreatedAt     time.Time       `db:"created_at" json:"created_at"`
	ExpiresAtUnix int64           `json:"expires_at_unix,omitempty"`
	IsExpired     bool            `json:"is_expired"`
}

// ResourceAccessItem represents a member's access rule for a workspace resource
// (e.g., folder, connection, host, project).
type ResourceAccessItem struct {
	ResourceType string `db:"resource_type" json:"resource_type"`
	ResourceID   string `db:"resource_id" json:"resource_id"`
	HasAccess    bool   `db:"has_access" json:"has_access"`
	Role         string `db:"role" json:"role"`
}

// UserResourceAccessResult contains a member's resource ACLs plus whether caller can manage them.
type UserResourceAccessResult struct {
	WorkspaceID  string                `json:"workspace_id"`
	TargetUserID string                `json:"target_user_id"`
	Items        []*ResourceAccessItem `json:"items"`
	CanManage    bool                  `json:"can_manage"`
}
