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
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
	"github.com/rs/zerolog/log"
)

type adminService struct {
	repo        ports.AdminRepository
	tokenMaker  ports.TokenMaker
	cfg         *config.Config
	emailSender ports.EmailSender
	cacheStore  ports.CacheStore
	invoiceSvc  ports.InvoiceService
	sessionRepo ports.SessionRepository
}

func NewAdminService(repo ports.AdminRepository, tokenMaker ports.TokenMaker, cfg *config.Config) ports.AdminService {
	return &adminService{
		repo:       repo,
		tokenMaker: tokenMaker,
		cfg:        cfg,
	}
}

func NewAdminServiceWithEmail(repo ports.AdminRepository, tokenMaker ports.TokenMaker, cfg *config.Config, emailSender ports.EmailSender) ports.AdminService {
	return &adminService{
		repo:        repo,
		tokenMaker:  tokenMaker,
		cfg:         cfg,
		emailSender: emailSender,
	}
}

func NewAdminServiceWithCache(repo ports.AdminRepository, tokenMaker ports.TokenMaker, cfg *config.Config, emailSender ports.EmailSender, cacheStore ports.CacheStore) ports.AdminService {
	return &adminService{
		repo:        repo,
		tokenMaker:  tokenMaker,
		cfg:         cfg,
		emailSender: emailSender,
		cacheStore:  cacheStore,
	}
}

func NewAdminServiceFull(repo ports.AdminRepository, tokenMaker ports.TokenMaker, cfg *config.Config, emailSender ports.EmailSender, cacheStore ports.CacheStore, invoiceSvc ports.InvoiceService, sessionRepo ports.SessionRepository) ports.AdminService {
	return &adminService{
		repo:        repo,
		tokenMaker:  tokenMaker,
		cfg:         cfg,
		emailSender: emailSender,
		cacheStore:  cacheStore,
		invoiceSvc:  invoiceSvc,
		sessionRepo: sessionRepo,
	}
}

const (
	adminAccessTokenDuration  = 1 * time.Hour
	adminRefreshTokenDuration = 48 * time.Hour
	adminRefreshTokenRole     = "admin_refresh"
)

func (s *adminService) issueAdminTokens(ctx context.Context, admin *domain.Admin) (*domain.AdminLoginResponse, error) {
	accessToken, _, err := s.tokenMaker.CreateTokenWithRole(admin.ID, "admin", adminAccessTokenDuration)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate admin token", err)
	}

	refreshToken, refreshPayload, err := s.tokenMaker.CreateTokenWithRole(admin.ID, adminRefreshTokenRole, adminRefreshTokenDuration)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate admin refresh token", err)
	}

	if s.cacheStore != nil {
		if err := s.cacheStore.SetRefreshToken(ctx, "admin:"+refreshPayload.ID, admin.ID, adminRefreshTokenDuration); err != nil {
			log.Warn().Err(err).Str("admin_id", admin.ID).Msg("Failed to store admin refresh token in cache")
		}
	}

	return &domain.AdminLoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(adminAccessTokenDuration.Seconds()),
		Admin:        *admin,
	}, nil
}

const (
	adminMaxLoginAttempts     = 5
	adminLoginLockoutDuration = 15 * time.Minute
)

func (s *adminService) Login(ctx context.Context, req domain.AdminLoginRequest) (*domain.AdminLoginResponse, error) {
	emailKey := "admin:" + strings.ToLower(strings.TrimSpace(req.Email))
	if s.cacheStore != nil {
		if unlockAt, err := s.cacheStore.GetLoginLockout(ctx, emailKey); err == nil && unlockAt != nil {
			return nil, utils.NewAppError(http.StatusTooManyRequests, "account temporarily locked due to too many failed login attempts", domain.ErrAccountLocked)
		}
	}

	admin, err := s.repo.GetAdminByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusUnauthorized, "invalid email or password", domain.ErrUnauthorized)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to look up admin", err)
	}

	if !admin.IsActive {
		return nil, utils.NewAppError(http.StatusForbidden, "admin account is inactive", domain.ErrForbidden)
	}

	if err := security.CheckPassword(req.Password, admin.Password); err != nil {
		if s.cacheStore != nil {
			attempts, incErr := s.cacheStore.IncrementFailedLoginAttempts(ctx, emailKey, adminLoginLockoutDuration)
			if incErr == nil && attempts >= adminMaxLoginAttempts {
				unlockAt := time.Now().UTC().Add(adminLoginLockoutDuration)
				_ = s.cacheStore.SetLoginLockout(ctx, emailKey, unlockAt, adminLoginLockoutDuration)
				_ = s.cacheStore.ResetFailedLoginAttempts(ctx, emailKey)
			}
		}
		return nil, utils.NewAppError(http.StatusUnauthorized, "invalid email or password", domain.ErrUnauthorized)
	}

	if s.cacheStore != nil {
		_ = s.cacheStore.ResetFailedLoginAttempts(ctx, emailKey)
	}
	_ = s.repo.UpdateAdminLastLogin(ctx, admin.ID)
	return s.issueAdminTokens(ctx, admin)
}

