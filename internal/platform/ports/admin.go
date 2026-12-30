package ports

import (
	"context"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type AdminRepository interface {
	GetAdminByEmail(ctx context.Context, email string) (*domain.Admin, error)
	GetAdminByID(ctx context.Context, id string) (*domain.Admin, error)
	UpdateAdminLastLogin(ctx context.Context, id string) error
	UpdateAdminProfile(ctx context.Context, id, name, email string) (*domain.Admin, error)
	UpdateAdminPassword(ctx context.Context, id, hashedPassword string) error
	ListUsers(ctx context.Context, filter domain.AdminUserListFilter) ([]domain.AdminUserSummary, int64, error)
	GetUserDetail(ctx context.Context, userID string) (*domain.AdminUserDetailResponse, error)
	GrantUserPro(ctx context.Context, userID string, days int, note string, products []string) error
	BanUser(ctx context.Context, userID string, bannedUntil *time.Time, reason string) error
	UnbanUser(ctx context.Context, userID string) error
	GetDashboardSummary(ctx context.Context, product string) (*domain.DashboardSummary, error)
	GetDailyRegistrations(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error)
	GetDailyInvoiceMetrics(ctx context.Context, invoiceType, product string, start, end time.Time) ([]domain.DashboardDailyPoint, error)
	RecordVisit(ctx context.Context, sessionID, path, userAgent string) error
	GetDailyVisitors(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error)
	GetDailyDesktopActive(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error)
	GetDailyDownloads(ctx context.Context, product string, start, end time.Time) ([]domain.DashboardDailyPoint, error)
	ListPlans(ctx context.Context) ([]domain.AdminPlan, error)
	GetPlanByID(ctx context.Context, id string) (*domain.AdminPlan, error)
	CreatePlan(ctx context.Context, plan domain.AdminPlan) (*domain.AdminPlan, error)
	UpdatePlan(ctx context.Context, plan domain.AdminPlan) (*domain.AdminPlan, error)
	UpdatePlanStatus(ctx context.Context, id string, isActive bool) (*domain.AdminPlan, error)
	GetPlanPricingByID(ctx context.Context, id string) (*domain.AdminPlanPricing, error)
	CreatePlanPricing(ctx context.Context, pricing domain.AdminPlanPricing) (*domain.AdminPlanPricing, error)
	UpdatePlanPricing(ctx context.Context, pricing domain.AdminPlanPricing) (*domain.AdminPlanPricing, error)
	UpdatePlanPricingStatus(ctx context.Context, planID, pricingID string, isActive bool) (*domain.AdminPlanPricing, error)
	DeletePlanPricing(ctx context.Context, planID, pricingID string) error
	ListInvoices(ctx context.Context, filter domain.AdminInvoiceListFilter) ([]domain.AdminInvoiceSummary, int64, error)
	GetInvoiceByIDForAdmin(ctx context.Context, invoiceID string) (*domain.AdminInvoiceSummary, error)
	UpdateInvoiceNote(ctx context.Context, invoiceID, note string) error

	// Admin RBAC (roles & administrator management)
	ListAdminRoles(ctx context.Context) ([]domain.AdminRole, error)
	GetAdminRoleByID(ctx context.Context, id string) (*domain.AdminRole, error)
	CreateAdminRole(ctx context.Context, role domain.AdminRole) (*domain.AdminRole, error)
	UpdateAdminRole(ctx context.Context, role domain.AdminRole) (*domain.AdminRole, error)
	DeleteAdminRole(ctx context.Context, id string) error
	CountAdminsByRoleID(ctx context.Context, roleID string) (int, error)
	ListAdmins(ctx context.Context, filter domain.AdminListFilter) ([]domain.Admin, int, error)
	CreateAdmin(ctx context.Context, admin domain.Admin) (*domain.Admin, error)
	UpdateAdmin(ctx context.Context, admin domain.Admin, updatePassword bool) (*domain.Admin, error)
	DeleteAdmin(ctx context.Context, id string) error
	CountActiveSuperAdmins(ctx context.Context) (int, error)
}

type AdminService interface {
	Login(ctx context.Context, req domain.AdminLoginRequest) (*domain.AdminLoginResponse, error)
	RefreshToken(ctx context.Context, req domain.AdminRefreshTokenRequest) (*domain.AdminLoginResponse, error)
	Logout(ctx context.Context, refreshToken string) error
	GetProfile(ctx context.Context, adminID string) (*domain.Admin, error)
	UpdateProfile(ctx context.Context, adminID string, req domain.AdminUpdateProfileRequest) (*domain.Admin, error)
	ChangePassword(ctx context.Context, adminID string, req domain.AdminChangePasswordRequest) error
	ListUsers(ctx context.Context, filter domain.AdminUserListFilter) (*domain.AdminUserListResponse, error)
	GetUserDetail(ctx context.Context, userID string) (*domain.AdminUserDetailResponse, error)
	GrantUserPro(ctx context.Context, userID string, req domain.AdminGrantProRequest) (*domain.AdminUserDetailResponse, error)
	BanUser(ctx context.Context, userID string, req domain.AdminBanUserRequest) (*domain.AdminUserDetailResponse, error)
	UnbanUser(ctx context.Context, userID string) (*domain.AdminUserDetailResponse, error)
	GetDashboard(ctx context.Context, startDate, endDate, product string) (*domain.AdminDashboardResponse, error)
	RecordVisit(ctx context.Context, req domain.RecordVisitRequest, userAgent string) error
	ListPlans(ctx context.Context) ([]domain.AdminPlan, error)
	CreatePlan(ctx context.Context, req domain.AdminCreatePlanRequest) (*domain.AdminPlan, error)
	UpdatePlan(ctx context.Context, id string, req domain.AdminUpdatePlanRequest) (*domain.AdminPlan, error)
	UpdatePlanStatus(ctx context.Context, id string, isActive bool) (*domain.AdminPlan, error)
	CreatePlanPricing(ctx context.Context, planID string, req domain.AdminCreatePlanPricingRequest) (*domain.AdminPlanPricing, error)
	UpdatePlanPricing(ctx context.Context, planID, pricingID string, req domain.AdminUpdatePlanPricingRequest) (*domain.AdminPlanPricing, error)
	UpdatePlanPricingStatus(ctx context.Context, planID, pricingID string, isActive bool) (*domain.AdminPlanPricing, error)
	DeletePlanPricing(ctx context.Context, planID, pricingID string) error
	ListInvoices(ctx context.Context, filter domain.AdminInvoiceListFilter) (*domain.AdminInvoiceListResponse, error)
	ConfirmInvoiceManually(ctx context.Context, adminID, invoiceID string, req domain.AdminConfirmInvoiceRequest) (*domain.AdminInvoiceSummary, error)

	// Admin RBAC (roles & administrator management)
	ResolveAdminAccess(ctx context.Context, adminID string) (bool, []string, error)
	ListAdminRoles(ctx context.Context) ([]domain.AdminRole, error)
	CreateAdminRole(ctx context.Context, actorID string, req domain.AdminRoleCreateRequest) (*domain.AdminRole, error)
	UpdateAdminRole(ctx context.Context, actorID, roleID string, req domain.AdminRoleUpdateRequest) (*domain.AdminRole, error)
	DeleteAdminRole(ctx context.Context, roleID string) error
	ListAdmins(ctx context.Context, filter domain.AdminListFilter) (*domain.AdminListResponse, error)
	CreateAdmin(ctx context.Context, actorID string, req domain.AdminCreateRequest) (*domain.Admin, error)
	UpdateAdmin(ctx context.Context, actorID, targetID string, req domain.AdminUpdateRequest) (*domain.Admin, error)
	DeleteAdmin(ctx context.Context, actorID, targetID string) error
}
