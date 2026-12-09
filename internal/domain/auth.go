package domain

import (
	"context"
	"time"
)

// RegisterRequest DTO
type RegisterRequest struct {
	Name                string `json:"name" validate:"required,min=2,max=100"`
	Email               string `json:"email" validate:"required,email"`
	Password            string `json:"password" validate:"required,min=6"`
	PublicKey           string `json:"public_key"`
	EncryptedPrivateKey string `json:"encrypted_private_key"`
}

// CreateUserRequest is an alias for backward compatibility
type CreateUserRequest = RegisterRequest

// VerifyOTPRequest DTO
type VerifyOTPRequest struct {
	Email string `json:"email" validate:"required,email"`
	OTP   string `json:"otp" validate:"required,len=6,numeric"`
}

// ResendOTPRequest DTO
type ResendOTPRequest struct {
	Email string `json:"email" validate:"required,email"`
}

// ForgotPasswordRequest DTO
type ForgotPasswordRequest struct {
	Email string `json:"email" validate:"required,email"`
}

// ResetPasswordRequest DTO
type ResetPasswordRequest struct {
	Email               string `json:"email" validate:"required,email"`
	OTP                 string `json:"otp" validate:"required,len=6,numeric"`
	NewPassword         string `json:"new_password" validate:"required,min=6"`
	EncryptedPrivateKey string `json:"encrypted_private_key"`
	PublicKey           string `json:"public_key"`
}

// LoginRequest DTO
type LoginRequest struct {
	Email      string `json:"email" validate:"required,email"`
	Password   string `json:"password" validate:"required"`
	PublicKey  string `json:"public_key"`
	DeviceName string `json:"device_name"`
	IPAddress  string `json:"ip_address"`
	UserAgent  string `json:"user_agent"`
}

// LoginResponse DTO
type LoginResponse struct {
	AccessToken  string        `json:"access_token"`
	RefreshToken string        `json:"refresh_token"`
	User         *UserResponse `json:"user"`
}

// RefreshTokenRequest DTO
type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// RefreshTokenResponse DTO
type RefreshTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// TokenPayload represents the payload data inside a PASETO token
type TokenPayload struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Role      string    `json:"role,omitempty"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiredAt time.Time `json:"expired_at"`
}

// Valid checks if the token payload is valid and not expired
func (p *TokenPayload) Valid() error {
	if time.Now().UTC().After(p.ExpiredAt) {
		return ErrUnauthorized
	}
	return nil
}

type authPayloadKey struct{}

// AuthorizationPayloadKey is the context key used for storing TokenPayload
var AuthorizationPayloadKey = authPayloadKey{}

// GetAuthPayload extracts TokenPayload from context if present
func GetAuthPayload(ctx context.Context) (*TokenPayload, bool) {
	payload, ok := ctx.Value(AuthorizationPayloadKey).(*TokenPayload)
	return payload, ok && payload != nil
}