func (s *adminService) Logout(ctx context.Context, refreshToken string) error {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" || s.cacheStore == nil || s.tokenMaker == nil {
		return nil
	}
	payload, err := s.tokenMaker.VerifyToken(refreshToken)
	if err != nil || payload == nil || payload.Role != adminRefreshTokenRole {
		return nil
	}
	_ = s.cacheStore.DeleteRefreshToken(ctx, "admin:"+payload.ID)
	return nil
}

func (s *adminService) RefreshToken(ctx context.Context, req domain.AdminRefreshTokenRequest) (*domain.AdminLoginResponse, error) {
	payload, err := s.tokenMaker.VerifyToken(strings.TrimSpace(req.RefreshToken))
	if err != nil {
		return nil, utils.NewAppError(http.StatusUnauthorized, "invalid or expired refresh token", domain.ErrUnauthorized)
	}
	if payload.Role != adminRefreshTokenRole {
		return nil, utils.NewAppError(http.StatusUnauthorized, "invalid refresh token role", domain.ErrUnauthorized)
	}

	if s.cacheStore != nil {
		storedAdminID, err := s.cacheStore.GetRefreshToken(ctx, "admin:"+payload.ID)
		if err != nil || storedAdminID != payload.UserID {
			return nil, utils.NewAppError(http.StatusUnauthorized, "refresh token has been revoked or expired", domain.ErrUnauthorized)
		}
		_ = s.cacheStore.DeleteRefreshToken(ctx, "admin:"+payload.ID)
	}

	admin, err := s.repo.GetAdminByID(ctx, payload.UserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusUnauthorized, "admin not found", domain.ErrUnauthorized)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to look up admin", err)
	}
	if !admin.IsActive {
		return nil, utils.NewAppError(http.StatusForbidden, "admin account is inactive", domain.ErrForbidden)
	}

	return s.issueAdminTokens(ctx, admin)
}

func (s *adminService) GetProfile(ctx context.Context, adminID string) (*domain.Admin, error) {
	admin, err := s.repo.GetAdminByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "admin not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get admin profile", err)
	}
	return admin, nil
}

func (s *adminService) UpdateProfile(ctx context.Context, adminID string, req domain.AdminUpdateProfileRequest) (*domain.Admin, error) {
	admin, err := s.repo.GetAdminByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "admin not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to look up admin", err)
	}

	newName := strings.TrimSpace(req.Name)
	newEmail := strings.TrimSpace(req.Email)
	if newName == "" && newEmail == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "name or email is required", domain.ErrInvalidInput)
	}

	if newName == "" {
		newName = admin.Name
	}
	if newEmail == "" {
		newEmail = admin.Email
	}

	if !strings.EqualFold(newEmail, admin.Email) {
		existing, err := s.repo.GetAdminByEmail(ctx, newEmail)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify email availability", err)
		}
		if existing != nil && existing.ID != admin.ID {
			return nil, utils.NewAppError(http.StatusConflict, "email already in use", domain.ErrInvalidInput)
		}
	}

	updated, err := s.repo.UpdateAdminProfile(ctx, admin.ID, newName, newEmail)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "admin not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update admin profile", err)
	}
	return updated, nil
}

