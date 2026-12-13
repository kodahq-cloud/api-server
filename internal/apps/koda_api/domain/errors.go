package domain

import platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"

// Re-export shared platform errors for Koda API convenience.
var (
	ErrInternalServer     = platformdomain.ErrInternalServer
	ErrInvalidInput       = platformdomain.ErrInvalidInput
	ErrNotFound           = platformdomain.ErrNotFound
	ErrUnauthorized       = platformdomain.ErrUnauthorized
	ErrForbidden          = platformdomain.ErrForbidden
	ErrWorkspaceExpired   = platformdomain.ErrWorkspaceExpired
	ErrWorkspaceNotFound  = platformdomain.ErrWorkspaceNotFound
	ErrUserNotFound       = platformdomain.ErrUserNotFound
	ErrConflict           = platformdomain.ErrConflict
	ErrInvitationExpired  = platformdomain.ErrInvitationExpired
	ErrInvalidCredentials = platformdomain.ErrInvalidCredentials
)
