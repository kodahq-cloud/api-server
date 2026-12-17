package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/internal/platform/service"
)

type mockInvoiceRepository struct {
	invoices map[string]*domain.Invoice
}

func newMockInvoiceRepository() *mockInvoiceRepository {
	return &mockInvoiceRepository{
		invoices: make(map[string]*domain.Invoice),
	}
}

func (m *mockInvoiceRepository) CreateInvoice(ctx context.Context, inv *domain.Invoice) error {
	m.invoices[inv.ID] = inv
	return nil
}

func (m *mockInvoiceRepository) GetInvoiceByID(ctx context.Context, id string) (*domain.Invoice, error) {
	inv, ok := m.invoices[id]
	if !ok {
		return nil, domain.ErrInvoiceNotFound
	}
	return inv, nil
}

func (m *mockInvoiceRepository) ListWorkspaceInvoices(ctx context.Context, filter ports.ListInvoicesFilter) (*ports.ListInvoicesResult, error) {
	var list []*domain.Invoice
	for _, inv := range m.invoices {
		matchesUser := filter.UserID != "" && inv.UserID == filter.UserID
		matchesWS := filter.WorkspaceID != "" && inv.WorkspaceID != nil && *inv.WorkspaceID == filter.WorkspaceID
		if matchesUser || matchesWS || (filter.UserID == "" && filter.WorkspaceID == "") {
			if filter.Status != "" && string(inv.Status) != filter.Status {
				continue
			}
			if filter.Search != "" && !strings.Contains(inv.ID, filter.Search) {
				continue
			}
			list = append(list, inv)
		}
	}
	return &ports.ListInvoicesResult{
		Invoices:   list,
		Total:      len(list),
		Page:       1,
		Limit:      10,
		TotalPages: 1,
	}, nil
}

func (m *mockInvoiceRepository) UpdateInvoice(ctx context.Context, inv *domain.Invoice) error {
	m.invoices[inv.ID] = inv
	return nil
}

func (m *mockInvoiceRepository) ClaimInvoicePaid(ctx context.Context, inv *domain.Invoice) (bool, error) {
	if cur, ok := m.invoices[inv.ID]; ok && cur.Status == domain.InvoiceStatusPaid && cur != inv {
		return false, nil
	}
	m.invoices[inv.ID] = inv
	return true, nil
}

func (m *mockInvoiceRepository) GetPlans(ctx context.Context) ([]*domain.Plan, error) {
	return []*domain.Plan{
		{
			ID:            "plan_pro",
			Name:          "Pro",
			Type:          "pro",
			MinSeats:      1,
			MaxSeats:      100,
			IncludedSeats: 1,
			Pricings: []domain.PlanPricing{
				{
					ID:                     "plan_pro_monthly",
					PlanID:                 "plan_pro",
					BillingPeriod:          "monthly",
					DurationDays:           30,
					OriginalPricePerSeat:   60000.0,
					DiscountedPricePerSeat: 30000.0,
					DiscountPercentage:     50.0,
					Currency:               "IDR",
				},
				{
					ID:                     "plan_pro_yearly",
					PlanID:                 "plan_pro",
					BillingPeriod:          "yearly",
					DurationDays:           365,
					OriginalPricePerSeat:   720000.0,
					DiscountedPricePerSeat: 300000.0,
					DiscountPercentage:     58.33,
					Currency:               "IDR",
				},
			},
		},
	}, nil
}

func (m *mockInvoiceRepository) GetPlanByType(ctx context.Context, planType string) (*domain.Plan, error) {
	if planType == "pro" {
		return &domain.Plan{
			ID:            "plan_pro",
			Name:          "Pro",
			Type:          "pro",
			MinSeats:      1,
			MaxSeats:      100,
			IncludedSeats: 1,
			Pricings: []domain.PlanPricing{
				{
					ID:                     "plan_pro_monthly",
					PlanID:                 "plan_pro",
					BillingPeriod:          "monthly",
					DurationDays:           30,
					OriginalPricePerSeat:   50000.0,
					DiscountedPricePerSeat: 25000.0,
					DiscountPercentage:     50.0,
					Currency:               "IDR",
				},
			},
		}, nil
	}
	return nil, domain.ErrNotFound
}

