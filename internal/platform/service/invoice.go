package service

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type userSubscriptionStore interface {
	UpsertSubscription(ctx context.Context, sub *domain.UserSubscription) error
}

type invoiceService struct {
	invoiceRepo      ports.InvoiceRepository
	subscriptionHook ports.SubscriptionHook
	userRepo         ports.UserRepository
	voucherSvc       ports.VoucherService
}

func NewInvoiceService(
	invoiceRepo ports.InvoiceRepository,
	subscriptionHook ports.SubscriptionHook,
	userRepo ports.UserRepository,
) ports.InvoiceService {
	return &invoiceService{
		invoiceRepo:      invoiceRepo,
		subscriptionHook: subscriptionHook,
		userRepo:         userRepo,
	}
}

func NewInvoiceServiceWithVoucher(
	invoiceRepo ports.InvoiceRepository,
	subscriptionHook ports.SubscriptionHook,
	userRepo ports.UserRepository,
	voucherSvc ports.VoucherService,
) ports.InvoiceService {
	return &invoiceService{
		invoiceRepo:      invoiceRepo,
		subscriptionHook: subscriptionHook,
		userRepo:         userRepo,
		voucherSvc:       voucherSvc,
	}
}

func (s *invoiceService) CreateInvoice(ctx context.Context, workspaceID, userID string, req ports.CreateInvoiceRequest) (*domain.Invoice, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)

	if userID == "" {
		return nil, domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify user", err)
	}

	resolvedPlanID, resolvedPricingID, resolvedPrice, billingPeriod, durationDays, resolvedProducts := s.resolveUserProPlanPricing(ctx, req.PlanID, req.PlanPricingID, req.Product, req.Price, req.Type, user)
	req.Price = resolvedPrice
	invProducts := domain.NormalizeProducts(resolvedProducts, req.Product)
	if len(req.Products) > 0 && req.PlanID == "" && req.PlanPricingID == "" {
		invProducts = domain.NormalizeProducts(req.Products, req.Product)
	}

	now := time.Now().UTC()
	var periodStart, periodEnd *time.Time
	totalAmount := resolvedPrice
	invID, err := uuid.NewV7()
	if err != nil {
		invID = uuid.Must(uuid.NewRandom())
	}

	var voucherID *string
	var voucherCode string
	var discountAmount float64
	var trialDays int

	if code := strings.TrimSpace(req.VoucherCode); code != "" {
		if s.voucherSvc == nil {
			return nil, utils.NewAppError(http.StatusBadRequest, "voucher service unavailable", nil)
		}
		vres, verr := s.voucherSvc.ReserveVoucher(ctx, code, resolvedPlanID, resolvedPricingID, userID, invID.String())
		if verr != nil {
			return nil, verr
		}
		if !vres.Valid {
			return nil, utils.NewAppError(http.StatusBadRequest, vres.Message, nil)
		}
		voucherID = &vres.VoucherID
		voucherCode = vres.Code
		discountAmount = vres.DiscountAmount
		totalAmount = vres.FinalAmount
		if vres.DiscountType == domain.VoucherDiscountTypeFreeTrial && vres.TrialDays > 0 {
			trialDays = vres.TrialDays
		}
	}

	switch req.Type {
	case domain.InvoiceTypeSubscription:
		pStart := now
		var pEnd time.Time
		if trialDays > 0 {
			pEnd = pStart.AddDate(0, 0, trialDays)
		} else {
			pEnd = addBillingDuration(pStart, billingPeriod, durationDays)
		}
		periodStart = &pStart
		periodEnd = &pEnd

	case domain.InvoiceTypeRenewal:
		var pStart time.Time
		existingEnd := user.SubscriptionEndAt
		prodKey := domain.NormalizeProduct(req.Product)
		if prodKey == domain.ProductDB {
			existingEnd = user.DBSubscriptionEndAt
		} else if prodKey != domain.ProductAPI && user.Subscriptions != nil {
			if existing := user.Subscriptions[prodKey]; existing != nil {
				existingEnd = existing.SubscriptionEndAt
			} else {
				existingEnd = nil
			}
		}
		if existingEnd != nil && existingEnd.After(now) {
			pStart = *existingEnd
		} else {
			pStart = now
		}
		var pEnd time.Time
		if trialDays > 0 {
			pEnd = pStart.AddDate(0, 0, trialDays)
		} else {
			pEnd = addBillingDuration(pStart, billingPeriod, durationDays)
		}
		periodStart = &pStart
		periodEnd = &pEnd

	default:
		if voucherID != nil && s.voucherSvc != nil {
			_ = s.voucherSvc.ReleaseVoucherReservation(ctx, invID.String())
		}
		return nil, domain.ErrInvalidInvoiceType
	}

	var wsIDPtr *string
	if workspaceID != "" {
		wsIDPtr = &workspaceID
	}

	product := invProducts[0]

	inv := &domain.Invoice{
		ID:             invID.String(),
		UserID:         userID,
		WorkspaceID:    wsIDPtr,
		PlanID:         resolvedPlanID,
		PlanPricingID:  resolvedPricingID,
		BillingPeriod:  billingPeriod,
		Product:        product,
		Products:       domain.ProductList(invProducts),
		Type:           req.Type,
		Seats:          1,
		Price:          req.Price,
		TotalAmount:    totalAmount,
		PeriodStart:    periodStart,
		PeriodEnd:      periodEnd,
		Status:         domain.InvoiceStatusPending,
		PaymentMethod:  req.PaymentMethod,
		VoucherID:      voucherID,
		VoucherCode:    voucherCode,
		DiscountAmount: discountAmount,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.invoiceRepo.CreateInvoice(ctx, inv); err != nil {
		if voucherID != nil && s.voucherSvc != nil {
			_ = s.voucherSvc.ReleaseVoucherReservation(ctx, inv.ID)
		}
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to create invoice")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create invoice", err)
	}

	// If voucher covers 100% of the price, activate the subscription immediately
	if inv.TotalAmount <= 0 {
		paidInv, payErr := s.applyPaidSubscription(ctx, inv, userID, "VOUCHER")
		if payErr != nil {
			return nil, payErr
		}
		return paidInv, nil
	}

	log.Info().Str("invoice_id", inv.ID).Str("user_id", userID).Str("type", string(inv.Type)).Msg("Invoice created successfully")
	return inv, nil
}

