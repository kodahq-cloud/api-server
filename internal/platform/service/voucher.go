package service

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

type voucherService struct {
	voucherRepo ports.VoucherRepository
	invoiceRepo ports.InvoiceRepository
}

func NewVoucherService(
	voucherRepo ports.VoucherRepository,
	invoiceRepo ports.InvoiceRepository,
) ports.VoucherService {
	return &voucherService{
		voucherRepo: voucherRepo,
		invoiceRepo: invoiceRepo,
	}
}

func normalizeVoucherCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func validateVoucherPayload(discountType domain.VoucherDiscountType, discountValue float64, trialDays, maxUsedPerUser, quota int, startDate, endDate time.Time) error {
	if discountType != domain.VoucherDiscountTypePercentage &&
		discountType != domain.VoucherDiscountTypeFixed &&
		discountType != domain.VoucherDiscountTypeFreeTrial {
		return utils.NewAppError(http.StatusBadRequest, "discount_type must be 'percentage', 'fixed', or 'free_trial'", nil)
	}
	if discountType == domain.VoucherDiscountTypeFreeTrial {
		if trialDays <= 0 {
			return utils.NewAppError(http.StatusBadRequest, "trial_days must be greater than 0 for free_trial voucher", nil)
		}
	} else {
		if discountValue <= 0 {
			return utils.NewAppError(http.StatusBadRequest, "discount_value must be greater than 0", nil)
		}
		if discountType == domain.VoucherDiscountTypePercentage && discountValue > 100 {
			return utils.NewAppError(http.StatusBadRequest, "percentage discount_value cannot exceed 100", nil)
		}
	}
	if maxUsedPerUser < 0 {
		return utils.NewAppError(http.StatusBadRequest, "max_used_per_user cannot be negative", nil)
	}
	if quota < 0 {
		return utils.NewAppError(http.StatusBadRequest, "quota cannot be negative", nil)
	}
	if endDate.Before(startDate) {
		return utils.NewAppError(http.StatusBadRequest, "end_date must be after start_date", nil)
	}
	return nil
}

func (s *voucherService) CreateVoucher(ctx context.Context, req domain.CreateVoucherRequest) (*domain.Voucher, error) {
	code := normalizeVoucherCode(req.Code)
	if len(code) < 2 || len(code) > 50 {
		return nil, utils.NewAppError(http.StatusBadRequest, "voucher code must be between 2 and 50 characters", nil)
	}
	if err := validateVoucherPayload(req.DiscountType, req.DiscountValue, req.TrialDays, req.MaxUsedPerUser, req.Quota, req.StartDate, req.EndDate); err != nil {
		return nil, err
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	discountValue := req.DiscountValue
	trialDays := req.TrialDays
	if req.DiscountType == domain.VoucherDiscountTypeFreeTrial {
		discountValue = 0
	} else {
		trialDays = 0
	}

	now := time.Now().UTC()
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.Must(uuid.NewRandom())
	}

	var planIDs, productCodes, pricingIDs []string
	if req.DiscountType == domain.VoucherDiscountTypeFreeTrial {
		productCodes = req.ProductCodes
	} else {
		pricingIDs = req.PricingIDs
		if len(pricingIDs) == 0 {
			planIDs = req.PlanIDs
		}
	}

	v := &domain.Voucher{
		ID:             id.String(),
		Code:           code,
		Description:    strings.TrimSpace(req.Description),
		DiscountType:   req.DiscountType,
		DiscountValue:  discountValue,
		TrialDays:      trialDays,
		MaxUsedPerUser: req.MaxUsedPerUser,
		Quota:          req.Quota,
		UsedCount:      0,
		StartDate:      req.StartDate.UTC(),
		EndDate:        req.EndDate.UTC(),
		IsActive:       isActive,
		PlanIDs:        planIDs,
		ProductCodes:   productCodes,
		PricingIDs:     pricingIDs,
		UserIDs:        req.UserIDs,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.voucherRepo.Create(ctx, v); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "voucher code already exists", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create voucher", err)
	}

	return s.voucherRepo.GetByID(ctx, v.ID)
}

