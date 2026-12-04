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

	if workspaceID == "" || userID == "" || req.Seats <= 0 {
		return nil, domain.ErrInvalidInput
	}
	if req.Price <= 0 {
		if s.invoiceRepo != nil {
			proPlan, err := s.invoiceRepo.GetPlanByType(ctx, "pro")
			if err == nil && proPlan != nil && proPlan.DiscountedPricePerSeat > 0 {
				req.Price = proPlan.DiscountedPricePerSeat
			}
		}
		if req.Price <= 0 {
			req.Price = 150000.0 // Default Rp 150.000 / seat / month
		}
	}

	// Verify user is owner or admin of the workspace
	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	if member.Role != domain.WorkspaceRoleOwner && member.Role != domain.WorkspaceRoleAdmin {
		return nil, utils.NewAppError(http.StatusForbidden, "only owner or admin can create invoices", domain.ErrUnauthorized)
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	now := time.Now().UTC()
	var periodStart, periodEnd *time.Time
	var totalAmount float64

	switch req.Type {
	case domain.InvoiceTypeSubscription:
		pStart := now
		pEnd := now.AddDate(0, 1, 0)
		periodStart = &pStart
		periodEnd = &pEnd
		totalAmount = float64(req.Seats) * req.Price

	case domain.InvoiceTypeAddon:
		if ws.Type != domain.WorkspaceTypePro || ws.SubscriptionEndAt == nil || !ws.SubscriptionEndAt.After(now) {
			return nil, domain.ErrInvalidInvoiceType
		}

		if ws.CurrentPeriodStart == nil {
			pStart := now
			ws.CurrentPeriodStart = &pStart
		}

		cycleDuration := ws.SubscriptionEndAt.Sub(*ws.CurrentPeriodStart)
		remaining := ws.SubscriptionEndAt.Sub(now)

		if remaining <= 0 || cycleDuration <= 0 {
			return nil, domain.ErrWorkspaceExpired
		}

		ratio := remaining.Seconds() / cycleDuration.Seconds()
		if ratio > 1.0 {
			ratio = 1.0
		}
		if ratio < 0.0 {
			ratio = 0.0
		}

		// Calculate prorated price rounded to 2 decimal places
		rawAmount := (float64(req.Seats) * req.Price) * ratio
		totalAmount = math.Round(rawAmount*100) / 100

		pStart := now
		periodStart = &pStart
		periodEnd = ws.SubscriptionEndAt

	case domain.InvoiceTypeRenewal:
		if ws.Type != domain.WorkspaceTypePro {
			return nil, domain.ErrInvalidInvoiceType
		}

		var pStart time.Time
		if ws.SubscriptionEndAt != nil && ws.SubscriptionEndAt.After(now) {
			pStart = *ws.SubscriptionEndAt
		} else {
			pStart = now
		}
		pEnd := pStart.AddDate(0, 1, 0)
		periodStart = &pStart
		periodEnd = &pEnd
		totalAmount = float64(req.Seats) * req.Price

	default:
		return nil, domain.ErrInvalidInvoiceType
	}

	invID, err := uuid.NewV7()
	if err != nil {
		invID = uuid.Must(uuid.NewRandom())
	}

	inv := &domain.Invoice{
		ID:            invID.String(),
		WorkspaceID:   workspaceID,
		Type:          req.Type,
		Seats:         req.Seats,
		Price:         req.Price,
		TotalAmount:   totalAmount,
		PeriodStart:   periodStart,
		PeriodEnd:     periodEnd,
		Status:        domain.InvoiceStatusPending,
		PaymentMethod: req.PaymentMethod,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := s.invoiceRepo.CreateInvoice(ctx, inv); err != nil {
		log.Error().Err(err).Str("workspace_id", workspaceID).Msg("Failed to create invoice")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create invoice", err)
	}

	log.Info().Str("invoice_id", inv.ID).Str("workspace_id", workspaceID).Str("type", string(inv.Type)).Msg("Invoice created successfully")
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

	// Verify user is member of the workspace
	_, err = s.workspaceRepo.GetWorkspaceUser(ctx, inv.WorkspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	return inv, nil
}

func (s *invoiceService) ListWorkspaceInvoices(ctx context.Context, workspaceID, userID string, filter ports.ListInvoicesFilter) (*ports.ListInvoicesResult, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)

	if workspaceID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	// Verify user is member of workspace
	_, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	filter.WorkspaceID = workspaceID
	result, err := s.invoiceRepo.ListWorkspaceInvoices(ctx, filter)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list invoices", err)
	}

	return result, nil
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

	// Verify user is owner or admin
	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, inv.WorkspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	if member.Role != domain.WorkspaceRoleOwner && member.Role != domain.WorkspaceRoleAdmin {
		return nil, utils.NewAppError(http.StatusForbidden, "only owner or admin can pay invoices", domain.ErrUnauthorized)
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, inv.WorkspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	now := time.Now().UTC()

	// Apply workspace changes based on invoice type
	switch inv.Type {
	case domain.InvoiceTypeSubscription:
		ws.Type = domain.WorkspaceTypePro
		ws.Seats = inv.Seats
		ws.CurrentPeriodStart = inv.PeriodStart
		ws.SubscriptionEndAt = inv.PeriodEnd
		ws.Status = domain.WorkspaceStatusActive
		ws.UpdatedAt = now

	case domain.InvoiceTypeAddon:
		ws.Seats += inv.Seats
		ws.UpdatedAt = now

	case domain.InvoiceTypeRenewal:
		ws.CurrentPeriodStart = inv.PeriodStart
		ws.SubscriptionEndAt = inv.PeriodEnd
		if inv.Seats > 0 {
			ws.Seats = inv.Seats
		}
		ws.Status = domain.WorkspaceStatusActive
		ws.UpdatedAt = now
	}

	if err := s.workspaceRepo.UpdateWorkspace(ctx, ws); err != nil {
		log.Error().Err(err).Str("workspace_id", ws.ID).Msg("Failed to update workspace on invoice payment")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update workspace on payment", err)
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

	log.Info().Str("invoice_id", inv.ID).Str("workspace_id", ws.ID).Str("type", string(inv.Type)).Msg("Invoice paid and workspace updated successfully")
	s.publishSubscriptionChanged(ctx, ws, userID)
	return inv, nil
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

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, inv.WorkspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	now := time.Now().UTC()

	// Apply workspace changes based on invoice type
	switch inv.Type {
	case domain.InvoiceTypeSubscription:
		ws.Type = domain.WorkspaceTypePro
		ws.Seats = inv.Seats
		ws.CurrentPeriodStart = inv.PeriodStart
		ws.SubscriptionEndAt = inv.PeriodEnd
		ws.Status = domain.WorkspaceStatusActive
		ws.UpdatedAt = now

	case domain.InvoiceTypeAddon:
		ws.Seats += inv.Seats
		ws.UpdatedAt = now

	case domain.InvoiceTypeRenewal:
		ws.CurrentPeriodStart = inv.PeriodStart
		ws.SubscriptionEndAt = inv.PeriodEnd
		if inv.Seats > 0 {
			ws.Seats = inv.Seats
		}
		ws.Status = domain.WorkspaceStatusActive
		ws.UpdatedAt = now
	}

	if err := s.workspaceRepo.UpdateWorkspace(ctx, ws); err != nil {
		log.Error().Err(err).Str("workspace_id", ws.ID).Msg("Failed to update workspace on callback invoice payment")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update workspace on payment", err)
	}

	inv.Status = domain.InvoiceStatusPaid
	if paymentMethod != "" {
		inv.PaymentMethod = paymentMethod
	}
	inv.PaidAt = &now
	inv.UpdatedAt = now

	if err := s.invoiceRepo.UpdateInvoice(ctx, inv); err != nil {
		log.Error().Err(err).Str("invoice_id", inv.ID).Msg("Failed to update invoice status to paid via callback")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update invoice status", err)
	}

	log.Info().Str("invoice_id", inv.ID).Str("workspace_id", ws.ID).Msg("Invoice paid via callback successfully")
	s.publishSubscriptionChanged(ctx, ws, "")
	return inv, nil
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

	plans := []*domain.PlanPricing{
		{
			ID:                     "plan_free",
			Name:                   "Free",
			Type:                   "free",
			OriginalPricePerSeat:   0.0,
			DiscountedPricePerSeat: 0.0,
			DiscountPercentage:     0.0,
			MinSeats:               1,
			MaxSeats:               2,
			IncludedSeats:          2,
			Currency:               "IDR",
			BillingPeriod:          "monthly",
			Features: []string{
				"Up to 2 Team Members",
				"Local SQLite Storage",
				"Client-side Zero-Knowledge Encryption",
				"Community Support",
			},
		},
		{
			ID:                     "plan_pro",
			Name:                   "Pro",
			Type:                   "pro",
			OriginalPricePerSeat:   50000.0,
			DiscountedPricePerSeat: 25000.0,
			DiscountPercentage:     50.0,
			MinSeats:               1,
			MaxSeats:               1000,
			IncludedSeats:          1,
			Currency:               "IDR",
			BillingPeriod:          "monthly",
			Features: []string{
				"Unlimited Team Members & Seats",
				"High-speed Cloud Sync",
				"Granular Role-based Access Controls",
				"Client-side RSA-4096 & AES-256 Encryption",
				"Priority Email & Community Support",
			},
		},
	}
	return plans, nil
}
