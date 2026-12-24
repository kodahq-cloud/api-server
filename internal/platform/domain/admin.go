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
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Admin        Admin  `json:"admin"`
}

type AdminRefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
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
	BannedUntil        *time.Time `db:"banned_until" json:"banned_until,omitempty"`
	BanReason          string     `db:"ban_reason" json:"ban_reason,omitempty"`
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
	User           AdminUserSummary   `json:"user"`
	Subscriptions  []UserSubscription `json:"subscriptions"`
	WorkspaceCount int64              `json:"workspace_count"`
	Workspaces     []any              `json:"workspaces"`
	Invoices       []Invoice          `json:"invoices"`
}

type AdminGrantProRequest struct {
	Days     int      `json:"days" validate:"required,min=1,max=3650"`
	Note     string   `json:"note" validate:"required,min=1,max=500"`
	Products []string `json:"products"`
}

type AdminBanUserRequest struct {
	BanType      string `json:"ban_type"`      // "temporary" | "permanent"
	DurationDays int    `json:"duration_days"` // > 0 when ban_type == "temporary"
	Reason       string `json:"reason"`
	Approved     bool   `json:"approved"`
}

type DashboardSummary struct {
	TotalUsers      int64 `db:"total_users" json:"total_users"`
	ProUsers        int64 `db:"pro_users" json:"pro_users"`
	FreeUsers       int64 `db:"free_users" json:"free_users"`
	TotalWorkspaces int64 `db:"total_workspaces" json:"total_workspaces"`
	OnlineVisitors  int64 `db:"online_visitors" json:"online_visitors"`
	TodayVisitors   int64 `db:"today_visitors" json:"today_visitors"`
	OnlineDesktop   int64 `db:"online_desktop" json:"online_desktop"`
	TodayDesktop    int64 `db:"today_desktop" json:"today_desktop"`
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
	DesktopActive []DashboardDailyPoint `json:"desktop_active"`
	Downloads     []DashboardDailyPoint `json:"downloads"`
}

type RecordVisitRequest struct {
	SessionID string `json:"session_id" validate:"required,max=128"`
	Path      string `json:"path" validate:"max=255"`
}

type AdminPlanPricing struct {
	ID                     string    `json:"id"`
	PlanID                 string    `json:"plan_id"`
	BillingPeriod          string    `json:"billing_period"`
	DurationDays           int       `json:"duration_days"`
	OriginalPricePerSeat   float64   `json:"original_price_per_seat"`
	DiscountedPricePerSeat float64   `json:"discounted_price_per_seat"`
	DiscountPercentage     float64   `json:"discount_percentage"`
	Currency               string    `json:"currency"`
	IsActive               bool      `json:"is_active"`
	SortOrder              int       `json:"sort_order"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

type AdminPlan struct {
	ID            string             `json:"id"`
	Product       string             `json:"product"`
	Products      []string           `json:"products"`
	Name          string             `json:"name"`
	Type          string             `json:"type"`
	MinSeats      int                `json:"min_seats"`
	MaxSeats      int                `json:"max_seats"`
	IncludedSeats int                `json:"included_seats"`
	Features      []string           `json:"features"`
	IsActive      bool               `json:"is_active"`
	SortOrder     int                `json:"sort_order"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
	Pricings      []AdminPlanPricing `json:"pricings"`
}

type AdminCreatePlanRequest struct {
	ID            string   `json:"id" validate:"omitempty,max=50"`
	Product       string   `json:"product" validate:"omitempty,max=20"`
	Products      []string `json:"products"`
	Name          string   `json:"name" validate:"required,min=1,max=100"`
	Type          string   `json:"type" validate:"required,min=1,max=50"`
	MinSeats      int      `json:"min_seats" validate:"min=0"`
	MaxSeats      int      `json:"max_seats" validate:"min=0"`
	IncludedSeats int      `json:"included_seats" validate:"min=0"`
	Features      []string `json:"features"`
	IsActive      *bool    `json:"is_active"`
	SortOrder     int      `json:"sort_order"`
}

