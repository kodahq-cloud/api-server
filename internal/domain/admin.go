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

type AdminUpdateProfileRequest struct {
	Name  string `json:"name" validate:"omitempty,min=2,max=255"`
	Email string `json:"email" validate:"omitempty,email,max=255"`
}

type AdminChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=6,max=128"`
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
	User           AdminUserSummary `json:"user"`
	WorkspaceCount int64            `json:"workspace_count"`
	Workspaces     []Workspace      `json:"workspaces"`
	Invoices       []Invoice        `json:"invoices"`
}

type AdminGrantProRequest struct {
	Days int    `json:"days" validate:"required,min=1,max=3650"`
	Note string `json:"note" validate:"required,min=1,max=500"`
}

type DashboardSummary struct {
	TotalUsers      int64 `db:"total_users" json:"total_users"`
	ProUsers        int64 `db:"pro_users" json:"pro_users"`
	FreeUsers       int64 `db:"free_users" json:"free_users"`
	TotalWorkspaces int64 `db:"total_workspaces" json:"total_workspaces"`
	OnlineVisitors  int64 `db:"online_visitors" json:"online_visitors"`
	TodayVisitors   int64 `db:"today_visitors" json:"today_visitors"`
	TotalDownloads  int64 `db:"total_downloads" json:"total_downloads"`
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
	Visitors      []DashboardDailyPoint `json:"visitors"`
	Downloads     []DashboardDailyPoint `json:"downloads"`
}

type RecordVisitRequest struct {
	SessionID string `json:"session_id" validate:"required,max=128"`
	Path      string `json:"path" validate:"max=255"`
}