func (s *adminService) ChangePassword(ctx context.Context, adminID string, req domain.AdminChangePasswordRequest) error {
	admin, err := s.repo.GetAdminByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return utils.NewAppError(http.StatusNotFound, "admin not found", err)
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to look up admin", err)
	}

	if err := security.CheckPassword(req.CurrentPassword, admin.Password); err != nil {
		return utils.NewAppError(http.StatusUnauthorized, "invalid current password", domain.ErrUnauthorized)
	}

	hashed, err := security.HashPassword(req.NewPassword)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to hash new password", err)
	}

	if err := s.repo.UpdateAdminPassword(ctx, admin.ID, hashed); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return utils.NewAppError(http.StatusNotFound, "admin not found", err)
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to update password", err)
	}
	return nil
}

func (s *adminService) ListUsers(ctx context.Context, filter domain.AdminUserListFilter) (*domain.AdminUserListResponse, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit <= 0 {
		filter.Limit = 20
	} else if filter.Limit > 100 {
		filter.Limit = 100
	}

	users, total, err := s.repo.ListUsers(ctx, filter)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list users", err)
	}
	if users == nil {
		users = []domain.AdminUserSummary{}
	}

	return &domain.AdminUserListResponse{
		Users: users,
		Total: total,
		Page:  filter.Page,
		Limit: filter.Limit,
	}, nil
}

func (s *adminService) GetUserDetail(ctx context.Context, userID string) (*domain.AdminUserDetailResponse, error) {
	detail, err := s.repo.GetUserDetail(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "user not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get user detail", err)
	}
	if detail.Workspaces == nil {
		detail.Workspaces = []any{}
	}
	if detail.Invoices == nil {
		detail.Invoices = []domain.Invoice{}
	}
	return detail, nil
}

func (s *adminService) GrantUserPro(ctx context.Context, userID string, req domain.AdminGrantProRequest) (*domain.AdminUserDetailResponse, error) {
	if req.Days < 1 || req.Days > 3650 {
		return nil, utils.NewAppError(http.StatusBadRequest, "days must be between 1 and 3650", domain.ErrInvalidInput)
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "note is required", domain.ErrInvalidInput)
	}

	products := domain.NormalizeProducts(req.Products, domain.ProductAPI)
	if err := s.repo.GrantUserPro(ctx, userID, req.Days, note, products); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "user not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to grant pro subscription", err)
	}

	return s.GetUserDetail(ctx, userID)
}

func (s *adminService) BanUser(ctx context.Context, userID string, req domain.AdminBanUserRequest) (*domain.AdminUserDetailResponse, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "user id is required", domain.ErrInvalidInput)
	}
	if !req.Approved {
		return nil, utils.NewAppError(http.StatusBadRequest, "explicit approval is required to ban a user", domain.ErrInvalidInput)
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "ban reason is required", domain.ErrInvalidInput)
	}

	banType := strings.ToLower(strings.TrimSpace(req.BanType))
	var bannedUntil *time.Time
	switch banType {
	case "temporary":
		if req.DurationDays < 1 || req.DurationDays > 3650 {
			return nil, utils.NewAppError(http.StatusBadRequest, "duration_days must be between 1 and 3650 for temporary ban", domain.ErrInvalidInput)
		}
		until := time.Now().UTC().AddDate(0, 0, req.DurationDays)
		bannedUntil = &until
	case "permanent":
		bannedUntil = nil
	default:
		return nil, utils.NewAppError(http.StatusBadRequest, "ban_type must be 'temporary' or 'permanent'", domain.ErrInvalidInput)
	}

	detail, err := s.GetUserDetail(ctx, userID)
	if err != nil {
		return nil, err
	}

	if err := s.repo.BanUser(ctx, userID, bannedUntil, reason); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "user not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to ban user", err)
	}

	if s.sessionRepo != nil {
		deletedSessions, delErr := s.sessionRepo.DeleteAllExcept(ctx, userID, "")
		if delErr != nil {
			log.Warn().Err(delErr).Str("user_id", userID).Msg("Failed to revoke user sessions on ban")
		} else if s.cacheStore != nil {
			for _, ssn := range deletedSessions {
				_ = s.cacheStore.DeleteRefreshToken(ctx, ssn.TokenID)
			}
		}
	}

	if s.emailSender != nil && detail.User.Email != "" {
		if mailErr := s.emailSender.SendBanNotificationEmail(detail.User.Email, detail.User.Name, reason, bannedUntil); mailErr != nil {
			log.Error().Err(mailErr).Str("user_id", userID).Str("email", detail.User.Email).Msg("Failed to send ban notification email")
		}
	}

	return s.GetUserDetail(ctx, userID)
}