func (s *invoiceService) GetInvoiceByID(ctx context.Context, invoiceID, userID string) (*domain.Invoice, error) {
	invoiceID = strings.TrimSpace(invoiceID)
	userID = strings.TrimSpace(userID)

	if invoiceID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	inv, err := s.invoiceRepo.GetInvoiceByID(ctx, invoiceID)
	if err != nil {
		if errors.Is(err, domain.ErrInvoiceNotFound) {
			return nil, domain.ErrInvoiceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get invoice", err)
	}

	if inv.UserID != "" {
		if inv.UserID != userID {
			return nil, domain.ErrUnauthorized
		}
		return inv, nil
	}

	if inv.WorkspaceID != nil && *inv.WorkspaceID != "" && s.subscriptionHook != nil {
		if err = s.subscriptionHook.VerifySubjectAccess(ctx, *inv.WorkspaceID, userID); err != nil {
			if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrUnauthorized) {
				return nil, domain.ErrUnauthorized
			}
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
		}
		return inv, nil
	}

	return nil, domain.ErrUnauthorized
}

func (s *invoiceService) ListWorkspaceInvoices(ctx context.Context, workspaceID, userID string, filter ports.ListInvoicesFilter) (*ports.ListInvoicesResult, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, domain.ErrInvalidInput
	}

	filter.UserID = userID
	result, err := s.invoiceRepo.ListWorkspaceInvoices(ctx, filter)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list invoices", err)
	}

	return result, nil
}