func TestInvoiceService_CreateAndPayInvoice(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepository()
	invRepo := newMockInvoiceRepository()

	svc := service.NewInvoiceService(invRepo, nil, userRepo)

	// Setup owner user
	owner := &domain.User{ID: "usr-owner", Email: "owner@test.com", EmailVerified: true}
	_ = userRepo.Create(ctx, owner)

	// 1. Create Subscription Invoice for Free user (flat rate per user)
	subReq := ports.CreateInvoiceRequest{
		Type:  domain.InvoiceTypeSubscription,
		Price: 30000.0,
	}
	subInv, err := svc.CreateInvoice(ctx, "", "usr-owner", subReq)
	if err != nil {
		t.Fatalf("expected create subscription invoice to succeed, got %v", err)
	}
	if subInv.TotalAmount != 30000.0 {
		t.Errorf("expected total amount 30000, got %v", subInv.TotalAmount)
	}
	if subInv.Status != domain.InvoiceStatusPending {
		t.Errorf("expected status pending, got %v", subInv.Status)
	}

	// 2. Pay Subscription Invoice
	paidSubInv, err := svc.PayInvoice(ctx, subInv.ID, "usr-owner", "credit_card")
	if err != nil {
		t.Fatalf("expected pay invoice to succeed, got %v", err)
	}
	if paidSubInv.Status != domain.InvoiceStatusPaid {
		t.Errorf("expected status paid, got %v", paidSubInv.Status)
	}

	// Check user is now Pro with SubscriptionEndAt set
	updatedUser, _ := userRepo.FindByID(ctx, "usr-owner")
	if updatedUser.Plan != domain.SubscriptionPlanPro {
		t.Errorf("expected user plan pro, got %s", updatedUser.Plan)
	}
	if updatedUser.SubscriptionEndAt == nil {
		t.Fatalf("expected subscription_end_at to be set")
	}

	// 3. Create Renewal Invoice
	renewReq := ports.CreateInvoiceRequest{
		Type:  domain.InvoiceTypeRenewal,
		Price: 30000.0,
	}
	renewInv, err := svc.CreateInvoice(ctx, "", "usr-owner", renewReq)
	if err != nil {
		t.Fatalf("expected create renewal invoice to succeed, got %v", err)
	}
	if renewInv.TotalAmount != 30000.0 {
		t.Errorf("expected total amount 30000, got %v", renewInv.TotalAmount)
	}

	// Pay Renewal Invoice
	oldEnd := *updatedUser.SubscriptionEndAt
	_, err = svc.PayInvoice(ctx, renewInv.ID, "usr-owner", "credit_card")
	if err != nil {
		t.Fatalf("expected pay renewal invoice to succeed, got %v", err)
	}
	updatedUser, _ = userRepo.FindByID(ctx, "usr-owner")
	if !updatedUser.SubscriptionEndAt.After(oldEnd) {
		t.Errorf("expected new subscription_end_at to be extended past %v, got %v", oldEnd, *updatedUser.SubscriptionEndAt)
	}

	// 4. Test ListWorkspaceInvoices (lists user invoices)
	res, err := svc.ListWorkspaceInvoices(ctx, "", "usr-owner", ports.ListInvoicesFilter{
		Page:  1,
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("expected ListWorkspaceInvoices to succeed, got %v", err)
	}
	if res.Total != 2 {
		t.Errorf("expected 2 invoices in history, got %d", res.Total)
	}
}

func TestInvoiceService_ValidationErrors(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepository()
	invRepo := newMockInvoiceRepository()

	svc := service.NewInvoiceService(invRepo, nil, userRepo)

	// Test unauthenticated or invalid input (empty userID)
	_, err := svc.CreateInvoice(ctx, "", "", ports.CreateInvoiceRequest{})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	_, err = svc.GetInvoiceByID(ctx, "", "usr-1")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	_, err = svc.PayInvoice(ctx, "", "usr-1", "cc")
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}

	_, err = svc.ListWorkspaceInvoices(ctx, "", "", ports.ListInvoicesFilter{})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}

func TestInvoiceService_GetPlans(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepository()
	invRepo := newMockInvoiceRepository()

	svc := service.NewInvoiceService(invRepo, nil, userRepo)

	plans, err := svc.GetPlans(ctx)
	if err != nil {
		t.Fatalf("expected GetPlans to succeed, got %v", err)
	}

	if len(plans) == 0 {
		t.Fatalf("expected at least 1 plan, got 0")
	}

	var proPlan *domain.Plan
	for _, p := range plans {
		if p.Type == "pro" {
			proPlan = p
			break
		}
	}

	if proPlan == nil {
		t.Fatalf("expected Pro plan in plans list")
	}

	if len(proPlan.Pricings) == 0 {
		t.Fatalf("expected at least 1 pricing option in Pro plan")
	}
	pr := proPlan.Pricings[0]
	if pr.OriginalPricePerSeat <= 0 {
		t.Errorf("expected positive OriginalPricePerSeat, got %f", pr.OriginalPricePerSeat)
	}
	if pr.DiscountedPricePerSeat <= 0 {
		t.Errorf("expected positive DiscountedPricePerSeat, got %f", pr.DiscountedPricePerSeat)
	}
	if pr.DiscountedPricePerSeat >= pr.OriginalPricePerSeat {
		t.Errorf("expected DiscountedPricePerSeat (%f) < OriginalPricePerSeat (%f)", pr.DiscountedPricePerSeat, pr.OriginalPricePerSeat)
	}
}