func (s *adminService) UnbanUser(ctx context.Context, userID string) (*domain.AdminUserDetailResponse, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "user id is required", domain.ErrInvalidInput)
	}

	if err := s.repo.UnbanUser(ctx, userID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "user not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to unban user", err)
	}

	return s.GetUserDetail(ctx, userID)
}

func (s *adminService) GetDashboard(ctx context.Context, startDateStr, endDateStr, product string) (*domain.AdminDashboardResponse, error) {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	var startDate, endDate time.Time
	var err error

	if endDateStr == "" {
		endDate = today
	} else {
		endDate, err = time.Parse("2006-01-02", endDateStr)
		if err != nil {
			return nil, utils.NewAppError(http.StatusBadRequest, "invalid end_date format, expected YYYY-MM-DD", domain.ErrInvalidInput)
		}
	}

	if startDateStr == "" {
		startDate = endDate.AddDate(0, 0, -29)
	} else {
		startDate, err = time.Parse("2006-01-02", startDateStr)
		if err != nil {
			return nil, utils.NewAppError(http.StatusBadRequest, "invalid start_date format, expected YYYY-MM-DD", domain.ErrInvalidInput)
		}
	}

	if endDate.Before(startDate) {
		return nil, utils.NewAppError(http.StatusBadRequest, "end_date must be on or after start_date", domain.ErrInvalidInput)
	}
	if endDate.After(startDate.AddDate(1, 0, 0)) {
		return nil, utils.NewAppError(http.StatusBadRequest, "date range cannot exceed 1 year", domain.ErrInvalidInput)
	}

	endExclusive := endDate.AddDate(0, 0, 1)

	normalizedProduct := ""
	if trimmed := strings.TrimSpace(product); trimmed != "" && !strings.EqualFold(trimmed, "all") {
		normalizedProduct = domain.NormalizeProduct(trimmed)
	}

	summary, err := s.repo.GetDashboardSummary(ctx, normalizedProduct)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load dashboard summary", err)
	}

	regRaw, err := s.repo.GetDailyRegistrations(ctx, startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load registration metrics", err)
	}
	upgradesRaw, err := s.repo.GetDailyInvoiceMetrics(ctx, string(domain.InvoiceTypeSubscription), normalizedProduct, startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load upgrade metrics", err)
	}
	renewalsRaw, err := s.repo.GetDailyInvoiceMetrics(ctx, string(domain.InvoiceTypeRenewal), normalizedProduct, startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load renewal metrics", err)
	}
	visitorsRaw, err := s.repo.GetDailyVisitors(ctx, startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load visitor metrics", err)
	}
	desktopRaw, err := s.repo.GetDailyDesktopActive(ctx, startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load desktop activity metrics", err)
	}
	downloadsRaw, err := s.repo.GetDailyDownloads(ctx, normalizedProduct, startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load download metrics", err)
	}

	return &domain.AdminDashboardResponse{
		StartDate:     startDate.Format("2006-01-02"),
		EndDate:       endDate.Format("2006-01-02"),
		Summary:       *summary,
		Registrations: fillDailySeries(startDate, endDate, regRaw),
		Upgrades:      fillDailySeries(startDate, endDate, upgradesRaw),
		Renewals:      fillDailySeries(startDate, endDate, renewalsRaw),
		Visitors:      fillDailySeries(startDate, endDate, visitorsRaw),
		DesktopActive: fillDailySeries(startDate, endDate, desktopRaw),
		Downloads:     fillDailySeries(startDate, endDate, downloadsRaw),
	}, nil
}

func (s *adminService) RecordVisit(ctx context.Context, req domain.RecordVisitRequest, userAgent string) error {
	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		return utils.NewAppError(http.StatusBadRequest, "session_id is required", domain.ErrInvalidInput)
	}
	path := strings.TrimSpace(req.Path)
	if path == "" {
		path = "/"
	}
	if len(path) > 255 {
		path = path[:255]
	}
	if err := s.repo.RecordVisit(ctx, sessionID, path, strings.TrimSpace(userAgent)); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to record visit", err)
	}
	return nil
}

