package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/domain"
)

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
}
