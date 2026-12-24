package service_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/internal/platform/service"
)

type mockVoucherRedemption struct {
	voucherID string
	userID    string
	invoiceID string
}

type mockVoucherRepo struct {
	mu          sync.Mutex
	vouchers    map[string]*domain.Voucher
	redemptions map[string]mockVoucherRedemption
}

func newMockVoucherRepo() *mockVoucherRepo {
	return &mockVoucherRepo{
		vouchers:    make(map[string]*domain.Voucher),
		redemptions: make(map[string]mockVoucherRedemption),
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
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Voucher, 0, len(m.vouchers))
	for _, v := range m.vouchers {
		out = append(out, *v)
	}
	return out, int64(len(out)), nil
}

func (m *mockVoucherRepo) CountUserRedemptions(ctx context.Context, voucherID, userID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, r := range m.redemptions {
		if r.voucherID == voucherID && r.userID == userID {
			count++
		}
	}
	return count, nil
}

func (m *mockVoucherRepo) ReserveVoucher(ctx context.Context, code, planID, planPricingID, productCode, userID, invoiceID string) (*domain.Voucher, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var target *domain.Voucher
	for _, v := range m.vouchers {
		if strings.EqualFold(v.Code, strings.TrimSpace(code)) {
			target = v
			break
		}
	}
	if target == nil {
		return nil, &domain.VoucherError{Message: "Voucher code not found"}
	}
	if !target.IsActive {
		return nil, &domain.VoucherError{Message: "Voucher is inactive"}
	}
	now := time.Now().UTC()
	if now.Before(target.StartDate) {
		return nil, &domain.VoucherError{Message: "Voucher is not yet active"}
	}
	if now.After(target.EndDate) {
		return nil, &domain.VoucherError{Message: "Voucher has expired"}
	}
	if target.Quota > 0 && target.UsedCount >= target.Quota {
		return nil, &domain.VoucherError{Message: "Voucher quota has been reached"}
	}
	if target.MaxUsedPerUser > 0 {
		userCount := 0
		for _, r := range m.redemptions {
			if r.voucherID == target.ID && r.userID == userID {
				userCount++
			}
		}
		if userCount >= target.MaxUsedPerUser {
			return nil, &domain.VoucherError{Message: "You have reached the maximum usage limit for this voucher"}
		}
	}

	target.UsedCount++
	m.redemptions[invoiceID] = mockVoucherRedemption{
		voucherID: target.ID,
		userID:    userID,
		invoiceID: invoiceID,
	}
	cp := *target
	return &cp, nil
}

func (m *mockVoucherRepo) ReleaseVoucherReservation(ctx context.Context, invoiceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.redemptions[invoiceID]
	if !ok {
		return nil
	}
	delete(m.redemptions, invoiceID)
	if v, exists := m.vouchers[r.voucherID]; exists && v.UsedCount > 0 {
		v.UsedCount--
	}
	return nil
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

	// Valid for user-1 & plan_pro (monthly)
	res, err := svc.ValidateVoucher(ctx, "HEMAT20", "plan_pro", "plan_pro_monthly", "user-1")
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
	res, err = svc.ValidateVoucher(ctx, "HEMAT20", "plan_pro", "plan_pro_monthly", "user-2")
	if err != nil {
		t.Fatalf("ValidateVoucher error: %v", err)
	}
	if res.Valid {
		t.Fatalf("expected invalid for wrong user")
	}

	// Wrong plan
	res, err = svc.ValidateVoucher(ctx, "HEMAT20", "plan_enterprise", "", "user-1")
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
		PlanIDs:       []string{"plan_pro"},
	})
	if err != nil {
		t.Fatalf("CreateVoucher fixed failed: %v", err)
	}

	// Fixed discount capped at plan price (30000) -> final 0
	res, err = svc.ValidateVoucher(ctx, "potong50k", "plan_pro", "plan_pro_monthly", "any-user")
	if err != nil {
		t.Fatalf("ValidateVoucher error: %v", err)
	}
	if !res.Valid || res.DiscountAmount != 30000 || res.FinalAmount != 0 {
		t.Fatalf("expected valid with capped discount 30000 and final 0, got %+v", res)
	}

	// Yearly pricing (300000) -> 250000
	res, err = svc.ValidateVoucher(ctx, "POTONG50K", "plan_pro", "plan_pro_yearly", "any-user")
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
	res, err = svc.ValidateVoucher(ctx, "EXPIRED", "plan_pro", "plan_pro_monthly", "user-1")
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
	userRepo := newMockUserRepository()
	_ = userRepo.Create(ctx, &domain.User{
		ID:    "user-1",
		Name:  "Tester",
		Email: "tester@example.com",
		Plan:  domain.SubscriptionPlanFree,
	})

	vSvc := service.NewVoucherService(vRepo, invRepo)
	invSvc := service.NewInvoiceServiceWithVoucher(invRepo, nil, userRepo, vSvc)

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

