package service

import (
	"encoding/json"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type invoiceService struct {
	invoiceRepo   ports.InvoiceRepository
	workspaceRepo ports.WorkspaceRepository
	userRepo      ports.UserRepository
	eventBus      ports.EventBus
	voucherSvc    ports.VoucherService
}

func NewInvoiceService(
	invoiceRepo ports.InvoiceRepository,
	workspaceRepo ports.WorkspaceRepository,
	userRepo ports.UserRepository,
	eventBus ports.EventBus,
) ports.InvoiceService {
	return &invoiceService{
		invoiceRepo:   invoiceRepo,
		workspaceRepo: workspaceRepo,
		userRepo:      userRepo,
		eventBus:      eventBus,
	}
}

func NewInvoiceServiceWithVoucher(
	invoiceRepo ports.InvoiceRepository,
	workspaceRepo ports.WorkspaceRepository,
	userRepo ports.UserRepository,
	eventBus ports.EventBus,
	voucherSvc ports.VoucherService,
) ports.InvoiceService {
	return &invoiceService{
		invoiceRepo:   invoiceRepo,
		workspaceRepo: workspaceRepo,
		userRepo:      userRepo,
		eventBus:      eventBus,
		voucherSvc:    voucherSvc,
	}
}

// publishSubscriptionChanged notifies connected clients that the workspace subscription changed (paid, renewed, or expired state lifted).
func (s *invoiceService) publishSubscriptionChanged(ctx context.Context, ws *domain.Workspace, userID string) {
	if s.eventBus == nil || ws == nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"workspace_id":        ws.ID,
		"type":                ws.Type,
		"seats":               ws.Seats,
		"subscription_end_at": ws.SubscriptionEndAt,
	})
	if err := s.eventBus.PublishWorkspaceEvent(ctx, ws.ID, &pb.WorkspaceEvent{
		EventId:     uuid.NewString(),
		Type:        pb.EventType_EVENT_TYPE_SUBSCRIPTION_CHANGED,
		WorkspaceId: ws.ID,
		UserId:      userID,
		PayloadJson: string(payload),
		Timestamp:   time.Now().UTC().Unix(),
	}); err != nil {
		log.Warn().Err(err).Str("workspace_id", ws.ID).Msg("Failed to publish subscription changed event")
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

	resolvedPlanID, resolvedPrice, billingPeriod := s.resolveUserProPlanPricing(ctx, req.PlanID, req.Price, req.Type, user)
	req.Price = resolvedPrice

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
		vres, verr := s.voucherSvc.ReserveVoucher(ctx, code, resolvedPlanID, userID, invID.String())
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
			pEnd = addBillingPeriod(pStart, billingPeriod)
		}
		periodStart = &pStart
		periodEnd = &pEnd

	case domain.InvoiceTypeRenewal:
		var pStart time.Time
		if user.SubscriptionEndAt != nil && user.SubscriptionEndAt.After(now) {
			pStart = *user.SubscriptionEndAt
		} else {
			pStart = now
		}
		var pEnd time.Time
		if trialDays > 0 {
			pEnd = pStart.AddDate(0, 0, trialDays)
		} else {
			pEnd = addBillingPeriod(pStart, billingPeriod)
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

	inv := &domain.Invoice{
		ID:             invID.String(),
		UserID:         userID,
		WorkspaceID:    wsIDPtr,
		PlanID:         resolvedPlanID,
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

	if inv.WorkspaceID != nil && *inv.WorkspaceID != "" {
		if _, err = s.workspaceRepo.GetWorkspaceUser(ctx, *inv.WorkspaceID, userID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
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
	user.Plan = domain.SubscriptionPlanPro
	if user.CurrentPeriodStart == nil || user.SubscriptionEndAt == nil || !user.SubscriptionEndAt.After(now) {
		user.CurrentPeriodStart = inv.PeriodStart
	}
	if user.SubscriptionEndAt != nil && user.SubscriptionEndAt.After(now) && inv.PeriodStart != nil && inv.PeriodEnd != nil {
		added := inv.PeriodEnd.Sub(*inv.PeriodStart)
		extended := user.SubscriptionEndAt.Add(added)
		user.SubscriptionEndAt = &extended
	} else {
		user.SubscriptionEndAt = inv.PeriodEnd
	}
	user.UpdatedAt = now

	if err := s.userRepo.Update(ctx, user); err != nil {
		log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to update user subscription on invoice payment")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update user subscription on payment", err)
	}

	inv.Status = domain.InvoiceStatusPaid
	if paymentMethod != "" {
		inv.PaymentMethod = paymentMethod
	}
	inv.PaidAt = &now
	inv.UpdatedAt = now

	if err := s.invoiceRepo.UpdateInvoice(ctx, inv); err != nil {
		log.Error().Err(err).Str("invoice_id", inv.ID).Msg("Failed to update invoice status to paid")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update invoice status", err)
	}

	// Notify user's workspaces so connected desktop clients refresh subscription state
	if s.eventBus != nil && s.workspaceRepo != nil {
		if workspaces, wErr := s.workspaceRepo.ListUserWorkspaces(ctx, user.ID, nil); wErr == nil {
			payload, _ := json.Marshal(map[string]any{
				"user_id":             user.ID,
				"plan":                user.Plan,
				"subscription_end_at": user.SubscriptionEndAt,
			})
			for _, ws := range workspaces {
				_ = s.eventBus.PublishWorkspaceEvent(ctx, ws.ID, &pb.WorkspaceEvent{
					EventId:     uuid.NewString(),
					Type:        pb.EventType_EVENT_TYPE_SUBSCRIPTION_CHANGED,
					WorkspaceId: ws.ID,
					UserId:      user.ID,
					PayloadJson: string(payload),
					Timestamp:   now.Unix(),
				})
			}
		}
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

	if inv.Status == domain.InvoiceStatusPaid {
		return inv, nil
	}

	return s.applyPaidSubscription(ctx, inv, "", paymentMethod)
}

func (s *invoiceService) GetPlans(ctx context.Context) ([]*domain.PlanPricing, error) {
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

func defaultProPlans() []*domain.PlanPricing {
	return []*domain.PlanPricing{
		{
			ID:                     "plan_free",
			Name:                   "Free",
			Type:                   "free",
			OriginalPricePerSeat:   0.0,
			DiscountedPricePerSeat: 0.0,
			DiscountPercentage:     0.0,
			MinSeats:               0,
			MaxSeats:               0,
			IncludedSeats:          0,
			Currency:               "IDR",
			BillingPeriod:          "monthly",
			Features: []string{
				"Local SQLite Storage",
				"Client-side Zero-Knowledge Encryption",
				"Community Support",
			},
		},
		{
			ID:                     "plan_pro",
			Name:                   "Pro (Bulanan)",
			Type:                   "pro",
			OriginalPricePerSeat:   60000.0,
			DiscountedPricePerSeat: 30000.0,
			DiscountPercentage:     50.0,
			MinSeats:               0,
			MaxSeats:               0,
			IncludedSeats:          0,
			Currency:               "IDR",
			BillingPeriod:          "monthly",
			Features: []string{
				"Unlimited Team Members",
				"High-speed Cloud Sync",
				"Granular Role-based Access Controls",
				"Client-side RSA-4096 & AES-256 Encryption",
				"Priority Email & Community Support",
			},
		},
		{
			ID:                     "plan_pro_yearly",
			Name:                   "Pro (Tahunan)",
			Type:                   "pro",
			OriginalPricePerSeat:   720000.0,
			DiscountedPricePerSeat: 300000.0,
			DiscountPercentage:     58.33,
			MinSeats:               0,
			MaxSeats:               0,
			IncludedSeats:          0,
			Currency:               "IDR",
			BillingPeriod:          "yearly",
			Features: []string{
				"Unlimited Team Members",
				"High-speed Cloud Sync",
				"Granular Role-based Access Controls",
				"Client-side RSA-4096 & AES-256 Encryption",
				"Priority Email & Community Support",
				"Hemat 2 Bulan (Bayar 10 Bulan)",
			},
		},
	}
}

func addBillingPeriod(start time.Time, billingPeriod string) time.Time {
	if strings.EqualFold(billingPeriod, "yearly") {
		return start.AddDate(1, 0, 0)
	}
	return start.AddDate(0, 1, 0)
}

func applyRenewalToWorkspace(ws *domain.Workspace, inv *domain.Invoice, now time.Time) {
	if ws.CurrentPeriodStart == nil || ws.SubscriptionEndAt == nil || !ws.SubscriptionEndAt.After(now) {
		ws.CurrentPeriodStart = inv.PeriodStart
	}
	if ws.SubscriptionEndAt != nil && ws.SubscriptionEndAt.After(now) && inv.PeriodStart != nil && inv.PeriodEnd != nil {
		added := inv.PeriodEnd.Sub(*inv.PeriodStart)
		extended := ws.SubscriptionEndAt.Add(added)
		ws.SubscriptionEndAt = &extended
	} else {
		ws.SubscriptionEndAt = inv.PeriodEnd
	}
	if inv.Seats > 0 {
		ws.Seats = inv.Seats
	}
	ws.Status = domain.WorkspaceStatusActive
	ws.UpdatedAt = now
}

func isYearlyWorkspaceCycle(ws *domain.Workspace) bool {
	if ws == nil || ws.SubscriptionEndAt == nil {
		return false
	}
	if time.Until(*ws.SubscriptionEndAt) > 60*24*time.Hour {
		return true
	}
	if ws.CurrentPeriodStart != nil && ws.SubscriptionEndAt.Sub(*ws.CurrentPeriodStart) > 60*24*time.Hour {
		return true
	}
	return false
}

func (s *invoiceService) resolveUserProPlanPricing(ctx context.Context, planID string, reqPrice float64, invType domain.InvoiceType, user *domain.User) (string, float64, string) {
	var plans []*domain.PlanPricing
	if s.invoiceRepo != nil {
		if dbPlans, err := s.invoiceRepo.GetPlans(ctx); err == nil && len(dbPlans) > 0 {
			plans = dbPlans
		}
	}
	if len(plans) == 0 {
		plans = defaultProPlans()
	}

	var proMonthly, proYearly *domain.PlanPricing
	for _, p := range plans {
		if p == nil || p.Type != "pro" {
			continue
		}
		if planID != "" && p.ID == planID {
			period := p.BillingPeriod
			if period == "" {
				period = "monthly"
			}
			return p.ID, p.DiscountedPricePerSeat, period
		}
		if strings.EqualFold(p.BillingPeriod, "yearly") {
			proYearly = p
		} else if proMonthly == nil {
			proMonthly = p
		}
	}

	if reqPrice > 0 {
		if proYearly != nil && math.Abs(reqPrice-proYearly.DiscountedPricePerSeat) < 0.01 {
			return proYearly.ID, proYearly.DiscountedPricePerSeat, "yearly"
		}
		if proMonthly != nil && math.Abs(reqPrice-proMonthly.DiscountedPricePerSeat) < 0.01 {
			return proMonthly.ID, proMonthly.DiscountedPricePerSeat, "monthly"
		}
		return "plan_pro", reqPrice, "monthly"
	}

	if user != nil && user.SubscriptionEndAt != nil && user.CurrentPeriodStart != nil && user.SubscriptionEndAt.Sub(*user.CurrentPeriodStart) > 60*24*time.Hour && proYearly != nil && proYearly.DiscountedPricePerSeat > 0 {
		return proYearly.ID, proYearly.DiscountedPricePerSeat, "yearly"
	}
	if proMonthly != nil && proMonthly.DiscountedPricePerSeat > 0 {
		return proMonthly.ID, proMonthly.DiscountedPricePerSeat, "monthly"
	}
	return "plan_pro", 30000.0, "monthly"
}