func (s *voucherService) UpdateVoucher(ctx context.Context, id string, req domain.UpdateVoucherRequest) (*domain.Voucher, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, domain.ErrInvalidInput
	}

	code := normalizeVoucherCode(req.Code)
	if len(code) < 2 || len(code) > 50 {
		return nil, utils.NewAppError(http.StatusBadRequest, "voucher code must be between 2 and 50 characters", nil)
	}
	if err := validateVoucherPayload(req.DiscountType, req.DiscountValue, req.TrialDays, req.MaxUsedPerUser, req.Quota, req.StartDate, req.EndDate); err != nil {
		return nil, err
	}

	existing, err := s.voucherRepo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get voucher", err)
	}

	discountValue := req.DiscountValue
	trialDays := req.TrialDays
	if req.DiscountType == domain.VoucherDiscountTypeFreeTrial {
		discountValue = 0
	} else {
		trialDays = 0
	}

	existing.Code = code
	existing.Description = strings.TrimSpace(req.Description)
	existing.DiscountType = req.DiscountType
	existing.DiscountValue = discountValue
	existing.TrialDays = trialDays
	existing.MaxUsedPerUser = req.MaxUsedPerUser
	existing.Quota = req.Quota
	existing.StartDate = req.StartDate.UTC()
	existing.EndDate = req.EndDate.UTC()
	existing.IsActive = req.IsActive
	if req.DiscountType == domain.VoucherDiscountTypeFreeTrial {
		existing.ProductCodes = req.ProductCodes
		existing.PricingIDs = nil
		existing.PlanIDs = nil
	} else {
		existing.ProductCodes = nil
		existing.PricingIDs = req.PricingIDs
		if len(req.PricingIDs) == 0 {
			existing.PlanIDs = req.PlanIDs
		} else {
			existing.PlanIDs = nil
		}
	}
	existing.UserIDs = req.UserIDs
	existing.UpdatedAt = time.Now().UTC()

	if err := s.voucherRepo.Update(ctx, existing); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "voucher code already exists", err)
		}
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update voucher", err)
	}

	return s.voucherRepo.GetByID(ctx, id)
}

func (s *voucherService) DeleteVoucher(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.ErrInvalidInput
	}
	if err := s.voucherRepo.Delete(ctx, id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete voucher", err)
	}
	return nil
}

func (s *voucherService) GetVoucher(ctx context.Context, id string) (*domain.Voucher, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, domain.ErrInvalidInput
	}
	v, err := s.voucherRepo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get voucher", err)
	}
	return v, nil
}

func (s *voucherService) ListVouchers(ctx context.Context, filter domain.VoucherListFilter) (*domain.VoucherListResponse, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 {
		filter.Limit = 20
	}
	list, total, err := s.voucherRepo.List(ctx, filter)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list vouchers", err)
	}
	return &domain.VoucherListResponse{
		Vouchers: list,
		Total:    total,
		Page:     filter.Page,
		Limit:    filter.Limit,
	}, nil
}