type AdminUpdatePlanRequest struct {
	Product       *string   `json:"product" validate:"omitempty,max=20"`
	Products      *[]string `json:"products"`
	Name          *string   `json:"name" validate:"omitempty,min=1,max=100"`
	Type          *string   `json:"type" validate:"omitempty,min=1,max=50"`
	MinSeats      *int      `json:"min_seats" validate:"omitempty,min=0"`
	MaxSeats      *int      `json:"max_seats" validate:"omitempty,min=0"`
	IncludedSeats *int      `json:"included_seats" validate:"omitempty,min=0"`
	Features      *[]string `json:"features"`
	IsActive      *bool     `json:"is_active"`
	SortOrder     *int      `json:"sort_order"`
}

type AdminCreatePlanPricingRequest struct {
	ID                     string   `json:"id" validate:"omitempty,max=50"`
	BillingPeriod          string   `json:"billing_period" validate:"required,min=1,max=20"`
	DurationDays           int      `json:"duration_days" validate:"min=1"`
	OriginalPricePerSeat   float64  `json:"original_price_per_seat" validate:"min=0"`
	DiscountedPricePerSeat *float64 `json:"discounted_price_per_seat" validate:"omitempty,min=0"`
	DiscountPercentage     *float64 `json:"discount_percentage" validate:"omitempty,min=0,max=100"`
	Currency               string   `json:"currency" validate:"omitempty,max=10"`
	IsActive               *bool    `json:"is_active"`
	SortOrder              int      `json:"sort_order"`
}

type AdminUpdatePlanPricingRequest struct {
	BillingPeriod          *string  `json:"billing_period" validate:"omitempty,min=1,max=20"`
	DurationDays           *int     `json:"duration_days" validate:"omitempty,min=1"`
	OriginalPricePerSeat   *float64 `json:"original_price_per_seat" validate:"omitempty,min=0"`
	DiscountedPricePerSeat *float64 `json:"discounted_price_per_seat" validate:"omitempty,min=0"`
	DiscountPercentage     *float64 `json:"discount_percentage" validate:"omitempty,min=0,max=100"`
	Currency               *string  `json:"currency" validate:"omitempty,min=1,max=10"`
	IsActive               *bool    `json:"is_active"`
	SortOrder              *int     `json:"sort_order"`
}

type AdminUpdatePlanStatusRequest struct {
	IsActive bool `json:"is_active"`
}

type AdminInvoiceSummary struct {
	ID             string     `db:"id" json:"id"`
	UserID         string     `db:"user_id" json:"user_id"`
	UserName       string     `db:"user_name" json:"user_name"`
	UserEmail      string     `db:"user_email" json:"user_email"`
	WorkspaceID    string     `db:"workspace_id" json:"workspace_id"`
	WorkspaceName  string     `db:"workspace_name" json:"workspace_name"`
	PlanID         string     `db:"plan_id" json:"plan_id"`
	PlanPricingID  string     `db:"plan_pricing_id" json:"plan_pricing_id,omitempty"`
	BillingPeriod  string      `db:"billing_period" json:"billing_period,omitempty"`
	Product        string      `db:"product" json:"product"`
	Products       ProductList `db:"products" json:"products"`
	Type           string      `db:"type" json:"type"`
	Seats          int        `db:"seats" json:"seats"`
	Price          float64    `db:"price" json:"price"`
	TotalAmount    float64    `db:"total_amount" json:"total_amount"`
	VoucherCode    string     `db:"voucher_code" json:"voucher_code"`
	DiscountAmount float64    `db:"discount_amount" json:"discount_amount"`
	PeriodStart    *time.Time `db:"period_start" json:"period_start,omitempty"`
	PeriodEnd      *time.Time `db:"period_end" json:"period_end,omitempty"`
	Status         string     `db:"status" json:"status"`
	PaymentMethod  string     `db:"payment_method" json:"payment_method"`
	Note           string     `db:"note" json:"note"`
	PaidAt         *time.Time `db:"paid_at" json:"paid_at,omitempty"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at" json:"updated_at"`
}

type AdminInvoiceListFilter struct {
	Page    int
	Limit   int
	Search  string
	Status  string
	Type    string
	Product string
	UserIDs []string
}

type AdminInvoiceListResponse struct {
	Invoices []AdminInvoiceSummary `json:"invoices"`
	Total    int64                 `json:"total"`
	Page     int                   `json:"page"`
	Limit    int                   `json:"limit"`
}

type AdminConfirmInvoiceRequest struct {
	Password string `json:"password" validate:"required"`
	Note     string `json:"note" validate:"omitempty,max=500"`
}
