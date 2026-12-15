package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

// SessionValidator verifies that a decoded token payload still corresponds to an active, non-revoked session.
type SessionValidator func(ctx context.Context, payload *domain.TokenPayload) error

// AuthService defines driving/primary port for authentication business logic
type AuthService interface {
	Register(ctx context.Context, req domain.RegisterRequest) (*domain.UserResponse, error)
	Login(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error)
	Logout(ctx context.Context, tokenID string) error
	RefreshToken(ctx context.Context, req domain.RefreshTokenRequest) (*domain.RefreshTokenResponse, error)
	VerifyOTP(ctx context.Context, req domain.VerifyOTPRequest) error
	ResendOTP(ctx context.Context, req domain.ResendOTPRequest) error
	ForgotPassword(ctx context.Context, req domain.ForgotPasswordRequest) error
	ResetPassword(ctx context.Context, req domain.ResetPasswordRequest) error
	UpdateProfile(ctx context.Context, userID, name, timezone, language, theme string) (*domain.UserResponse, error)
	RequestChangeEmail(ctx context.Context, userID, newEmail string) error
	VerifyChangeEmail(ctx context.Context, userID, newEmail, otp string) (*domain.UserResponse, error)
	ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error
	ListSessions(ctx context.Context, userID, currentTokenID string) ([]*domain.UserSessionResponse, error)
	RevokeSession(ctx context.Context, userID, sessionID string) error
	RevokeAllOtherSessions(ctx context.Context, userID, currentTokenID string) error
	DowngradeToFree(ctx context.Context, userID string) (*domain.UserResponse, error)
	SetupEncryptionKeys(ctx context.Context, userID, publicKey, encryptedPrivateKey string) (*domain.UserResponse, error)
	VerifyPassword(ctx context.Context, userID, password string) (bool, error)
	SetPassword(ctx context.Context, userID, newPassword string) error
	GetOAuthConfig(ctx context.Context, provider string) (*domain.OAuthConfigResponse, error)
	OAuthLogin(ctx context.Context, req domain.OAuthLoginRequest) (*domain.OAuthLoginResponse, error)
	ListLinkedIdentities(ctx context.Context, userID string) ([]*domain.OAuthIdentity, bool, error)
	LinkOAuthIdentity(ctx context.Context, userID string, req domain.OAuthLoginRequest) (*domain.OAuthIdentity, error)
	UnlinkOAuthIdentity(ctx context.Context, userID, provider string) error
	CreateDeviceApproval(ctx context.Context, userID, tempPublicKey, deviceName string) (*domain.DeviceApprovalRequest, error)
	ListPendingDeviceApprovals(ctx context.Context, userID string) ([]*domain.DeviceApprovalRequest, error)
	ApproveDevice(ctx context.Context, userID, requestID, encryptedPayload string) error
	RejectDeviceApproval(ctx context.Context, userID, requestID string) error
	GetDeviceApprovalStatus(ctx context.Context, userID, requestID string) (*domain.DeviceApprovalRequest, error)
}

// UserIdentityRepository defines storage for linked OAuth identities.
type UserIdentityRepository interface {
	Create(ctx context.Context, identity *domain.OAuthIdentity) error
	FindByProvider(ctx context.Context, provider, providerUserID string) (*domain.OAuthIdentity, error)
	ListByUserID(ctx context.Context, userID string) ([]*domain.OAuthIdentity, error)
	DeleteByUserAndProvider(ctx context.Context, userID, provider string) error
}

// DeviceApprovalRepository defines storage for ephemeral device-to-device key approval requests.
type DeviceApprovalRepository interface {
	Create(ctx context.Context, req *domain.DeviceApprovalRequest) error
	FindByID(ctx context.Context, id string) (*domain.DeviceApprovalRequest, error)
	ListPendingByUserID(ctx context.Context, userID string) ([]*domain.DeviceApprovalRequest, error)
	UpdateStatusAndPayload(ctx context.Context, id, userID, status, encryptedPayload string) error
}
