package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

type adminService struct {
	repo       ports.AdminRepository
	tokenMaker ports.TokenMaker
	cfg        *config.Config
}

func NewAdminService(repo ports.AdminRepository, tokenMaker ports.TokenMaker, cfg *config.Config) ports.AdminService {
	return &adminService{
		repo:       repo,
		tokenMaker: tokenMaker,
		cfg:        cfg,
	}
}

func (s *adminService) Login(ctx context.Context, req domain.AdminLoginRequest) (*domain.AdminLoginResponse, error) {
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
		return nil, utils.NewAppError(http.StatusUnauthorized, "invalid email or password", domain.ErrUnauthorized)
	}

	tokenDuration := 24 * time.Hour
	if s.cfg != nil && s.cfg.TokenDuration > 0 {
		tokenDuration = s.cfg.TokenDuration
	}

	accessToken, _, err := s.tokenMaker.CreateTokenWithRole(admin.ID, "admin", tokenDuration)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate admin token", err)
	}

	_ = s.repo.UpdateAdminLastLogin(ctx, admin.ID)

	return &domain.AdminLoginResponse{
		AccessToken: accessToken,
		Admin:       *admin,
	}, nil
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
		detail.Workspaces = []domain.Workspace{}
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

	if err := s.repo.GrantUserPro(ctx, userID, req.Days, note); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "user not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to grant pro subscription", err)
	}

	return s.GetUserDetail(ctx, userID)
}

func (s *adminService) GetDashboard(ctx context.Context, startDateStr, endDateStr string) (*domain.AdminDashboardResponse, error) {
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

	summary, err := s.repo.GetDashboardSummary(ctx)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load dashboard summary", err)
	}

	regRaw, err := s.repo.GetDailyRegistrations(ctx, startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load registration metrics", err)
	}
	upgradesRaw, err := s.repo.GetDailyInvoiceMetrics(ctx, string(domain.InvoiceTypeSubscription), startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load upgrade metrics", err)
	}
	renewalsRaw, err := s.repo.GetDailyInvoiceMetrics(ctx, string(domain.InvoiceTypeRenewal), startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load renewal metrics", err)
	}
	visitorsRaw, err := s.repo.GetDailyVisitors(ctx, startDate, endExclusive)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load visitor metrics", err)
	}
	downloadsRaw, err := s.repo.GetDailyDownloads(ctx, startDate, endExclusive)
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