func TestInvoiceService_PayInvoiceByCallback(t *testing.T) {
	ctx := context.Background()
	userRepo := newMockUserRepository()
	invRepo := newMockInvoiceRepository()

	svc := service.NewInvoiceService(invRepo, nil, userRepo)

	now := time.Now().UTC()

	_ = userRepo.Create(ctx, &domain.User{
		ID:    "usr-cb",
		Email: "cb@test.com",
		Name:  "Callback User",
		Plan:  domain.SubscriptionPlanFree,
	})

	pStart := now
	pEnd := now.AddDate(0, 1, 0)
	wsCB := "ws-cb"
	inv := &domain.Invoice{
		ID:          "inv-cb-1",
		UserID:      "usr-cb",
		WorkspaceID: &wsCB,
		Type:        domain.InvoiceTypeSubscription,
		Seats:       1,
		Price:       30000.0,
		TotalAmount: 30000.0,
		PeriodStart: &pStart,
		PeriodEnd:   &pEnd,
		Status:      domain.InvoiceStatusPending,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	_ = invRepo.CreateInvoice(ctx, inv)

	paidInv, err := svc.PayInvoiceByCallback(ctx, "inv-cb-1", "BC")
	if err != nil {
		t.Fatalf("expected PayInvoiceByCallback to succeed, got %v", err)
	}
	if paidInv.Status != domain.InvoiceStatusPaid || paidInv.PaymentMethod != "BC" {
		t.Errorf("unexpected paid invoice: %+v", paidInv)
	}

	updatedUser, _ := userRepo.FindByID(ctx, "usr-cb")
	if updatedUser.Plan != domain.SubscriptionPlanPro || updatedUser.SubscriptionEndAt == nil {
		t.Errorf("expected user to be active pro, got: %+v", updatedUser)
	}
}

func TestInvoiceService_YearlyPlanAndRenewal(t *testing.T) {
	ctx := context.Background()
	invRepo := newMockInvoiceRepository()
	userRepo := newMockUserRepository()
	svc := service.NewInvoiceService(invRepo, nil, userRepo)

	_ = userRepo.Create(ctx, &domain.User{
		ID:    "usr-owner",
		Email: "owner@test.com",
		Name:  "Owner",
		Plan:  domain.SubscriptionPlanFree,
	})

	// Yearly subscription at 300.000/year (flat per user)
	subInv, err := svc.CreateInvoice(ctx, "", "usr-owner", ports.CreateInvoiceRequest{
		Type:   domain.InvoiceTypeSubscription,
		PlanID: "plan_pro_yearly",
		Price:  300000.0,
	})
	if err != nil {
		t.Fatalf("expected yearly subscription to succeed, got %v", err)
	}
	if subInv.TotalAmount != 300000.0 {
		t.Errorf("expected total amount 300000, got %v", subInv.TotalAmount)
	}
	if subInv.PeriodEnd.Sub(*subInv.PeriodStart) < 360*24*time.Hour {
		t.Errorf("expected yearly period >= 360 days, got %v", subInv.PeriodEnd.Sub(*subInv.PeriodStart))
	}

	if _, err := svc.PayInvoice(ctx, subInv.ID, "usr-owner", "BC"); err != nil {
		t.Fatalf("expected pay yearly subscription to succeed, got %v", err)
	}

	// Renewal with Price=0 should infer yearly plan (300.000) and extend by 1 year
	renewInv, err := svc.CreateInvoice(ctx, "", "usr-owner", ports.CreateInvoiceRequest{
		Type:  domain.InvoiceTypeRenewal,
		Price: 0,
	})
	if err != nil {
		t.Fatalf("expected yearly renewal to succeed, got %v", err)
	}
	if renewInv.Price != 300000.0 || renewInv.TotalAmount != 300000.0 {
		t.Errorf("expected renewal price 300000 and total 300000, got price=%v total=%v", renewInv.Price, renewInv.TotalAmount)
	}
	if renewInv.PeriodEnd.Sub(*renewInv.PeriodStart) < 360*24*time.Hour {
		t.Errorf("expected renewal period >= 360 days, got %v", renewInv.PeriodEnd.Sub(*renewInv.PeriodStart))
	}
}

func TestInvoiceService_MidCycleRenewalExtendsUserSubscription(t *testing.T) {
	ctx := context.Background()
	invRepo := newMockInvoiceRepository()
	userRepo := newMockUserRepository()
	svc := service.NewInvoiceService(invRepo, nil, userRepo)

	now := time.Now().UTC()
	sixMonthsAgo := now.AddDate(0, -6, 0)
	sixMonthsLeft := now.AddDate(0, 6, 0)

	_ = userRepo.Create(ctx, &domain.User{
		ID:                 "usr-owner",
		Email:              "owner@test.com",
		Name:               "Owner",
		Plan:               domain.SubscriptionPlanPro,
		CurrentPeriodStart: &sixMonthsAgo,
		SubscriptionEndAt:  &sixMonthsLeft,
	})

	// Renew 1 year while 6 months remain -> total becomes ~18 months
	renewInv, err := svc.CreateInvoice(ctx, "", "usr-owner", ports.CreateInvoiceRequest{
		Type:   domain.InvoiceTypeRenewal,
		PlanID: "plan_pro_yearly",
		Price:  300000.0,
	})
	if err != nil {
		t.Fatalf("expected mid-cycle renewal to succeed, got %v", err)
	}
	if _, err := svc.PayInvoice(ctx, renewInv.ID, "usr-owner", "BC"); err != nil {
		t.Fatalf("expected pay renewal to succeed, got %v", err)
	}

	u, _ := userRepo.FindByID(ctx, "usr-owner")
	remainingAfterRenew := u.SubscriptionEndAt.Sub(now)
	if remainingAfterRenew < 540*24*time.Hour || remainingAfterRenew > 560*24*time.Hour {
		t.Errorf("expected ~18 months remaining (~547 days), got %v", remainingAfterRenew)
	}
}

func TestInvoiceService_MultiProductBundleExtendsExistingDBPro(t *testing.T) {
	ctx := context.Background()
	invRepo := newMockInvoiceRepository()
	userRepo := newMockUserRepository()
	svc := service.NewInvoiceService(invRepo, nil, userRepo)

	now := time.Now().UTC()
	dbStart := now.AddDate(0, 0, -10)
	dbEnd := now.AddDate(0, 0, 20)

	_ = userRepo.Create(ctx, &domain.User{
		ID:                   "usr-bundle",
		Email:                "bundle@test.com",
		Name:                 "Bundle User",
		Plan:                 domain.SubscriptionPlanFree,
		DBPlan:               domain.SubscriptionPlanPro,
		DBCurrentPeriodStart: &dbStart,
		DBSubscriptionEndAt:  &dbEnd,
	})

	inv, err := svc.CreateInvoice(ctx, "", "usr-bundle", ports.CreateInvoiceRequest{
		Type:     domain.InvoiceTypeSubscription,
		Product:  domain.ProductAPI,
		Products: []string{domain.ProductAPI, domain.ProductDB},
		Price:    30000.0,
	})
	if err != nil {
		t.Fatalf("expected bundle invoice creation to succeed, got %v", err)
	}
	if len(inv.Products) != 2 || inv.Products[0] != domain.ProductAPI || inv.Products[1] != domain.ProductDB {
		t.Fatalf("expected invoice products [api db], got %v", inv.Products)
	}

	if _, err := svc.PayInvoice(ctx, inv.ID, "usr-bundle", "QR"); err != nil {
		t.Fatalf("expected pay bundle invoice to succeed, got %v", err)
	}

	u, err := userRepo.FindByID(ctx, "usr-bundle")
	if err != nil {
		t.Fatalf("failed to find user: %v", err)
	}
	if u.Plan != domain.SubscriptionPlanPro || u.SubscriptionEndAt == nil {
		t.Errorf("expected API plan to be active pro, got plan=%s end=%v", u.Plan, u.SubscriptionEndAt)
	}
	if u.DBPlan != domain.SubscriptionPlanPro || u.DBSubscriptionEndAt == nil {
		t.Errorf("expected DB plan to remain active pro, got db_plan=%s db_end=%v", u.DBPlan, u.DBSubscriptionEndAt)
	}
	// DB was already active with 20 days remaining; paying a 30-day bundle should extend it to ~50 days
	dbRemaining := u.DBSubscriptionEndAt.Sub(now)
	if dbRemaining < 48*24*time.Hour || dbRemaining > 52*24*time.Hour {
		t.Errorf("expected DB subscription to be extended to ~50 days, got %v", dbRemaining)
	}
}