func fillDailySeries(startDate, endDate time.Time, raw []domain.DashboardDailyPoint) []domain.DashboardDailyPoint {
	byDate := make(map[string]domain.DashboardDailyPoint, len(raw))
	for _, pt := range raw {
		byDate[pt.Date] = pt
	}

	days := int(endDate.Sub(startDate).Hours()/24) + 1
	series := make([]domain.DashboardDailyPoint, 0, days)
	for d := startDate; !d.After(endDate); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		if pt, ok := byDate[key]; ok {
			series = append(series, pt)
		} else {
			series = append(series, domain.DashboardDailyPoint{Date: key})
		}
	}
	return series
}

func (s *adminService) ListPlans(ctx context.Context) ([]domain.AdminPlan, error) {
	plans, err := s.repo.ListPlans(ctx)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list plans", err)
	}
	return plans, nil
}

func (s *adminService) CreatePlan(ctx context.Context, req domain.AdminCreatePlanRequest) (*domain.AdminPlan, error) {
	name := strings.TrimSpace(req.Name)
	planType := strings.ToLower(strings.TrimSpace(req.Type))
	if name == "" || planType == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "name and type are required", domain.ErrInvalidInput)
	}

	if req.MaxSeats > 0 && req.MinSeats > req.MaxSeats {
		return nil, utils.NewAppError(http.StatusBadRequest, "min_seats cannot exceed max_seats", domain.ErrInvalidInput)
	}

	products := domain.NormalizeProducts(req.Products, req.Product)
	product := products[0]

	id := strings.TrimSpace(req.ID)
	if id == "" {
		if len(products) > 1 {
			id = generatePlanID(strings.Join(products, "_")+"_"+planType, "")
		} else if product != domain.ProductAPI {
			id = generatePlanID(product+"_"+planType, "")
		} else {
			id = generatePlanID(planType, "")
		}
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	plan := domain.AdminPlan{
		ID:            id,
		Product:       product,
		Products:      products,
		Name:          name,
		Type:          planType,
		MinSeats:      req.MinSeats,
		MaxSeats:      req.MaxSeats,
		IncludedSeats: req.IncludedSeats,
		Features:      sanitizeFeatures(req.Features),
		IsActive:      isActive,
		SortOrder:     req.SortOrder,
	}

	created, err := s.repo.CreatePlan(ctx, plan)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "plan with this id or type already exists", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create plan", err)
	}
	return created, nil
}

func (s *adminService) UpdatePlan(ctx context.Context, id string, req domain.AdminUpdatePlanRequest) (*domain.AdminPlan, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "plan id is required", domain.ErrInvalidInput)
	}

	existing, err := s.repo.GetPlanByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "plan not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load plan", err)
	}

	updated := *existing
	if req.Products != nil {
		products := domain.NormalizeProducts(*req.Products, updated.Product)
		updated.Products = products
		updated.Product = products[0]
	} else if req.Product != nil {
		products := domain.NormalizeProducts(nil, *req.Product)
		updated.Products = products
		updated.Product = products[0]
	}
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" {
			return nil, utils.NewAppError(http.StatusBadRequest, "name cannot be empty", domain.ErrInvalidInput)
		}
		updated.Name = trimmed
	}
	if req.Type != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*req.Type))
		if trimmed == "" {
			return nil, utils.NewAppError(http.StatusBadRequest, "type cannot be empty", domain.ErrInvalidInput)
		}
		updated.Type = trimmed
	}
	if req.MinSeats != nil {
		updated.MinSeats = *req.MinSeats
	}
	if req.MaxSeats != nil {
		updated.MaxSeats = *req.MaxSeats
	}
	if req.IncludedSeats != nil {
		updated.IncludedSeats = *req.IncludedSeats
	}
	if updated.MaxSeats > 0 && updated.MinSeats > updated.MaxSeats {
		return nil, utils.NewAppError(http.StatusBadRequest, "min_seats cannot exceed max_seats", domain.ErrInvalidInput)
	}
	if req.Features != nil {
		updated.Features = sanitizeFeatures(*req.Features)
	}
	if req.IsActive != nil {
		updated.IsActive = *req.IsActive
	}
	if req.SortOrder != nil {
		updated.SortOrder = *req.SortOrder
	}

	saved, err := s.repo.UpdatePlan(ctx, updated)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "plan not found", err)
		}
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "another plan with this type already exists", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update plan", err)
	}
	return saved, nil
}

