package domain

import (
	"context"
	"strings"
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
	Product   string    `json:"product,omitempty"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiredAt time.Time `json:"expired_at"`
}

// EffectiveProduct returns the normalized product bound to the token, defaulting to ProductAPI for legacy tokens.
func (p *TokenPayload) EffectiveProduct() string {
	if p == nil || strings.TrimSpace(p.Product) == "" {
		return ProductAPI
	}
	return NormalizeProduct(p.Product)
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

// ProductMetadataKey is the gRPC/HTTP header used to scope requests by Koda product.
const ProductMetadataKey = "x-koda-product"

type productContextKey struct{}

// ProductContextKey is the context key used for storing the normalized product code.
var ProductContextKey = productContextKey{}

// WithProduct returns a context carrying the normalized Koda product code.
func WithProduct(ctx context.Context, product string) context.Context {
	return context.WithValue(ctx, ProductContextKey, NormalizeProduct(product))
}

// ProductFromContext extracts the normalized Koda product code from context, defaulting to ProductAPI.
func ProductFromContext(ctx context.Context) string {
	if ctx == nil {
		return ProductAPI
	}
	if v, ok := ctx.Value(ProductContextKey).(string); ok && strings.TrimSpace(v) != "" {
		return NormalizeProduct(v)
	}
	return ProductAPI
}

const (
	OAuthProviderGoogle = "google"
	OAuthProviderGitHub = "github"

	DeviceApprovalStatusPending   = "pending"
	DeviceApprovalStatusApproved  = "approved"
	DeviceApprovalStatusRejected  = "rejected"
	DeviceApprovalStatusCompleted = "completed"
	DeviceApprovalStatusExpired   = "expired"
)

// OAuthIdentity represents a linked external OAuth identity for a user.
type OAuthIdentity struct {
	ID               string    `db:"id" json:"id"`
	UserID           string    `db:"user_id" json:"user_id"`
	Provider         string    `db:"provider" json:"provider"`
	ProviderUserID   string    `db:"provider_user_id" json:"provider_user_id"`
	ProviderEmail    string    `db:"provider_email" json:"provider_email"`
	ProviderUsername string    `db:"provider_username" json:"provider_username"`
	CreatedAt        time.Time `db:"created_at" json:"created_at"`
}

// OAuthConfigResponse describes provider parameters needed by clients to start PKCE OAuth.
type OAuthConfigResponse struct {
	Provider string `json:"provider"`
	ClientID string `json:"client_id"`
	AuthURL  string `json:"auth_url"`
	Scopes   string `json:"scopes"`
}

// OAuthLoginRequest carries the OAuth authorization code + PKCE verifier (or native mobile ID token) from client.
type OAuthLoginRequest struct {
	Provider     string `json:"provider"`
	Code         string `json:"code"`
	CodeVerifier string `json:"code_verifier"`
	RedirectURI  string `json:"redirect_uri"`
	DeviceName   string `json:"device_name"`
	IDToken      string `json:"id_token"`
	IPAddress    string `json:"ip_address"`
	UserAgent    string `json:"user_agent"`
}

// OAuthLoginResponse returns user, session tokens, and whether this is a newly created account.
type OAuthLoginResponse struct {
	AccessToken  string        `json:"access_token"`
	RefreshToken string        `json:"refresh_token"`
	User         *UserResponse `json:"user"`
	IsNewUser    bool          `json:"is_new_user"`
}

// DeviceApprovalRequest represents an ephemeral E2EE key transfer request between devices.
type DeviceApprovalRequest struct {
	ID               string    `db:"id" json:"id"`
	UserID           string    `db:"user_id" json:"user_id"`
	DeviceName       string    `db:"device_name" json:"device_name"`
	TempPublicKey    string    `db:"temp_public_key" json:"temp_public_key"`
	VerificationCode string    `db:"verification_code" json:"verification_code"`
	Status           string    `db:"status" json:"status"`
	EncryptedPayload string    `db:"encrypted_payload" json:"encrypted_payload"`
	CreatedAt        time.Time `db:"created_at" json:"created_at"`
	ExpiresAt        time.Time `db:"expires_at" json:"expires_at"`
}
