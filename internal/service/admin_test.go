package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/service"
)

type mockAdminRepo struct {
	admins        map[string]*domain.Admin
	summary       *domain.DashboardSummary
	registrations []domain.DashboardDailyPoint
	upgrades      []domain.DashboardDailyPoint
	renewals      []domain.DashboardDailyPoint
	users         []domain.AdminUserSummary
	userDetail    *domain.AdminUserDetailResponse
}

func (m *mockAdminRepo) GetAdminByEmail(ctx context.Context, email string) (*domain.Admin, error) {
	a, ok := m.admins[email]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return a, nil
}

func (m *mockAdminRepo) GetAdminByID(ctx context.Context, id string) (*domain.Admin, error) {
	for _, a := range m.admins {
		if a.ID == id {
			return a, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (m *mockAdminRepo) UpdateAdminLastLogin(ctx context.Context, id string) error {
	return nil
}

func (m *mockAdminRepo) ListUsers(ctx context.Context, filter domain.AdminUserListFilter) ([]domain.AdminUserSummary, int64, error) {
	return m.users, int64(len(m.users)), nil
}

func (m *mockAdminRepo) GetUserDetail(ctx context.Context, userID string) (*domain.AdminUserDetailResponse, error) {
	if m.userDetail == nil || m.userDetail.User.ID != userID {
		return nil, domain.ErrNotFound
	}
	return m.userDetail, nil
}

func (m *mockAdminRepo) GetDashboardSummary(ctx context.Context) (*domain.DashboardSummary, error) {
	return m.summary, nil
}

func (m *mockAdminRepo) GetDailyRegistrations(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	return m.registrations, nil
}

func (m *mockAdminRepo) GetDailyInvoiceMetrics(ctx context.Context, invoiceType string, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	if invoiceType == string(domain.InvoiceTypeSubscription) {
		return m.upgrades, nil
	}
	return m.renewals, nil
}

func TestAdminService_Login(t *testing.T) {
	hashed, err := security.HashPassword("secret123")
	if err != nil {
		t.Fatalf("hash password failed: %v", err)
	}

	cfg := &config.Config{
		TokenSymmetricKey: "12345678901234567890123456789012",
		TokenDuration:     time.Hour,
	}
	tokenMaker, err := security.NewPasetoMaker(cfg)
	if err != nil {
		t.Fatalf("paseto maker failed: %v", err)
	}

	repo := &mockAdminRepo{
		admins: map[string]*domain.Admin{
			"admin@kodahq.cloud": {
				ID:       "admin-1",
				Name:     "Super Admin",
				Email:    "admin@kodahq.cloud",
				Password: hashed,
				Role:     "admin",
				IsActive: true,
			},
			"disabled@kodahq.cloud": {
				ID:       "admin-2",
				Name:     "Disabled",
				Email:    "disabled@kodahq.cloud",
				Password: hashed,
				Role:     "admin",
				IsActive: false,
			},
		},
	}

	svc := service.NewAdminService(repo, tokenMaker, cfg)

	res, err := svc.Login(context.Background(), domain.AdminLoginRequest{
		Email:    "admin@kodahq.cloud",
		Password: "secret123",
	})
	if err != nil {
		t.Fatalf("expected login success, got %v", err)
	}
	if res.AccessToken == "" {
		t.Fatalf("expected non-empty access token")
	}

	payload, err := tokenMaker.VerifyToken(res.AccessToken)
	if err != nil {
		t.Fatalf("verify token failed: %v", err)
	}
	if payload.Role != "admin" || payload.UserID != "admin-1" {
		t.Errorf("unexpected token payload: %+v", payload)
	}

	if _, err := svc.Login(context.Background(), domain.AdminLoginRequest{
		Email:    "admin@kodahq.cloud",
		Password: "wrong",
	}); err == nil {
		t.Errorf("expected error for wrong password")
	}

	if _, err := svc.Login(context.Background(), domain.AdminLoginRequest{
		Email:    "disabled@kodahq.cloud",
		Password: "secret123",
	}); err == nil {
		t.Errorf("expected error for inactive admin")
	}
}

func TestAdminService_GetDashboard_RangeValidationAndSeries(t *testing.T) {
	cfg := &config.Config{
		TokenSymmetricKey: "12345678901234567890123456789012",
		TokenDuration:     time.Hour,
	}
	tokenMaker, _ := security.NewPasetoMaker(cfg)

	repo := &mockAdminRepo{
		summary: &domain.DashboardSummary{
			TotalUsers: 120,
			ProUsers:   45,
			FreeUsers:  75,
		},
		registrations: []domain.DashboardDailyPoint{
			{Date: "2026-12-01", Count: 5},
			{Date: "2026-12-03", Count: 2},
		},
		upgrades: []domain.DashboardDailyPoint{
			{Date: "2026-12-02", Count: 1, Revenue: 30000},
		},
		renewals: []domain.DashboardDailyPoint{
			{Date: "2026-12-03", Count: 2, Revenue: 60000},
		},
	}

	svc := service.NewAdminService(repo, tokenMaker, cfg)

	// Valid 3-day range
	dash, err := svc.GetDashboard(context.Background(), "2026-12-01", "2026-12-03")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if dash.Summary.ProUsers != 45 || dash.Summary.FreeUsers != 75 {
		t.Errorf("unexpected summary: %+v", dash.Summary)
	}
	if len(dash.Registrations) != 3 || dash.Registrations[1].Count != 0 || dash.Registrations[0].Count != 5 {
		t.Errorf("expected zero-filled 3-day registrations, got %+v", dash.Registrations)
	}
	if len(dash.Upgrades) != 3 || dash.Upgrades[1].Revenue != 30000 {
		t.Errorf("unexpected upgrades series: %+v", dash.Upgrades)
	}
	if len(dash.Renewals) != 3 || dash.Renewals[2].Count != 2 {
		t.Errorf("unexpected renewals series: %+v", dash.Renewals)
	}

	// Range exceeding 1 year must fail
	if _, err := svc.GetDashboard(context.Background(), "2025-01-01", "2026-01-02"); err == nil {
		t.Errorf("expected error when range exceeds 1 year")
	}

	// Exactly 1 year is allowed
	if _, err := svc.GetDashboard(context.Background(), "2025-01-01", "2026-01-01"); err != nil {
		t.Errorf("expected 1-year range to be allowed, got %v", err)
	}

	// end_date < start_date must fail
	if _, err := svc.GetDashboard(context.Background(), "2026-12-05", "2026-12-01"); err == nil {
		t.Errorf("expected error when end_date < start_date")
	}
}
