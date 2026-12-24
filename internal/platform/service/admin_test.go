package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/internal/platform/service"
)

type mockAdminRepo struct {
	ports.AdminRepository
	admins        map[string]*domain.Admin
	summary       *domain.DashboardSummary
	registrations []domain.DashboardDailyPoint
	upgrades      []domain.DashboardDailyPoint
	renewals      []domain.DashboardDailyPoint
	visitors      []domain.DashboardDailyPoint
	desktopActive []domain.DashboardDailyPoint
	downloads     []domain.DashboardDailyPoint
	users         []domain.AdminUserSummary
	userDetail    *domain.AdminUserDetailResponse
	plans         map[string]domain.AdminPlan
	planPricings  map[string]domain.AdminPlanPricing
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

func (m *mockAdminRepo) UpdateAdminProfile(ctx context.Context, id, name, email string) (*domain.Admin, error) {
	for k, a := range m.admins {
		if a.ID == id {
			delete(m.admins, k)
			a.Name = name
			a.Email = email
			m.admins[email] = a
			return a, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (m *mockAdminRepo) UpdateAdminPassword(ctx context.Context, id, hashedPassword string) error {
	for _, a := range m.admins {
		if a.ID == id {
			a.Password = hashedPassword
			return nil
		}
	}
	return domain.ErrNotFound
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

func (m *mockAdminRepo) BanUser(ctx context.Context, userID string, bannedUntil *time.Time, reason string) error {
	if m.userDetail == nil || m.userDetail.User.ID != userID {
		return domain.ErrNotFound
	}
	m.userDetail.User.Status = domain.UserStatusBanned
	m.userDetail.User.BannedUntil = bannedUntil
	m.userDetail.User.BanReason = reason
	return nil
}

func (m *mockAdminRepo) UnbanUser(ctx context.Context, userID string) error {
	if m.userDetail == nil || m.userDetail.User.ID != userID {
		return domain.ErrNotFound
	}
	m.userDetail.User.Status = domain.UserStatusActive
	m.userDetail.User.BannedUntil = nil
	m.userDetail.User.BanReason = ""
	return nil
}

func (m *mockAdminRepo) GrantUserPro(ctx context.Context, userID string, days int, note string, products []string) error {
	if m.userDetail == nil || m.userDetail.User.ID != userID {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	end := now.Add(time.Duration(days) * 24 * time.Hour)
	invType := domain.InvoiceTypeSubscription
	if m.userDetail.User.Plan == "pro" && m.userDetail.User.SubscriptionEndAt != nil && m.userDetail.User.SubscriptionEndAt.After(now) {
		invType = domain.InvoiceTypeRenewal
		end = m.userDetail.User.SubscriptionEndAt.Add(time.Duration(days) * 24 * time.Hour)
	}
	m.userDetail.User.Plan = "pro"
	m.userDetail.User.SubscriptionEndAt = &end
	m.userDetail.Invoices = append([]domain.Invoice{{
		ID:            "inv-admin-1",
		UserID:        userID,
		Type:          invType,
		Seats:         1,
		Price:         0,
		TotalAmount:   0,
		Status:        domain.InvoiceStatusPaid,
		PaymentMethod: "admin_manual",
		Note:          note,
		PaidAt:        &now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}}, m.userDetail.Invoices...)
	return nil
}

func (m *mockAdminRepo) GetDashboardSummary(ctx context.Context, product string) (*domain.DashboardSummary, error) {
	return m.summary, nil
}

func (m *mockAdminRepo) GetDailyRegistrations(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	return m.registrations, nil
}

func (m *mockAdminRepo) GetDailyInvoiceMetrics(ctx context.Context, invoiceType, product string, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	if invoiceType == string(domain.InvoiceTypeSubscription) {
		return m.upgrades, nil
	}
	return m.renewals, nil
}

func (m *mockAdminRepo) RecordVisit(ctx context.Context, sessionID, path, userAgent string) error {
	return nil
}

func (m *mockAdminRepo) GetDailyVisitors(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	return m.visitors, nil
}

func (m *mockAdminRepo) GetDailyDesktopActive(ctx context.Context, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	return m.desktopActive, nil
}

func (m *mockAdminRepo) GetDailyDownloads(ctx context.Context, product string, start, end time.Time) ([]domain.DashboardDailyPoint, error) {
	return m.downloads, nil
}

func (m *mockAdminRepo) ListPlans(ctx context.Context) ([]domain.AdminPlan, error) {
	out := make([]domain.AdminPlan, 0, len(m.plans))
	for _, p := range m.plans {
		var pricings []domain.AdminPlanPricing
		for _, pr := range m.planPricings {
			if pr.PlanID == p.ID {
				pricings = append(pricings, pr)
			}
		}
		p.Pricings = pricings
		out = append(out, p)
	}
	return out, nil
}

func (m *mockAdminRepo) GetPlanByID(ctx context.Context, id string) (*domain.AdminPlan, error) {
	p, ok := m.plans[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	for _, pr := range m.planPricings {
		if pr.PlanID == p.ID {
			p.Pricings = append(p.Pricings, pr)
		}
	}
	cp := p
	return &cp, nil
}

func (m *mockAdminRepo) CreatePlan(ctx context.Context, plan domain.AdminPlan) (*domain.AdminPlan, error) {
	if m.plans == nil {
		m.plans = make(map[string]domain.AdminPlan)
	}
	if _, exists := m.plans[plan.ID]; exists {
		return nil, domain.ErrConflict
	}
	for _, p := range m.plans {
		if p.Type == plan.Type {
			return nil, domain.ErrConflict
		}
	}
	now := time.Now()
	plan.CreatedAt = now
	plan.UpdatedAt = now
	m.plans[plan.ID] = plan
	cp := plan
	return &cp, nil
}

func (m *mockAdminRepo) UpdatePlan(ctx context.Context, plan domain.AdminPlan) (*domain.AdminPlan, error) {
	existing, ok := m.plans[plan.ID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	for id, p := range m.plans {
		if id != plan.ID && p.Type == plan.Type {
			return nil, domain.ErrConflict
		}
	}
	plan.CreatedAt = existing.CreatedAt
	plan.UpdatedAt = time.Now()
	m.plans[plan.ID] = plan
	cp := plan
	return &cp, nil
}

func (m *mockAdminRepo) UpdatePlanStatus(ctx context.Context, id string, isActive bool) (*domain.AdminPlan, error) {
	p, ok := m.plans[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	p.IsActive = isActive
	p.UpdatedAt = time.Now()
	m.plans[id] = p
	cp := p
	return &cp, nil
}

func (m *mockAdminRepo) GetPlanPricingByID(ctx context.Context, id string) (*domain.AdminPlanPricing, error) {
	pr, ok := m.planPricings[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := pr
	return &cp, nil
}

func (m *mockAdminRepo) CreatePlanPricing(ctx context.Context, pricing domain.AdminPlanPricing) (*domain.AdminPlanPricing, error) {
	if m.planPricings == nil {
		m.planPricings = make(map[string]domain.AdminPlanPricing)
	}
	if _, exists := m.planPricings[pricing.ID]; exists {
		return nil, domain.ErrConflict
	}
	for _, pr := range m.planPricings {
		if pr.PlanID == pricing.PlanID && pr.BillingPeriod == pricing.BillingPeriod {
			return nil, domain.ErrConflict
		}
	}
	now := time.Now()
	pricing.CreatedAt = now
	pricing.UpdatedAt = now
	m.planPricings[pricing.ID] = pricing
	cp := pricing
	return &cp, nil
}

func (m *mockAdminRepo) UpdatePlanPricing(ctx context.Context, pricing domain.AdminPlanPricing) (*domain.AdminPlanPricing, error) {
	existing, ok := m.planPricings[pricing.ID]
	if !ok || existing.PlanID != pricing.PlanID {
		return nil, domain.ErrNotFound
	}
	for id, pr := range m.planPricings {
		if id != pricing.ID && pr.PlanID == pricing.PlanID && pr.BillingPeriod == pricing.BillingPeriod {
			return nil, domain.ErrConflict
		}
	}
	pricing.CreatedAt = existing.CreatedAt
	pricing.UpdatedAt = time.Now()
	m.planPricings[pricing.ID] = pricing
	cp := pricing
	return &cp, nil
}

func (m *mockAdminRepo) UpdatePlanPricingStatus(ctx context.Context, planID, pricingID string, isActive bool) (*domain.AdminPlanPricing, error) {
	pr, ok := m.planPricings[pricingID]
	if !ok || pr.PlanID != planID {
		return nil, domain.ErrNotFound
	}
	pr.IsActive = isActive
	pr.UpdatedAt = time.Now()
	m.planPricings[pricingID] = pr
	cp := pr
	return &cp, nil
}

func (m *mockAdminRepo) DeletePlanPricing(ctx context.Context, planID, pricingID string) error {
	pr, ok := m.planPricings[pricingID]
	if !ok || pr.PlanID != planID {
		return domain.ErrNotFound
	}
	delete(m.planPricings, pricingID)
	return nil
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
	dash, err := svc.GetDashboard(context.Background(), "2026-12-01", "2026-12-03", "")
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
	if _, err := svc.GetDashboard(context.Background(), "2025-01-01", "2026-01-02", "all"); err == nil {
		t.Errorf("expected error when range exceeds 1 year")
	}

	// Exactly 1 year is allowed
	if _, err := svc.GetDashboard(context.Background(), "2025-01-01", "2026-01-01", "db"); err != nil {
		t.Errorf("expected 1-year range to be allowed, got %v", err)
	}

	// end_date < start_date must fail
	if _, err := svc.GetDashboard(context.Background(), "2026-12-05", "2026-12-01", "api"); err == nil {
		t.Errorf("expected error when end_date < start_date")
	}
}

func TestAdminService_UpdateProfileAndChangePassword(t *testing.T) {
	hashed, err := security.HashPassword("oldpass123")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	repo := &mockAdminRepo{
		admins: map[string]*domain.Admin{
			"sa@kodahq.cloud": {
				ID:       "adm-1",
				Name:     "Super Admin",
				Email:    "sa@kodahq.cloud",
				Password: hashed,
				Role:     "superadmin",
				IsActive: true,
			},
			"other@kodahq.cloud": {
				ID:       "adm-2",
				Name:     "Other Admin",
				Email:    "other@kodahq.cloud",
				Password: hashed,
				Role:     "admin",
				IsActive: true,
			},
		},
	}

	cfg := &config.Config{
		TokenSymmetricKey: "12345678901234567890123456789012",
		TokenDuration:     time.Hour,
	}
	tokenMaker, err := security.NewPasetoMaker(cfg)
	if err != nil {
		t.Fatalf("failed to create token maker: %v", err)
	}
	svc := service.NewAdminService(repo, tokenMaker, cfg)

	// Empty update fails
	if _, err := svc.UpdateProfile(context.Background(), "adm-1", domain.AdminUpdateProfileRequest{}); err == nil {
		t.Fatalf("expected error for empty profile update")
	}

	// Duplicate email fails
	if _, err := svc.UpdateProfile(context.Background(), "adm-1", domain.AdminUpdateProfileRequest{
		Email: "other@kodahq.cloud",
	}); err == nil {
		t.Fatalf("expected error when updating to email already used by another admin")
	}

	// Valid profile update succeeds
	updated, err := svc.UpdateProfile(context.Background(), "adm-1", domain.AdminUpdateProfileRequest{
		Name:  "Updated Admin",
		Email: "newsa@kodahq.cloud",
	})
	if err != nil {
		t.Fatalf("expected profile update to succeed, got %v", err)
	}
	if updated.Name != "Updated Admin" || updated.Email != "newsa@kodahq.cloud" {
		t.Errorf("unexpected updated admin: %+v", updated)
	}

	// Wrong current password fails
	if err := svc.ChangePassword(context.Background(), "adm-1", domain.AdminChangePasswordRequest{
		CurrentPassword: "wrongpassword",
		NewPassword:     "newpass123",
	}); err == nil {
		t.Fatalf("expected error when current password is wrong")
	}

	// Valid password change succeeds and allows login with new password
	if err := svc.ChangePassword(context.Background(), "adm-1", domain.AdminChangePasswordRequest{
		CurrentPassword: "oldpass123",
		NewPassword:     "newpass123",
	}); err != nil {
		t.Fatalf("expected password change to succeed, got %v", err)
	}

	if _, err := svc.Login(context.Background(), domain.AdminLoginRequest{
		Email:    "newsa@kodahq.cloud",
		Password: "newpass123",
	}); err != nil {
		t.Fatalf("expected login with updated email and password to succeed, got %v", err)
	}
}

func TestAdminService_Plans(t *testing.T) {
	repo := &mockAdminRepo{
		plans: map[string]domain.AdminPlan{
			"plan_pro": {
				ID:        "plan_pro",
				Name:      "Pro",
				Type:      "pro",
				Features:  []string{"Cloud Sync"},
				IsActive:  true,
				SortOrder: 2,
			},
		},
		planPricings: map[string]domain.AdminPlanPricing{
			"plan_pro_monthly": {
				ID:                     "plan_pro_monthly",
				PlanID:                 "plan_pro",
				BillingPeriod:          "monthly",
				DurationDays:           30,
				OriginalPricePerSeat:   60000,
				DiscountedPricePerSeat: 30000,
				DiscountPercentage:     50,
				Currency:               "IDR",
				IsActive:               true,
				SortOrder:              1,
			},
		},
	}

	cfg := &config.Config{
		TokenSymmetricKey: "12345678901234567890123456789012",
		TokenDuration:     time.Hour,
	}
	tokenMaker, err := security.NewPasetoMaker(cfg)
	if err != nil {
		t.Fatalf("failed to create token maker: %v", err)
	}
	svc := service.NewAdminService(repo, tokenMaker, cfg)

	// List plans
	plans, err := svc.ListPlans(context.Background())
	if err != nil || len(plans) != 1 || len(plans[0].Pricings) != 1 {
		t.Fatalf("expected 1 plan with 1 pricing, got len=%d err=%v", len(plans), err)
	}

	// Create master plan
	created, err := svc.CreatePlan(context.Background(), domain.AdminCreatePlanRequest{
		Name:      "Team",
		Type:      "team",
		Features:  []string{"Team Workspace", ""},
		SortOrder: 5,
	})
	if err != nil {
		t.Fatalf("create plan failed: %v", err)
	}
	if created.ID != "plan_team" {
		t.Errorf("expected generated id plan_team, got %s", created.ID)
	}
	if len(created.Features) != 1 {
		t.Errorf("expected sanitized 1 feature, got %v", created.Features)
	}

	// Create plan pricing with discount percentage auto-calculates discounted price
	discPct := 25.0
	createdPricing, err := svc.CreatePlanPricing(context.Background(), "plan_team", domain.AdminCreatePlanPricingRequest{
		BillingPeriod:        "monthly",
		DurationDays:         30,
		OriginalPricePerSeat: 100000,
		DiscountPercentage:   &discPct,
		SortOrder:            1,
	})
	if err != nil {
		t.Fatalf("create plan pricing failed: %v", err)
	}
	if createdPricing.ID != "plan_team_monthly" {
		t.Errorf("expected generated id plan_team_monthly, got %s", createdPricing.ID)
	}
	if createdPricing.DiscountedPricePerSeat != 75000 {
		t.Errorf("expected discounted price 75000, got %v", createdPricing.DiscountedPricePerSeat)
	}

	// Update plan pricing & discount by discounted price
	newOrig := 80000.0
	newDisc := 60000.0
	updatedPricing, err := svc.UpdatePlanPricing(context.Background(), "plan_pro", "plan_pro_monthly", domain.AdminUpdatePlanPricingRequest{
		OriginalPricePerSeat:   &newOrig,
		DiscountedPricePerSeat: &newDisc,
	})
	if err != nil {
		t.Fatalf("update plan pricing failed: %v", err)
	}
	if updatedPricing.DiscountPercentage != 25 {
		t.Errorf("expected discount percentage 25, got %v", updatedPricing.DiscountPercentage)
	}

	// Invalid: discounted > original
	badDisc := 90000.0
	if _, err := svc.UpdatePlanPricing(context.Background(), "plan_pro", "plan_pro_monthly", domain.AdminUpdatePlanPricingRequest{
		DiscountedPricePerSeat: &badDisc,
	}); err == nil {
		t.Fatalf("expected error when discounted price exceeds original price")
	}

	// Deactivate & activate plan
	deactivated, err := svc.UpdatePlanStatus(context.Background(), "plan_pro", false)
	if err != nil || deactivated.IsActive {
		t.Fatalf("expected plan_pro deactivated, got isActive=%v err=%v", deactivated.IsActive, err)
	}
	activated, err := svc.UpdatePlanStatus(context.Background(), "plan_pro", true)
	if err != nil || !activated.IsActive {
		t.Fatalf("expected plan_pro activated, got isActive=%v err=%v", activated.IsActive, err)
	}
}

type mockBanEmailSender struct {
	sentCount int
	lastEmail string
	lastReason string
	lastUntil *time.Time
}

func (m *mockBanEmailSender) SendOTPEmail(toEmail, otpCode string) error { return nil }
func (m *mockBanEmailSender) SendBanNotificationEmail(toEmail, userName, reason string, bannedUntil *time.Time) error {
	m.sentCount++
	m.lastEmail = toEmail
	m.lastReason = reason
	m.lastUntil = bannedUntil
	return nil
}

func TestAdminService_BanAndUnbanUser(t *testing.T) {
	repo := &mockAdminRepo{
		userDetail: &domain.AdminUserDetailResponse{
			User: domain.AdminUserSummary{
				ID:     "u-ban-1",
				Name:   "Budi",
				Email:  "budi@example.com",
				Status: domain.UserStatusActive,
			},
		},
	}
	cfg := &config.Config{
		TokenSymmetricKey: "12345678901234567890123456789012",
		TokenDuration:     time.Hour,
	}
	tokenMaker, _ := security.NewPasetoMaker(cfg)
	mailer := &mockBanEmailSender{}
	svc := service.NewAdminServiceWithEmail(repo, tokenMaker, cfg, mailer)

	// Requires approval
	if _, err := svc.BanUser(context.Background(), "u-ban-1", domain.AdminBanUserRequest{
		BanType:      "temporary",
		DurationDays: 7,
		Reason:       "Spam",
		Approved:     false,
	}); err == nil {
		t.Fatalf("expected error when approved=false")
	}

	// Requires reason
	if _, err := svc.BanUser(context.Background(), "u-ban-1", domain.AdminBanUserRequest{
		BanType:      "temporary",
		DurationDays: 7,
		Reason:       "   ",
		Approved:     true,
	}); err == nil {
		t.Fatalf("expected error when reason is empty")
	}

	// Temporary ban succeeds & sends email
	res, err := svc.BanUser(context.Background(), "u-ban-1", domain.AdminBanUserRequest{
		BanType:      "temporary",
		DurationDays: 14,
		Reason:       "Abuse of API",
		Approved:     true,
	})
	if err != nil {
		t.Fatalf("temporary ban failed: %v", err)
	}
	if res.User.Status != domain.UserStatusBanned || res.User.BannedUntil == nil || res.User.BanReason != "Abuse of API" {
		t.Fatalf("unexpected user ban state: %+v", res.User)
	}
	if mailer.sentCount != 1 || mailer.lastEmail != "budi@example.com" || mailer.lastUntil == nil {
		t.Fatalf("expected ban email sent, got %+v", mailer)
	}

	// Unban restores active status
	unbanned, err := svc.UnbanUser(context.Background(), "u-ban-1")
	if err != nil {
		t.Fatalf("unban failed: %v", err)
	}
	if unbanned.User.Status != domain.UserStatusActive || unbanned.User.BannedUntil != nil || unbanned.User.BanReason != "" {
		t.Fatalf("unexpected unbanned user state: %+v", unbanned.User)
	}

	// Permanent ban succeeds
	perm, err := svc.BanUser(context.Background(), "u-ban-1", domain.AdminBanUserRequest{
		BanType:  "permanent",
		Reason:   "Repeated TOS violations",
		Approved: true,
	})
	if err != nil {
		t.Fatalf("permanent ban failed: %v", err)
	}
	if perm.User.Status != domain.UserStatusBanned || perm.User.BannedUntil != nil {
		t.Fatalf("expected permanent ban with nil BannedUntil, got %+v", perm.User)
	}
}