func (s *voucherService) ValidateVoucher(ctx context.Context, code, planID, planPricingID, userID string) (*domain.ValidateVoucherResult, error) {
	code = normalizeVoucherCode(code)
	planID = strings.TrimSpace(planID)
	planPricingID = strings.TrimSpace(planPricingID)
	userID = strings.TrimSpace(userID)

	if code == "" {
		return &domain.ValidateVoucherResult{
			Valid:   false,
			Message: "Voucher code is required",
		}, nil
	}

	resolvedPlanID, resolvedPricingID, resolvedProduct, planPrice, err := s.resolvePlanPrice(ctx, planID, planPricingID)
	if err != nil || planPrice <= 0 {
		return &domain.ValidateVoucherResult{
			Valid:   false,
			Message: "Selected plan is not eligible for a voucher",
		}, nil
	}

	v, err := s.voucherRepo.GetByCode(ctx, code)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return &domain.ValidateVoucherResult{
				Valid:          false,
				Message:        "Voucher code not found",
				OriginalAmount: planPrice,
				FinalAmount:    planPrice,
			}, nil
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to validate voucher", err)
	}

	if !v.IsActive {
		return &domain.ValidateVoucherResult{
			Valid:          false,
			Message:        "Voucher is inactive",
			OriginalAmount: planPrice,
			FinalAmount:    planPrice,
		}, nil
	}

	now := time.Now().UTC()
	if now.Before(v.StartDate) {
		return &domain.ValidateVoucherResult{
			Valid:          false,
			Message:        "Voucher is not active yet",
			OriginalAmount: planPrice,
			FinalAmount:    planPrice,
		}, nil
	}
	if now.After(v.EndDate) {
		return &domain.ValidateVoucherResult{
			Valid:          false,
			Message:        "Voucher has expired",
			OriginalAmount: planPrice,
			FinalAmount:    planPrice,
		}, nil
	}

	if v.DiscountType == domain.VoucherDiscountTypeFreeTrial && len(v.ProductCodes) > 0 {
		allowed := containsStringFold(v.ProductCodes, resolvedProduct) ||
			(resolvedProduct == "" && containsStringFold(v.ProductCodes, "all"))
		if !allowed {
			return &domain.ValidateVoucherResult{
				Valid:          false,
				Message:        "Voucher is not valid for the selected product",
				OriginalAmount: planPrice,
				FinalAmount:    planPrice,
			}, nil
		}
	} else if v.DiscountType != domain.VoucherDiscountTypeFreeTrial && len(v.PricingIDs) > 0 {
		if !containsString(v.PricingIDs, resolvedPricingID) {
			return &domain.ValidateVoucherResult{
				Valid:          false,
				Message:        "Voucher is not valid for the selected pricing",
				OriginalAmount: planPrice,
				FinalAmount:    planPrice,
			}, nil
		}
	} else if len(v.PlanIDs) > 0 && !containsString(v.PlanIDs, resolvedPlanID) {
		return &domain.ValidateVoucherResult{
			Valid:          false,
			Message:        "Voucher is not valid for the selected plan",
			OriginalAmount: planPrice,
			FinalAmount:    planPrice,
		}, nil
	}

	if len(v.UserIDs) > 0 && !containsString(v.UserIDs, userID) {
		return &domain.ValidateVoucherResult{
			Valid:          false,
			Message:        "Voucher is not valid for your account",
			OriginalAmount: planPrice,
			FinalAmount:    planPrice,
		}, nil
	}

	if v.Quota > 0 && v.UsedCount >= v.Quota {
		return &domain.ValidateVoucherResult{
			Valid:          false,
			Message:        "Voucher quota has been reached",
			OriginalAmount: planPrice,
			FinalAmount:    planPrice,
		}, nil
	}

	if v.MaxUsedPerUser > 0 && userID != "" {
		usedByUser, err := s.voucherRepo.CountUserRedemptions(ctx, v.ID, userID)
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check voucher usage", err)
		}
		if usedByUser >= v.MaxUsedPerUser {
			return &domain.ValidateVoucherResult{
				Valid:          false,
				Message:        "You have reached the maximum usage limit for this voucher",
				OriginalAmount: planPrice,
				FinalAmount:    planPrice,
			}, nil
		}
	}

	return buildValidVoucherResult(v, planPrice), nil
}

