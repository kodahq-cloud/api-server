package domain

import "time"

// Activity retention windows. History older than the window is never returned and is purged by a background job.
const (
	ActivityRetentionPro  = 60 * 24 * time.Hour
	ActivityRetentionFree = 7 * 24 * time.Hour
)

// Limits applied when accepting client-supplied activity entries.
const (
	MaxActivitiesPerPush     = 100
	MaxActivityDetailsBytes  = 64 * 1024
	MaxActivityNameBytes     = 4 * 1024
	DefaultActivityPageLimit = 200
	MaxActivityPageLimit     = 500
)

// ActivityRetention returns how long activity history is kept for a workspace type.
func ActivityRetention(t WorkspaceType) time.Duration {
	if t == WorkspaceTypePro {
		return ActivityRetentionPro
	}
	return ActivityRetentionFree
}

type ActivityEntityType string

const (
	ActivityEntityRequest     ActivityEntityType = "request"
	ActivityEntityFolder      ActivityEntityType = "folder"
	ActivityEntityEnvironment ActivityEntityType = "environment"
	ActivityEntityCollection  ActivityEntityType = "collection"
)

func (t ActivityEntityType) Valid() bool {
	switch t {
	case ActivityEntityRequest, ActivityEntityFolder, ActivityEntityEnvironment, ActivityEntityCollection:
		return true
	}
	return false
}

type ActivityAction string

const (
	ActivityActionCreated  ActivityAction = "created"
	ActivityActionUpdated  ActivityAction = "updated"
	ActivityActionDeleted  ActivityAction = "deleted"
	ActivityActionImported ActivityAction = "imported"
)

func (a ActivityAction) Valid() bool {
	switch a {
	case ActivityActionCreated, ActivityActionUpdated, ActivityActionDeleted, ActivityActionImported:
		return true
	}
	return false
}

// ProjectActivity is one entry of a project's activity history.
// EntityName and Details are encrypted client-side with the workspace DEK; the server stores them opaquely.
type ProjectActivity struct {
	ID          string             `db:"id" json:"id"`
	WorkspaceID string             `db:"workspace_id" json:"workspace_id"`
	ProjectID   string             `db:"project_id" json:"project_id"`
	EntityType  ActivityEntityType `db:"entity_type" json:"entity_type"`
	EntityID    string             `db:"entity_id" json:"entity_id"`
	Action      ActivityAction     `db:"action" json:"action"`
	EntityName  string             `db:"entity_name" json:"entity_name"`
	Details     string             `db:"details" json:"details"`
	ActorID     string             `db:"actor_id" json:"actor_id"`
	ActorName   string             `db:"actor_name" json:"actor_name"`
	OccurredAt  time.Time          `db:"occurred_at" json:"occurred_at"`
	CreatedAt   time.Time          `db:"created_at" json:"created_at"`
}

// ActivityCursor is a position in the (created_at, id) ordering used for pulling history.
type ActivityCursor struct {
	CreatedAt time.Time
	ID        string
}

// ActivityPage is one page of pulled activity entries.
type ActivityPage struct {
	Activities []*ProjectActivity
	NextCursor string
	HasMore    bool
}