func (s *adminService) UpdatePlanStatus(ctx context.Context, id string, isActive bool) (*domain.AdminPlan, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "plan id is required", domain.ErrInvalidInput)
	}

	updated, err := s.repo.UpdatePlanStatus(ctx, id, isActive)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "plan not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update plan status", err)
	}
	return updated, nil
}

func (s *adminService) CreatePlanPricing(ctx context.Context, planID string, req domain.AdminCreatePlanPricingRequest) (*domain.AdminPlanPricing, error) {
	planID = strings.TrimSpace(planID)
	if planID == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "plan id is required", domain.ErrInvalidInput)
	}
	plan, err := s.repo.GetPlanByID(ctx, planID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "plan not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load plan", err)
	}

	billingPeriod := strings.ToLower(strings.TrimSpace(req.BillingPeriod))
	if billingPeriod == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "billing_period is required", domain.ErrInvalidInput)
	}

	durationDays := req.DurationDays
	if durationDays <= 0 {
		durationDays = defaultDurationDays(billingPeriod)
	}

	var (
		originalPrice float64
		discounted    float64
		discountPct   float64
	)
	if strings.EqualFold(plan.Type, "free") {
		// Free plans are always Rp 0.
		originalPrice, discounted, discountPct = 0, 0, 0
	} else {
		originalPrice = req.OriginalPricePerSeat
		discounted, discountPct, err = resolvePlanPricing(req.OriginalPricePerSeat, req.DiscountedPricePerSeat, req.DiscountPercentage, nil, nil)
		if err != nil {
			return nil, err
		}
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "IDR"
	}

	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = generatePlanID(strings.TrimPrefix(planID, "plan_"), billingPeriod)
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	pricing := domain.AdminPlanPricing{
		ID:                     id,
		PlanID:                 planID,
		BillingPeriod:          billingPeriod,
		DurationDays:           durationDays,
		OriginalPricePerSeat:   originalPrice,
		DiscountedPricePerSeat: discounted,
		DiscountPercentage:     discountPct,
		Currency:               currency,
		IsActive:               isActive,
		SortOrder:              req.SortOrder,
	}

	created, err := s.repo.CreatePlanPricing(ctx, pricing)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "pricing for this plan and billing period already exists", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create plan pricing", err)
	}
	return created, nil
}

