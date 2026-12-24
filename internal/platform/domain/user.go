package domain

import (
	"strings"
	"time"
)

const (
	UserStatusActive     = "active"
	UserStatusInvitation = "invitation"
	UserStatusBanned     = "banned"

	SubscriptionPlanFree = "free"
	SubscriptionPlanPro  = "pro"
)

// ProductSubscription is the lightweight per-product subscription payload exposed in User responses.
type ProductSubscription struct {
	Plan               string     `json:"plan"`
	CurrentPeriodStart *time.Time `json:"current_period_start,omitempty"`
	SubscriptionEndAt  *time.Time `json:"subscription_end_at,omitempty"`
}

// UserSubscription stores per-product subscription state (e.g. "api", "db", "term").
type UserSubscription struct {
	ID                 string     `db:"id" json:"id"`
	UserID             string     `db:"user_id" json:"user_id"`
	Product            string     `db:"product" json:"product"`
	Plan               string     `db:"plan" json:"plan"`
	CurrentPeriodStart *time.Time `db:"current_period_start" json:"current_period_start,omitempty"`
	SubscriptionEndAt  *time.Time `db:"subscription_end_at" json:"subscription_end_at,omitempty"`
	CreatedAt          time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt          time.Time  `db:"updated_at" json:"updated_at"`
}

// User entity
type User struct {
	ID                  string    `db:"id" json:"id"`
	Name                string    `db:"name" json:"name"`
	Email               string    `db:"email" json:"email"`
	EmailVerified       bool      `db:"email_verified" json:"email_verified"`
	Password            string    `db:"password" json:"-"`
	PublicKey           string    `db:"public_key" json:"public_key"`
	EncryptedPrivateKey string    `db:"encrypted_private_key" json:"encrypted_private_key"`
	Status              string     `db:"status" json:"status"`
	BannedUntil         *time.Time `db:"banned_until" json:"banned_until,omitempty"`
	BanReason           string     `db:"ban_reason" json:"ban_reason,omitempty"`
	Timezone            string     `db:"timezone" json:"timezone"`
	Language            string     `db:"language" json:"language"`
	Theme               string     `db:"theme" json:"theme"`
	Plan                 string     `db:"plan" json:"plan"`
	CurrentPeriodStart   *time.Time `db:"current_period_start" json:"current_period_start,omitempty"`
	SubscriptionEndAt    *time.Time `db:"subscription_end_at" json:"subscription_end_at,omitempty"`
	DBPlan               string                          `db:"-" json:"db_plan"`
	DBCurrentPeriodStart *time.Time                      `db:"-" json:"db_current_period_start,omitempty"`
	DBSubscriptionEndAt  *time.Time                      `db:"-" json:"db_subscription_end_at,omitempty"`
	Subscriptions        map[string]*ProductSubscription `db:"-" json:"subscriptions,omitempty"`
	CreatedAt            time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt           time.Time  `db:"updated_at" json:"updated_at"`
}

// IsPro reports whether the user is on the Pro plan (even if currently expired).
func (u *User) IsPro() bool {
	if u == nil {
		return false
	}
	return strings.EqualFold(u.Plan, SubscriptionPlanPro)
}

// IsSubscriptionExpired reports whether a Pro user's subscription has passed its end timestamp.
func (u *User) IsSubscriptionExpired() bool {
	if !u.IsPro() || u.SubscriptionEndAt == nil {
		return false
	}
	return time.Now().UTC().After(*u.SubscriptionEndAt)
}

// IsProActive reports whether the user has an active (non-expired) Pro subscription.
func (u *User) IsProActive() bool {
	return u.IsPro() && !u.IsSubscriptionExpired()
}

// EnsureProActive returns an error if the user is not an active Pro subscriber.
func (u *User) EnsureProActive() error {
	if !u.IsPro() {
		return ErrProSubscriptionRequired
	}
	if u.IsSubscriptionExpired() {
		return ErrUserSubscriptionExpired
	}
	return nil
}

// UserResponse DTO
type UserResponse struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Email               string    `json:"email"`
	EmailVerified       bool      `json:"email_verified"`
	PublicKey           string    `json:"public_key"`
	EncryptedPrivateKey string    `json:"encrypted_private_key,omitempty"`
	Status              string     `json:"status"`
	BannedUntil         *time.Time `json:"banned_until,omitempty"`
	BanReason           string     `json:"ban_reason,omitempty"`
	Timezone            string     `json:"timezone"`
	Language            string     `json:"language"`
	Theme               string     `json:"theme"`
	Plan                 string     `json:"plan"`
	CurrentPeriodStart   *time.Time `json:"current_period_start,omitempty"`
	SubscriptionEndAt    *time.Time `json:"subscription_end_at,omitempty"`
	DBPlan               string                          `json:"db_plan"`
	DBCurrentPeriodStart *time.Time                      `json:"db_current_period_start,omitempty"`
	DBSubscriptionEndAt  *time.Time                      `json:"db_subscription_end_at,omitempty"`
	Subscriptions        map[string]*ProductSubscription `json:"subscriptions,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	HasPassword         bool       `json:"has_password"`
}

func (u *User) ToResponse() *UserResponse {
	tz := u.Timezone
	if tz == "" {
		tz = "UTC"
	}
	lang := u.Language
	if lang == "" {
		lang = "en"
	}
	theme := u.Theme
	if theme == "" {
		theme = "system"
	}
	plan := u.Plan
	if plan == "" {
		plan = SubscriptionPlanFree
	}
	dbPlan := u.DBPlan
	if dbPlan == "" {
		dbPlan = SubscriptionPlanFree
	}
	subs := u.Subscriptions
	if len(subs) == 0 {
		subs = map[string]*ProductSubscription{
			ProductAPI: {
				Plan:               plan,
				CurrentPeriodStart: u.CurrentPeriodStart,
				SubscriptionEndAt:  u.SubscriptionEndAt,
			},
		}
		if u.DBPlan != "" || u.DBSubscriptionEndAt != nil || u.DBCurrentPeriodStart != nil {
			subs[ProductDB] = &ProductSubscription{
				Plan:               dbPlan,
				CurrentPeriodStart: u.DBCurrentPeriodStart,
				SubscriptionEndAt:  u.DBSubscriptionEndAt,
			}
		}
	}
	return &UserResponse{
		ID:                   u.ID,
		Name:                 u.Name,
		Email:                u.Email,
		EmailVerified:        u.EmailVerified,
		PublicKey:            u.PublicKey,
		EncryptedPrivateKey:  u.EncryptedPrivateKey,
		Status:               u.Status,
		BannedUntil:          u.BannedUntil,
		BanReason:            u.BanReason,
		Timezone:             tz,
		Language:             lang,
		Theme:                theme,
		Plan:                 plan,
		CurrentPeriodStart:   u.CurrentPeriodStart,
		SubscriptionEndAt:    u.SubscriptionEndAt,
		DBPlan:               dbPlan,
		DBCurrentPeriodStart: u.DBCurrentPeriodStart,
		DBSubscriptionEndAt:  u.DBSubscriptionEndAt,
		Subscriptions:        subs,
		CreatedAt:            u.CreatedAt,
		HasPassword:          strings.TrimSpace(u.Password) != "",
	}
}
