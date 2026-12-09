package ports

import (
	"context"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
)

type AdminRepository interface {
	GetAdminByEmail(ctx context.Context, email string) (*domain.Admin, error)
	GetAdminByID(ctx context.Context, id string) (*domain.Admin, error)
	UpdateAdminLastLogin(ctx context.Context, id string) error
	ListUsers(ctx context.Context, filter domain.AdminUserListFilter) ([]domain.AdminUserSummary, int64, error)
	GetUserDetail(ctx context.Context, userID string) (*domain.AdminUserDetailResponse, error)
	GetDashboardSummary(ctx context.Context) (*domain.DashboardSummary, error)
	GetDailyRegistrations(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error)
	GetDailyInvoiceMetrics(ctx context.Context, invoiceType string, start, end time.Time) ([]domain.DashboardDailyPoint, error)
}

type AdminService interface {
	Login(ctx context.Context, req domain.AdminLoginRequest) (*domain.AdminLoginResponse, error)
	GetProfile(ctx context.Context, adminID string) (*domain.Admin, error)
	ListUsers(ctx context.Context, filter domain.AdminUserListFilter) (*domain.AdminUserListResponse, error)
	GetUserDetail(ctx context.Context, userID string) (*domain.AdminUserDetailResponse, error)
	GetDashboard(ctx context.Context, startDate, endDate string) (*domain.AdminDashboardResponse, error)
}
