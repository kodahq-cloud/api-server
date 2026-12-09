package domain

import (
	"net/http"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

var (
	ErrUserNotFound       = utils.NewAppError(http.StatusNotFound, "user not found")
	ErrWorkspaceNotFound  = utils.NewAppError(http.StatusNotFound, "workspace not found")
	ErrNotFound           = utils.NewAppError(http.StatusNotFound, "resource not found")
	ErrUserAlreadyExists  = utils.NewAppError(http.StatusConflict, "user with this email already exists")
	ErrInvalidInput       = utils.NewAppError(http.StatusBadRequest, "invalid input data")
	ErrInvalidCredentials = utils.NewAppError(http.StatusUnauthorized, "invalid email or password")
	ErrUnauthorized        = utils.NewAppError(http.StatusUnauthorized, "unauthorized access")
	ErrInternalServer     = utils.NewAppError(http.StatusInternalServerError, "internal server error")
	ErrOTPExpired          = utils.NewAppError(http.StatusBadRequest, "OTP code has expired")
	ErrOTPInvalid          = utils.NewAppError(http.StatusBadRequest, "invalid OTP code")
	ErrOTPTooFrequent      = utils.NewAppError(http.StatusTooManyRequests, "OTP requests are too frequent, please wait a moment")
	ErrAccountLocked       = utils.NewAppError(http.StatusForbidden, "account is temporarily locked")
	ErrEmailNotVerified    = utils.NewAppError(http.StatusForbidden, "email not verified, an OTP code has been sent to your email")
	ErrInvalidRefreshToken = utils.NewAppError(http.StatusUnauthorized, "invalid or expired refresh token")
	ErrSeatsLimitReached   = utils.NewAppError(http.StatusBadRequest, "workspace seats limit reached")
	ErrInvoiceNotFound     = utils.NewAppError(http.StatusNotFound, "invoice not found")
	ErrInvoiceAlreadyPaid  = utils.NewAppError(http.StatusBadRequest, "invoice already paid")
	ErrWorkspaceExpired          = utils.NewAppError(http.StatusForbidden, "workspace subscription has expired")
	ErrUserSubscriptionExpired   = utils.NewAppError(http.StatusForbidden, "user Pro subscription has expired")
	ErrProSubscriptionRequired   = utils.NewAppError(http.StatusForbidden, "Pro subscription is required for this action")
	ErrCannotDeleteDefaultWS     = utils.NewAppError(http.StatusBadRequest, "default workspace cannot be deleted")
	ErrInvalidInvoiceType        = utils.NewAppError(http.StatusBadRequest, "invalid invoice type for current subscription status")
	ErrConflict            = utils.NewAppError(http.StatusConflict, "resource conflict")
	ErrForbidden           = utils.NewAppError(http.StatusForbidden, "forbidden")
	ErrInvitationExpired   = utils.NewAppError(http.StatusBadRequest, "invitation has expired (48 hours limit)")
)
