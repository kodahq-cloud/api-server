package domain

import "time"

type Admin struct {
	ID          string     `db:"id" json:"id"`
	Name        string     `db:"name" json:"name"`
	Email       string     `db:"email" json:"email"`
	Password    string     `db:"password" json:"-"`
	Role        string     `db:"role" json:"role"`
	IsActive    bool       `db:"is_active" json:"is_active"`
	LastLoginAt *time.Time `db:"last_login_at" json:"last_login_at,omitempty"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
}

type AdminLoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type AdminLoginResponse struct {
	AccessToken string `json:"access_token"`
	Admin       Admin  `json:"admin"`
}

type AdminUserSummary struct {
	ID                 string     `db:"id" json:"id"`
	Name               string     `db:"name" json:"name"`
	Email              string     `db:"email" json:"email"`
	EmailVerified      bool       `db:"email_verified" json:"email_verified"`
	Status             string     `db:"status" json:"status"`
	Plan               string     `db:"plan" json:"plan"`
	CurrentPeriodStart *time.Time `db:"current_period_start" json:"current_period_start,omitempty"`
	SubscriptionEndAt  *time.Time `db:"subscription_end_at" json:"subscription_end_at,omitempty"`
	CreatedAt          time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt          time.Time  `db:"updated_at" json:"updated_at"`
}

type AdminUserListFilter struct {
	Page   int
	Limit  int
	Search string
	Plan   string
	Status string
}

type AdminUserListResponse struct {
	Users []AdminUserSummary `json:"users"`
	Total int64              `json:"total"`
	Page  int                `json:"page"`
	Limit int                `json:"limit"`
}

type AdminUserDetailResponse struct {
	User       AdminUserSummary `json:"user"`
	Workspaces []Workspace      `json:"workspaces"`
	Invoices   []Invoice        `json:"invoices"`
}

type DashboardSummary struct {
	TotalUsers int64 `db:"total_users" json:"total_users"`
	ProUsers   int64 `db:"pro_users" json:"pro_users"`
	FreeUsers  int64 `db:"free_users" json:"free_users"`
}

type DashboardDailyPoint struct {
	Date    string  `db:"date" json:"date"`
	Count   int64   `db:"count" json:"count"`
	Revenue float64 `db:"revenue" json:"revenue,omitempty"`
}

type AdminDashboardResponse struct {
	StartDate     string                `json:"start_date"`
	EndDate       string                `json:"end_date"`
	Summary       DashboardSummary      `json:"summary"`
	Registrations []DashboardDailyPoint `json:"registrations"`
	Upgrades      []DashboardDailyPoint `json:"upgrades"`
	Renewals      []DashboardDailyPoint `json:"renewals"`
}