func TestVoucherService_FreeTrialAndLimits(t *testing.T) {
	ctx := context.Background()
	vRepo := newMockVoucherRepo()
	invRepo := newMockInvoiceRepository()
	userRepo := newMockUserRepository()
	_ = userRepo.Create(ctx, &domain.User{
		ID:     "user-trial",
		Name:   "Trial User",
		Email:  "trial@example.com",
		Plan:   domain.SubscriptionPlanFree,
		Status: domain.UserStatusActive,
	})
	vSvc := service.NewVoucherService(vRepo, invRepo)
	invSvc := service.NewInvoiceServiceWithVoucher(invRepo, nil, userRepo, vSvc)

	now := time.Now().UTC()
	_, err := vSvc.CreateVoucher(ctx, domain.CreateVoucherRequest{
		Code:           "TRIAL20",
		Description:    "Free Trial 20 hari",
		DiscountType:   domain.VoucherDiscountTypeFreeTrial,
		TrialDays:      20,
		MaxUsedPerUser: 1,
		Quota:          5,
		StartDate:      now.Add(-time.Hour),
		EndDate:        now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateVoucher TRIAL20 failed: %v", err)
	}

	inv, err := invSvc.CreateInvoice(ctx, "", "user-trial", ports.CreateInvoiceRequest{
		Type:          domain.InvoiceTypeSubscription,
		PlanID:        "plan_pro",
		PaymentMethod: "NQ",
		VoucherCode:   "TRIAL20",
	})
	if err != nil {
		t.Fatalf("CreateInvoice with TRIAL20 failed: %v", err)
	}
	if inv.TotalAmount != 0 || inv.Status != domain.InvoiceStatusPaid {
		t.Fatalf("expected 0 amount and paid status, got total=%v status=%s", inv.TotalAmount, inv.Status)
	}
	if inv.PeriodStart == nil || inv.PeriodEnd == nil {
		t.Fatalf("expected period start and end")
	}
	diffDays := int(inv.PeriodEnd.Sub(*inv.PeriodStart).Hours() / 24)
	if diffDays != 20 {
		t.Fatalf("expected 20 trial days, got %d", diffDays)
	}

	// Second use by same user exceeds max_used_per_user=1
	if _, err := invSvc.CreateInvoice(ctx, "", "user-trial", ports.CreateInvoiceRequest{
		Type:          domain.InvoiceTypeRenewal,
		PlanID:        "plan_pro",
		PaymentMethod: "NQ",
		VoucherCode:   "TRIAL20",
	}); err == nil {
		t.Fatalf("expected error when exceeding max_used_per_user")
	}
}

func TestVoucherService_QuotaConcurrency(t *testing.T) {
	ctx := context.Background()
	vRepo := newMockVoucherRepo()
	invRepo := newMockInvoiceRepository()
	vSvc := service.NewVoucherService(vRepo, invRepo)

	now := time.Now().UTC()
	_, err := vSvc.CreateVoucher(ctx, domain.CreateVoucherRequest{
		Code:          "LIMITED3",
		DiscountType:  domain.VoucherDiscountTypeFixed,
		DiscountValue: 5000,
		Quota:         3,
		StartDate:     now.Add(-time.Hour),
		EndDate:       now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateVoucher LIMITED3 failed: %v", err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var succeededInvoices []string
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			invID := fmt.Sprintf("inv-%d", idx)
			res, rErr := vSvc.ReserveVoucher(ctx, "LIMITED3", "plan_pro", "plan_pro_monthly", fmt.Sprintf("u-%d", idx), invID)
			if rErr == nil && res != nil && res.Valid {
				mu.Lock()
				succeededInvoices = append(succeededInvoices, invID)
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()

	if len(succeededInvoices) != 3 {
		t.Fatalf("expected exactly 3 reservations to succeed for quota=3, got %d", len(succeededInvoices))
	}

	// Releasing 1 reservation frees up 1 slot
	if err := vSvc.ReleaseVoucherReservation(ctx, succeededInvoices[0]); err != nil {
		t.Fatalf("ReleaseVoucherReservation failed: %v", err)
	}
	res, err := vSvc.ReserveVoucher(ctx, "LIMITED3", "plan_pro", "plan_pro_monthly", "u-after", "inv-after")
	if err != nil || !res.Valid {
		t.Fatalf("expected reservation to succeed after release, got res=%+v err=%v", res, err)
	}
}