func (s *adminService) UpdatePlanPricing(ctx context.Context, planID, pricingID string, req domain.AdminUpdatePlanPricingRequest) (*domain.AdminPlanPricing, error) {
	planID = strings.TrimSpace(planID)
	pricingID = strings.TrimSpace(pricingID)
	if planID == "" || pricingID == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "plan id and pricing id are required", domain.ErrInvalidInput)
	}

	plan, err := s.repo.GetPlanByID(ctx, planID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "plan not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load plan", err)
	}

	existing, err := s.repo.GetPlanPricingByID(ctx, pricingID)
	if err != nil || existing.PlanID != planID {
		if err == nil || errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "plan pricing not found", domain.ErrNotFound)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load plan pricing", err)
	}

	updated := *existing
	if req.BillingPeriod != nil {
		trimmed := strings.ToLower(strings.TrimSpace(*req.BillingPeriod))
		if trimmed == "" {
			return nil, utils.NewAppError(http.StatusBadRequest, "billing_period cannot be empty", domain.ErrInvalidInput)
		}
		updated.BillingPeriod = trimmed
	}
	if req.DurationDays != nil {
		if *req.DurationDays <= 0 {
			return nil, utils.NewAppError(http.StatusBadRequest, "duration_days must be greater than 0", domain.ErrInvalidInput)
		}
		updated.DurationDays = *req.DurationDays
	}
	if req.Currency != nil {
		trimmed := strings.ToUpper(strings.TrimSpace(*req.Currency))
		if trimmed == "" {
			return nil, utils.NewAppError(http.StatusBadRequest, "currency cannot be empty", domain.ErrInvalidInput)
		}
		updated.Currency = trimmed
	}
	if req.IsActive != nil {
		updated.IsActive = *req.IsActive
	}
	if req.SortOrder != nil {
		updated.SortOrder = *req.SortOrder
	}
	if strings.EqualFold(plan.Type, "free") {
		// Free plans are always Rp 0.
		updated.OriginalPricePerSeat = 0
		updated.DiscountedPricePerSeat = 0
		updated.DiscountPercentage = 0
	} else {
		if req.OriginalPricePerSeat != nil {
			updated.OriginalPricePerSeat = *req.OriginalPricePerSeat
		}

		discounted, discountPct, err := resolvePlanPricing(
			updated.OriginalPricePerSeat,
			req.DiscountedPricePerSeat,
			req.DiscountPercentage,
			&existing.DiscountedPricePerSeat,
			&existing.DiscountPercentage,
		)
		if err != nil {
			return nil, err
		}
		updated.DiscountedPricePerSeat = discounted
		updated.DiscountPercentage = discountPct
	}

	saved, err := s.repo.UpdatePlanPricing(ctx, updated)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "plan pricing not found", err)
		}
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "another pricing with this billing period already exists for this plan", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update plan pricing", err)
	}
	return saved, nil
}

func (s *adminService) UpdatePlanPricingStatus(ctx context.Context, planID, pricingID string, isActive bool) (*domain.AdminPlanPricing, error) {
	planID = strings.TrimSpace(planID)
	pricingID = strings.TrimSpace(pricingID)
	if planID == "" || pricingID == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "plan id and pricing id are required", domain.ErrInvalidInput)
	}

	updated, err := s.repo.UpdatePlanPricingStatus(ctx, planID, pricingID, isActive)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "plan pricing not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update plan pricing status", err)
	}
	return updated, nil
}

func (s *adminService) DeletePlanPricing(ctx context.Context, planID, pricingID string) error {
	planID = strings.TrimSpace(planID)
	pricingID = strings.TrimSpace(pricingID)
	if planID == "" || pricingID == "" {
		return utils.NewAppError(http.StatusBadRequest, "plan id and pricing id are required", domain.ErrInvalidInput)
	}

	if err := s.repo.DeletePlanPricing(ctx, planID, pricingID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return utils.NewAppError(http.StatusNotFound, "plan pricing not found", err)
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete plan pricing", err)
	}
	return nil
}

func defaultDurationDays(billingPeriod string) int {
	switch strings.ToLower(strings.TrimSpace(billingPeriod)) {
	case "yearly":
		return 365
	case "quarterly":
		return 90
	case "weekly":
		return 7
	default:
		return 30
	}
}