func (s *voucherService) ReserveVoucher(ctx context.Context, code, planID, planPricingID, userID, invoiceID string) (*domain.ValidateVoucherResult, error) {
	code = normalizeVoucherCode(code)
	planID = strings.TrimSpace(planID)
	planPricingID = strings.TrimSpace(planPricingID)
	userID = strings.TrimSpace(userID)
	invoiceID = strings.TrimSpace(invoiceID)

	if code == "" {
		return &domain.ValidateVoucherResult{
			Valid:   false,
			Message: "Voucher code is required",
		}, nil
	}

	resolvedPlanID, resolvedPricingID, resolvedProduct, planPrice, err := s.resolvePlanPrice(ctx, planID, planPricingID)
	if err != nil || planPrice <= 0 {
		return &domain.ValidateVoucherResult{
			Valid:   false,
			Message: "Selected plan is not eligible for a voucher",
		}, nil
	}

	v, err := s.voucherRepo.ReserveVoucher(ctx, code, resolvedPlanID, resolvedPricingID, resolvedProduct, userID, invoiceID)
	if err != nil {
		var ve *domain.VoucherError
		if errors.As(err, &ve) {
			return &domain.ValidateVoucherResult{
				Valid:          false,
				Message:        ve.Message,
				OriginalAmount: planPrice,
				FinalAmount:    planPrice,
			}, nil
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to reserve voucher", err)
	}

	return buildValidVoucherResult(v, planPrice), nil
}

func (s *voucherService) ReleaseVoucherReservation(ctx context.Context, invoiceID string) error {
	if err := s.voucherRepo.ReleaseVoucherReservation(ctx, invoiceID); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to release voucher reservation", err)
	}
	return nil
}

func buildValidVoucherResult(v *domain.Voucher, planPrice float64) *domain.ValidateVoucherResult {
	var discountAmount float64
	switch v.DiscountType {
	case domain.VoucherDiscountTypeFreeTrial:
		discountAmount = planPrice
	case domain.VoucherDiscountTypePercentage:
		discountAmount = math.Round(planPrice * (v.DiscountValue / 100.0))
	default:
		discountAmount = v.DiscountValue
	}
	if discountAmount > planPrice {
		discountAmount = planPrice
	}
	if discountAmount < 0 {
		discountAmount = 0
	}
	finalAmount := math.Max(0, planPrice-discountAmount)

	return &domain.ValidateVoucherResult{
		Valid:          true,
		Message:        "Voucher applied successfully",
		VoucherID:      v.ID,
		Code:           v.Code,
		Description:    v.Description,
		DiscountType:   v.DiscountType,
		DiscountValue:  v.DiscountValue,
		TrialDays:      v.TrialDays,
		OriginalAmount: planPrice,
		DiscountAmount: discountAmount,
		FinalAmount:    finalAmount,
	}
}

func (s *voucherService) resolvePlanPrice(ctx context.Context, planID, planPricingID string) (string, string, string, float64, error) {
	var plans []*domain.Plan
	if s.invoiceRepo != nil {
		if dbPlans, err := s.invoiceRepo.GetPlans(ctx); err == nil && len(dbPlans) > 0 {
			plans = dbPlans
		}
	}
	if len(plans) == 0 {
		plans = defaultProPlans()
	}
	for _, p := range plans {
		if p == nil {
			continue
		}
		prod := ""
		if p.ProductID != nil {
			pid := strings.TrimSpace(*p.ProductID)
			if code := domain.ReleaseProductCodeFromIDIfKnown(pid); code != "" {
				prod = code
			} else {
				prod = pid
			}
		}
		for _, pr := range p.Pricings {
			if planPricingID != "" && pr.ID == planPricingID {
				return p.ID, pr.ID, prod, pr.DiscountedPricePerSeat, nil
			}
			if planID != "" && pr.ID == planID {
				return p.ID, pr.ID, prod, pr.DiscountedPricePerSeat, nil
			}
		}
		if planID != "" && p.ID == planID && len(p.Pricings) > 0 {
			return p.ID, p.Pricings[0].ID, prod, p.Pricings[0].DiscountedPricePerSeat, nil
		}
	}
	return "", "", "", 0, domain.ErrNotFound
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func containsStringFold(list []string, target string) bool {
	for _, item := range list {
		if strings.EqualFold(item, target) {
			return true
		}
	}
	return false
}
