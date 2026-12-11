package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/ports"
	"github.com/kodahq-cloud/api-server/internal/service"
)

type mockVoucherRepo struct {
	vouchers map[string]*domain.Voucher
}

func newMockVoucherRepo() *mockVoucherRepo {
	return &mockVoucherRepo{
		vouchers: make(map[string]*domain.Voucher),
	}
}

func (m *mockVoucherRepo) Create(ctx context.Context, v *domain.Voucher) error {
	for _, existing := range m.vouchers {
		if existing.Code == v.Code {
			return domain.ErrConflict
		}
	}
	cp := *v
	m.vouchers[v.ID] = &cp
	return nil
}

func (m *mockVoucherRepo) Update(ctx context.Context, v *domain.Voucher) error {
	if _, ok := m.vouchers[v.ID]; !ok {
		return domain.ErrNotFound
	}
	cp := *v
	m.vouchers[v.ID] = &cp
	return nil
}

func (m *mockVoucherRepo) Delete(ctx context.Context, id string) error {
	if _, ok := m.vouchers[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.vouchers, id)
	return nil
}

func (m *mockVoucherRepo) GetByID(ctx context.Context, id string) (*domain.Voucher, error) {
	v, ok := m.vouchers[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *v
	return &cp, nil
}

func (m *mockVoucherRepo) GetByCode(ctx context.Context, code string) (*domain.Voucher, error) {
	for _, v := range m.vouchers {
		if v.Code == code {
			cp := *v
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (m *mockVoucherRepo) List(ctx context.Context, filter domain.VoucherListFilter) ([]domain.Voucher, int64, error) {
	out := make([]domain.Voucher, 0, len(m.vouchers))
	for _, v := range m.vouchers {
		out = append(out, *v)
	}
	return out, int64(len(out)), nil
}

func TestVoucherService_ValidateVoucher(t *testing.T) {
	ctx := context.Background()
	vRepo := newMockVoucherRepo()
	invRepo := newMockInvoiceRepository()
	svc := service.NewVoucherService(vRepo, invRepo)

	now := time.Now().UTC()
	vPercent, err := svc.CreateVoucher(ctx, domain.CreateVoucherRequest{
		Code:          "hemat20",
		Description:   "Diskon 20% untuk Pro Bulanan",
		DiscountType:  domain.VoucherDiscountTypePercentage,
		DiscountValue: 20,
		StartDate:     now.Add(-time.Hour),
		EndDate:       now.Add(24 * time.Hour),
		PlanIDs:       []string{"plan_pro"},
		UserIDs:       []string{"user-1"},
	})
	if err != nil {
		t.Fatalf("CreateVoucher failed: %v", err)
	}
	if vPercent.Code != "HEMAT20" {
		t.Fatalf("expected normalized code HEMAT20, got %s", vPercent.Code)
	}

	// Valid for user-1 & plan_pro
	res, err := svc.ValidateVoucher(ctx, "HEMAT20", "plan_pro", "user-1")
	if err != nil {
		t.Fatalf("ValidateVoucher error: %v", err)
	}
	if !res.Valid {
		t.Fatalf("expected valid voucher, got invalid: %s", res.Message)
	}
	if res.OriginalAmount != 30000 || res.DiscountAmount != 6000 || res.FinalAmount != 24000 {
		t.Fatalf("unexpected amounts: orig=%v disc=%v final=%v", res.OriginalAmount, res.DiscountAmount, res.FinalAmount)
	}

	// Wrong user
	res, err = svc.ValidateVoucher(ctx, "HEMAT20", "plan_pro", "user-2")
	if err != nil {
		t.Fatalf("ValidateVoucher error: %v", err)
	}
	if res.Valid {
		t.Fatalf("expected invalid for wrong user")
	}

	// Wrong plan
	res, err = svc.ValidateVoucher(ctx, "HEMAT20", "plan_pro_yearly", "user-1")
	if err != nil {
		t.Fatalf("ValidateVoucher error: %v", err)
	}
	if res.Valid {
		t.Fatalf("expected invalid for wrong plan")
	}

	// Fixed nominal voucher without user restriction (optional user)
	_, err = svc.CreateVoucher(ctx, domain.CreateVoucherRequest{
		Code:          "POTONG50K",
		Description:   "Potongan Rp 50.000",
		DiscountType:  domain.VoucherDiscountTypeFixed,
		DiscountValue: 50000,
		StartDate:     now.Add(-time.Hour),
		EndDate:       now.Add(24 * time.Hour),
		PlanIDs:       []string{"plan_pro", "plan_pro_yearly"},
	})
	if err != nil {
		t.Fatalf("CreateVoucher fixed failed: %v", err)
	}

	// Fixed discount capped at plan price (30000) -> final 0
	res, err = svc.ValidateVoucher(ctx, "potong50k", "plan_pro", "any-user")
	if err != nil {
		t.Fatalf("ValidateVoucher error: %v", err)
	}
	if !res.Valid || res.DiscountAmount != 30000 || res.FinalAmount != 0 {
		t.Fatalf("expected valid with capped discount 30000 and final 0, got %+v", res)
	}

	// Yearly plan (300000) -> 250000
	res, err = svc.ValidateVoucher(ctx, "POTONG50K", "plan_pro_yearly", "any-user")
	if err != nil {
		t.Fatalf("ValidateVoucher error: %v", err)
	}
	if !res.Valid || res.DiscountAmount != 50000 || res.FinalAmount != 250000 {
		t.Fatalf("expected valid with discount 50000 and final 250000, got %+v", res)
	}

	// Expired voucher
	_, err = svc.CreateVoucher(ctx, domain.CreateVoucherRequest{
		Code:          "EXPIRED",
		DiscountType:  domain.VoucherDiscountTypeFixed,
		DiscountValue: 10000,
		StartDate:     now.Add(-48 * time.Hour),
		EndDate:       now.Add(-24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateVoucher expired failed: %v", err)
	}
	res, err = svc.ValidateVoucher(ctx, "EXPIRED", "plan_pro", "user-1")
	if err != nil {
		t.Fatalf("ValidateVoucher error: %v", err)
	}
	if res.Valid {
		t.Fatalf("expected expired voucher to be invalid")
	}
}

func TestInvoiceService_CreateInvoiceWithVoucher(t *testing.T) {
	ctx := context.Background()
	vRepo := newMockVoucherRepo()
	invRepo := newMockInvoiceRepository()
	wsRepo := newMockWorkspaceRepository()
	userRepo := newMockUserRepository()
	_ = userRepo.Create(ctx, &domain.User{
		ID:    "user-1",
		Name:  "Tester",
		Email: "tester@example.com",
		Plan:  domain.SubscriptionPlanFree,
	})

	vSvc := service.NewVoucherService(vRepo, invRepo)
	invSvc := service.NewInvoiceServiceWithVoucher(invRepo, wsRepo, userRepo, nil, vSvc)

	now := time.Now().UTC()
	_, err := vSvc.CreateVoucher(ctx, domain.CreateVoucherRequest{
		Code:          "DISKON10K",
		Description:   "Diskon 10rb",
		DiscountType:  domain.VoucherDiscountTypeFixed,
		DiscountValue: 10000,
		StartDate:     now.Add(-time.Hour),
		EndDate:       now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateVoucher failed: %v", err)
	}

	inv, err := invSvc.CreateInvoice(ctx, "", "user-1", ports.CreateInvoiceRequest{
		Type:          domain.InvoiceTypeSubscription,
		PlanID:        "plan_pro",
		PaymentMethod: "NQ",
		VoucherCode:   "DISKON10K",
	})
	if err != nil {
		t.Fatalf("CreateInvoice with voucher failed: %v", err)
	}
	if inv.TotalAmount != 20000 || inv.DiscountAmount != 10000 || inv.VoucherCode != "DISKON10K" {
		t.Fatalf("unexpected invoice totals: %+v", inv)
	}
	if inv.Status != domain.InvoiceStatusPending {
		t.Fatalf("expected pending status, got %s", inv.Status)
	}

	// 100% discount voucher auto-activates Pro
	_, err = vSvc.CreateVoucher(ctx, domain.CreateVoucherRequest{
		Code:          "FREEPRO",
		Description:   "Gratis 100%",
		DiscountType:  domain.VoucherDiscountTypePercentage,
		DiscountValue: 100,
		StartDate:     now.Add(-time.Hour),
		EndDate:       now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateVoucher FREEPRO failed: %v", err)
	}

	freeInv, err := invSvc.CreateInvoice(ctx, "", "user-1", ports.CreateInvoiceRequest{
		Type:          domain.InvoiceTypeSubscription,
		PlanID:        "plan_pro",
		PaymentMethod: "NQ",
		VoucherCode:   "FREEPRO",
	})
	if err != nil {
		t.Fatalf("CreateInvoice with FREEPRO failed: %v", err)
	}
	if freeInv.TotalAmount != 0 || freeInv.Status != domain.InvoiceStatusPaid {
		t.Fatalf("expected 0 amount and paid status, got total=%v status=%s", freeInv.TotalAmount, freeInv.Status)
	}
	updatedUser, _ := userRepo.FindByID(ctx, "user-1")
	if updatedUser == nil || updatedUser.Plan != domain.SubscriptionPlanPro {
		t.Fatalf("expected user-1 plan to be upgraded to pro")
	}
}