func resolvePlanPricing(
	original float64,
	reqDiscounted *float64,
	reqDiscountPct *float64,
	existingDiscounted *float64,
	existingDiscountPct *float64,
) (float64, float64, error) {
	if original < 0 {
		return 0, 0, utils.NewAppError(http.StatusBadRequest, "original_price_per_seat cannot be negative", domain.ErrInvalidInput)
	}
	if original == 0 {
		return 0, 0, nil
	}

	if reqDiscounted != nil {
		if *reqDiscounted < 0 || *reqDiscounted > original {
			return 0, 0, utils.NewAppError(http.StatusBadRequest, "discounted_price_per_seat must be between 0 and original_price_per_seat", domain.ErrInvalidInput)
		}
		if reqDiscountPct != nil {
			if *reqDiscountPct < 0 || *reqDiscountPct > 100 {
				return 0, 0, utils.NewAppError(http.StatusBadRequest, "discount_percentage must be between 0 and 100", domain.ErrInvalidInput)
			}
			return round2(*reqDiscounted), round2(*reqDiscountPct), nil
		}
		pct := ((original - *reqDiscounted) / original) * 100
		return round2(*reqDiscounted), round2(pct), nil
	}

	if reqDiscountPct != nil {
		if *reqDiscountPct < 0 || *reqDiscountPct > 100 {
			return 0, 0, utils.NewAppError(http.StatusBadRequest, "discount_percentage must be between 0 and 100", domain.ErrInvalidInput)
		}
		discounted := original * (1 - *reqDiscountPct/100)
		return round2(discounted), round2(*reqDiscountPct), nil
	}

	if existingDiscountPct != nil && *existingDiscountPct >= 0 && *existingDiscountPct <= 100 {
		discounted := original * (1 - *existingDiscountPct/100)
		return round2(discounted), round2(*existingDiscountPct), nil
	}
	if existingDiscounted != nil && *existingDiscounted >= 0 && *existingDiscounted <= original {
		pct := ((original - *existingDiscounted) / original) * 100
		return round2(*existingDiscounted), round2(pct), nil
	}

	return round2(original), 0, nil
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func sanitizeFeatures(features []string) []string {
	out := make([]string, 0, len(features))
	for _, f := range features {
		trimmed := strings.TrimSpace(f)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func generatePlanID(planType, billingPeriod string) string {
	clean := func(s string) string {
		var b strings.Builder
		for _, r := range strings.ToLower(s) {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
			} else if r == '-' || r == '_' || r == ' ' {
				b.WriteRune('_')
			}
		}
		return strings.Trim(b.String(), "_")
	}
	t := clean(planType)
	p := clean(billingPeriod)
	if t != "" && p != "" {
		candidate := "plan_" + t + "_" + p
		if len(candidate) <= 50 {
			return candidate
		}
	} else if t != "" {
		candidate := "plan_" + t
		if len(candidate) <= 50 {
			return candidate
		}
	}
	return "plan_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
}

func (s *adminService) ListInvoices(ctx context.Context, filter domain.AdminInvoiceListFilter) (*domain.AdminInvoiceListResponse, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}
	invoices, total, err := s.repo.ListInvoices(ctx, filter)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list invoices", err)
	}
	if invoices == nil {
		invoices = []domain.AdminInvoiceSummary{}
	}
	return &domain.AdminInvoiceListResponse{
		Invoices: invoices,
		Total:    total,
		Page:     filter.Page,
		Limit:    filter.Limit,
	}, nil
}

func (s *adminService) ConfirmInvoiceManually(ctx context.Context, adminID, invoiceID string, req domain.AdminConfirmInvoiceRequest) (*domain.AdminInvoiceSummary, error) {
	if s.invoiceSvc == nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "invoice service is not configured", nil)
	}
	admin, err := s.repo.GetAdminByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusUnauthorized, "admin not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify admin", err)
	}
	if err := security.CheckPassword(req.Password, admin.Password); err != nil {
		return nil, utils.NewAppError(http.StatusUnauthorized, "invalid admin password", domain.ErrUnauthorized)
	}

	inv, err := s.repo.GetInvoiceByIDForAdmin(ctx, invoiceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "invoice not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load invoice", err)
	}
	if inv.Status != string(domain.InvoiceStatusPending) {
		return nil, utils.NewAppError(http.StatusBadRequest, "only pending invoices can be manually confirmed", domain.ErrInvalidInput)
	}

	prevMethod := strings.TrimSpace(inv.PaymentMethod)
	// Activate subscription & mark invoice paid with special tag "manual_confirmation"
	if _, err := s.invoiceSvc.PayInvoiceByCallback(ctx, invoiceID, "manual_confirmation"); err != nil {
		return nil, err
	}

	noteParts := []string{"[Manual Confirmation]"}
	if prevMethod != "" && prevMethod != "manual_confirmation" {
		noteParts = append(noteParts, "Duitku payment ("+prevMethod+") cancelled")
	}
	if custom := strings.TrimSpace(req.Note); custom != "" {
		noteParts = append(noteParts, custom)
	}
	_ = s.repo.UpdateInvoiceNote(ctx, invoiceID, strings.Join(noteParts, " - "))

	log.Info().
		Str("admin_id", admin.ID).
		Str("admin_email", admin.Email).
		Str("invoice_id", invoiceID).
		Str("cancelled_duitku_method", prevMethod).
		Msg("Admin manually confirmed invoice and cancelled Duitku payment")

	return s.repo.GetInvoiceByIDForAdmin(ctx, invoiceID)
}