func (s *invoiceService) CancelInvoice(ctx context.Context, invoiceID, userID string) (*domain.Invoice, error) {
	inv, err := s.GetInvoiceByID(ctx, invoiceID, userID)
	if err != nil {
		return nil, err
	}

	if inv.Status == domain.InvoiceStatusCancelled {
		return inv, nil
	}
	if inv.Status != domain.InvoiceStatusPending {
		return nil, utils.NewAppError(http.StatusBadRequest, "only pending invoices can be cancelled", nil)
	}

	inv.Status = domain.InvoiceStatusCancelled
	inv.UpdatedAt = time.Now().UTC()
	if err := s.invoiceRepo.UpdateInvoice(ctx, inv); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to cancel invoice", err)
	}

	if inv.VoucherID != nil && s.voucherSvc != nil {
		_ = s.voucherSvc.ReleaseVoucherReservation(ctx, inv.ID)
	}

	return inv, nil
}

func (s *invoiceService) applyPaidSubscription(ctx context.Context, inv *domain.Invoice, actorUserID, paymentMethod string) (*domain.Invoice, error) {
	targetUserID := strings.TrimSpace(inv.UserID)
	if targetUserID == "" {
		targetUserID = strings.TrimSpace(actorUserID)
	}
	if targetUserID == "" {
		return nil, domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByID(ctx, targetUserID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to find user", err)
	}

	now := time.Now().UTC()

	// Atomically claim the invoice first so concurrent callbacks/requests cannot
	// both apply the subscription. Only the winner proceeds.
	prevStatus, prevMethod, prevPaidAt, prevUpdatedAt := inv.Status, inv.PaymentMethod, inv.PaidAt, inv.UpdatedAt
	inv.Status = domain.InvoiceStatusPaid
	if paymentMethod != "" {
		inv.PaymentMethod = paymentMethod
	}
	inv.PaidAt = &now
	inv.UpdatedAt = now

	revertClaim := func() {
		inv.Status, inv.PaymentMethod, inv.PaidAt, inv.UpdatedAt = prevStatus, prevMethod, prevPaidAt, prevUpdatedAt
		if rbErr := s.invoiceRepo.UpdateInvoice(ctx, inv); rbErr != nil {
			log.Error().Err(rbErr).Str("invoice_id", inv.ID).Msg("Failed to revert invoice claim after subscription update failure")
		}
	}

	claimed, err := s.invoiceRepo.ClaimInvoicePaid(ctx, inv)
	if err != nil {
		inv.Status, inv.PaymentMethod, inv.PaidAt, inv.UpdatedAt = prevStatus, prevMethod, prevPaidAt, prevUpdatedAt
		log.Error().Err(err).Str("invoice_id", inv.ID).Msg("Failed to claim invoice as paid")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update invoice status", err)
	}
	if !claimed {
		inv.Status, inv.PaymentMethod, inv.PaidAt, inv.UpdatedAt = prevStatus, prevMethod, prevPaidAt, prevUpdatedAt
		return nil, domain.ErrInvoiceAlreadyPaid
	}

	invProducts := domain.NormalizeProducts(inv.Products, inv.Product)
	added := 30 * 24 * time.Hour
	if inv.PeriodStart != nil && inv.PeriodEnd != nil && inv.PeriodEnd.After(*inv.PeriodStart) {
		added = inv.PeriodEnd.Sub(*inv.PeriodStart)
	}

	if user.Subscriptions == nil {
		user.Subscriptions = make(map[string]*domain.ProductSubscription)
	}
	for _, prod := range invProducts {
		if prod == domain.ProductDB {
			user.DBPlan = domain.SubscriptionPlanPro
			if user.DBSubscriptionEndAt != nil && user.DBSubscriptionEndAt.After(now) {
				if user.DBCurrentPeriodStart == nil {
					start := now
					user.DBCurrentPeriodStart = &start
				}
				extended := user.DBSubscriptionEndAt.Add(added)
				user.DBSubscriptionEndAt = &extended
			} else if inv.PeriodStart != nil && inv.PeriodStart.After(now) {
				start := now
				end := now.Add(added)
				user.DBCurrentPeriodStart = &start
				user.DBSubscriptionEndAt = &end
			} else {
				user.DBCurrentPeriodStart = inv.PeriodStart
				user.DBSubscriptionEndAt = inv.PeriodEnd
			}
			user.Subscriptions[prod] = &domain.ProductSubscription{
				Plan:               user.DBPlan,
				CurrentPeriodStart: user.DBCurrentPeriodStart,
				SubscriptionEndAt:  user.DBSubscriptionEndAt,
			}
		} else if prod != domain.ProductAPI {
			sub := user.Subscriptions[prod]
			if sub == nil {
				sub = &domain.ProductSubscription{}
			}
			sub.Plan = domain.SubscriptionPlanPro
			if sub.SubscriptionEndAt != nil && sub.SubscriptionEndAt.After(now) {
				if sub.CurrentPeriodStart == nil {
					start := now
					sub.CurrentPeriodStart = &start
				}
				extended := sub.SubscriptionEndAt.Add(added)
				sub.SubscriptionEndAt = &extended
			} else if inv.PeriodStart != nil && inv.PeriodStart.After(now) {
				start := now
				end := now.Add(added)
				sub.CurrentPeriodStart = &start
				sub.SubscriptionEndAt = &end
			} else {
				sub.CurrentPeriodStart = inv.PeriodStart
				sub.SubscriptionEndAt = inv.PeriodEnd
			}
			user.Subscriptions[prod] = sub
		} else {
			user.Plan = domain.SubscriptionPlanPro
			if user.SubscriptionEndAt != nil && user.SubscriptionEndAt.After(now) {
				if user.CurrentPeriodStart == nil {
					start := now
					user.CurrentPeriodStart = &start
				}
				extended := user.SubscriptionEndAt.Add(added)
				user.SubscriptionEndAt = &extended
			} else if inv.PeriodStart != nil && inv.PeriodStart.After(now) {
				start := now
				end := now.Add(added)
				user.CurrentPeriodStart = &start
				user.SubscriptionEndAt = &end
			} else {
				user.CurrentPeriodStart = inv.PeriodStart
				user.SubscriptionEndAt = inv.PeriodEnd
			}
			user.Subscriptions[prod] = &domain.ProductSubscription{
				Plan:               user.Plan,
				CurrentPeriodStart: user.CurrentPeriodStart,
				SubscriptionEndAt:  user.SubscriptionEndAt,
			}
		}
	}
	user.UpdatedAt = now

	if err := s.userRepo.Update(ctx, user); err != nil {
		log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to update user subscription on invoice payment")
		// Release the claim so a retry (e.g. Duitku re-sending the callback) can succeed.
		revertClaim()
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update user subscription on payment", err)
	}

	if subStore, ok := s.userRepo.(userSubscriptionStore); ok {
		for _, product := range invProducts {
			sub := &domain.UserSubscription{
				UserID:  user.ID,
				Product: product,
				Plan:    domain.SubscriptionPlanPro,
			}
			if product == domain.ProductDB {
				sub.CurrentPeriodStart = user.DBCurrentPeriodStart
				sub.SubscriptionEndAt = user.DBSubscriptionEndAt
			} else if product != domain.ProductAPI {
				if s := user.Subscriptions[product]; s != nil {
					sub.CurrentPeriodStart = s.CurrentPeriodStart
					sub.SubscriptionEndAt = s.SubscriptionEndAt
				}
			} else {
				sub.CurrentPeriodStart = user.CurrentPeriodStart
				sub.SubscriptionEndAt = user.SubscriptionEndAt
			}
			if subErr := subStore.UpsertSubscription(ctx, sub); subErr != nil {
				log.Warn().Err(subErr).Str("user_id", user.ID).Str("product", product).Msg("Failed to upsert user_subscriptions record")
			}
		}
	}

	// Notify product modules so connected clients refresh subscription state
	if s.subscriptionHook != nil {
		s.subscriptionHook.OnSubscriptionChanged(ctx, user.ID, user.Plan, user.SubscriptionEndAt)
	}

	log.Info().Str("invoice_id", inv.ID).Str("user_id", user.ID).Str("type", string(inv.Type)).Msg("Invoice paid and user Pro subscription activated")
	return inv, nil
}

func (s *invoiceService) PayInvoice(ctx context.Context, invoiceID, userID, paymentMethod string) (*domain.Invoice, error) {
	invoiceID = strings.TrimSpace(invoiceID)
	userID = strings.TrimSpace(userID)

	if invoiceID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	inv, err := s.invoiceRepo.GetInvoiceByID(ctx, invoiceID)
	if err != nil {
		if errors.Is(err, domain.ErrInvoiceNotFound) {
			return nil, domain.ErrInvoiceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get invoice", err)
	}

	if inv.Status == domain.InvoiceStatusPaid {
		return nil, domain.ErrInvoiceAlreadyPaid
	}
	if inv.UserID != "" && inv.UserID != userID {
		return nil, domain.ErrUnauthorized
	}

	return s.applyPaidSubscription(ctx, inv, userID, paymentMethod)
}

func (s *invoiceService) PayInvoiceByCallback(ctx context.Context, invoiceID, paymentMethod string) (*domain.Invoice, error) {
	return s.payInvoiceByCallback(ctx, invoiceID, paymentMethod, nil)
}

func (s *invoiceService) PayInvoiceByCallbackWithAmount(ctx context.Context, invoiceID, paymentMethod string, paidAmount float64) (*domain.Invoice, error) {
	return s.payInvoiceByCallback(ctx, invoiceID, paymentMethod, &paidAmount)
}

func (s *invoiceService) payInvoiceByCallback(ctx context.Context, invoiceID, paymentMethod string, paidAmount *float64) (*domain.Invoice, error) {
	invoiceID = strings.TrimSpace(invoiceID)
	if invoiceID == "" {
		return nil, domain.ErrInvalidInput
	}

	inv, err := s.invoiceRepo.GetInvoiceByID(ctx, invoiceID)
	if err != nil {
		if errors.Is(err, domain.ErrInvoiceNotFound) {
			return nil, domain.ErrInvoiceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get invoice", err)
	}

	if paidAmount != nil && math.Abs(*paidAmount-inv.TotalAmount) >= 1.0 {
		return nil, utils.NewAppError(http.StatusBadRequest, "callback amount does not match invoice total", domain.ErrInvalidInput)
	}

	if inv.Status == domain.InvoiceStatusPaid {
		return inv, nil
	}

	paid, err := s.applyPaidSubscription(ctx, inv, "", paymentMethod)
	if errors.Is(err, domain.ErrInvoiceAlreadyPaid) {
		// A concurrent callback won the race; treat as idempotent success.
		return s.invoiceRepo.GetInvoiceByID(ctx, invoiceID)
	}
	return paid, err
}

func (s *invoiceService) GetPlans(ctx context.Context) ([]*domain.Plan, error) {
	if s.invoiceRepo != nil {
		dbPlans, err := s.invoiceRepo.GetPlans(ctx)
		if err == nil && len(dbPlans) > 0 {
			log.Info().Int("count", len(dbPlans)).Msg("Loaded plans from PostgreSQL database")
			return dbPlans, nil
		}
		if err != nil {
			log.Warn().Err(err).Msg("Failed to query plans from database repository, falling back")
		}
	}

	return defaultProPlans(), nil
}

func defaultProPlans() []*domain.Plan {
	return []*domain.Plan{
		{
			ID:            "plan_free",
			Name:          "Free",
			Type:          "free",
			MinSeats:      0,
			MaxSeats:      0,
			IncludedSeats: 0,
			Features: []string{
				"Local Offline Storage",
				"Client-side Zero-Knowledge Encryption",
				"Community Support",
			},
			Pricings: []domain.PlanPricing{
				{
					ID:                     "plan_free_monthly",
					PlanID:                 "plan_free",
					BillingPeriod:          "monthly",
					DurationDays:           30,
					OriginalPricePerSeat:   0.0,
					DiscountedPricePerSeat: 0.0,
					DiscountPercentage:     0.0,
					Currency:               "IDR",
				},
			},
		},
		{
			ID:            "plan_pro",
			Name:          "Pro",
			Type:          "pro",
			MinSeats:      0,
			MaxSeats:      0,
			IncludedSeats: 0,
			Features: []string{
				"Unlimited Team Members",
				"High-speed Cloud Sync",
				"Granular Role-based Access Controls",
				"Client-side End-to-End Encryption",
				"Priority Email & Community Support",
			},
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
	}
}

func addBillingDuration(start time.Time, billingPeriod string, durationDays int) time.Time {
	if durationDays > 0 {
		return start.AddDate(0, 0, durationDays)
	}
	if strings.EqualFold(billingPeriod, "yearly") {
		return start.AddDate(1, 0, 0)
	}
	return start.AddDate(0, 1, 0)
}

func (s *invoiceService) resolveUserProPlanPricing(ctx context.Context, planID, planPricingID, product string, reqPrice float64, invType domain.InvoiceType, user *domain.User) (string, string, float64, string, int, []string) {
	targetProduct := domain.NormalizeProduct(product)
	var plans []*domain.Plan
	if s.invoiceRepo != nil {
		if dbPlans, err := s.invoiceRepo.GetPlans(ctx); err == nil && len(dbPlans) > 0 {
			plans = dbPlans
		}
	}
	if len(plans) == 0 {
		plans = defaultProPlans()
	}

	var proMonthly, proYearly *domain.PlanPricing
	var proMonthlyProducts, proYearlyProducts []string
	for _, p := range plans {
		if p == nil || !domain.HasProduct(p.Products, p.Product, targetProduct) {
			continue
		}
		planProducts := domain.NormalizeProducts(p.Products, p.Product)
		for i := range p.Pricings {
			pr := p.Pricings[i]
			if planPricingID != "" && pr.ID == planPricingID {
				period := pr.BillingPeriod
				if period == "" {
					period = "monthly"
				}
				return p.ID, pr.ID, pr.DiscountedPricePerSeat, period, pr.DurationDays, planProducts
			}
			if planID != "" && (pr.ID == planID || (planPricingID == "" && p.ID == planID)) {
				period := pr.BillingPeriod
				if period == "" {
					period = "monthly"
				}
				return p.ID, pr.ID, pr.DiscountedPricePerSeat, period, pr.DurationDays, planProducts
			}
			if p.Type != "pro" {
				continue
			}
			if strings.EqualFold(pr.BillingPeriod, "yearly") {
				cp := pr
				proYearly = &cp
				proYearlyProducts = planProducts
			} else if proMonthly == nil {
				cp := pr
				proMonthly = &cp
				proMonthlyProducts = planProducts
			}
		}
	}

	if reqPrice > 0 {
		if proYearly != nil && math.Abs(reqPrice-proYearly.DiscountedPricePerSeat) < 0.01 {
			return proYearly.PlanID, proYearly.ID, proYearly.DiscountedPricePerSeat, "yearly", proYearly.DurationDays, proYearlyProducts
		}
		if proMonthly != nil && math.Abs(reqPrice-proMonthly.DiscountedPricePerSeat) < 0.01 {
			return proMonthly.PlanID, proMonthly.ID, proMonthly.DiscountedPricePerSeat, "monthly", proMonthly.DurationDays, proMonthlyProducts
		}
	}

	if user != nil && user.SubscriptionEndAt != nil && user.CurrentPeriodStart != nil && user.SubscriptionEndAt.Sub(*user.CurrentPeriodStart) > 60*24*time.Hour && proYearly != nil && proYearly.DiscountedPricePerSeat > 0 {
		return proYearly.PlanID, proYearly.ID, proYearly.DiscountedPricePerSeat, "yearly", proYearly.DurationDays, proYearlyProducts
	}
	if proMonthly != nil && proMonthly.DiscountedPricePerSeat > 0 {
		return proMonthly.PlanID, proMonthly.ID, proMonthly.DiscountedPricePerSeat, "monthly", proMonthly.DurationDays, proMonthlyProducts
	}
	return "plan_pro", "plan_pro_monthly", 30000.0, "monthly", 30, []string{targetProduct}
}
