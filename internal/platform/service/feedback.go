package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

type feedbackService struct {
	feedbackRepo ports.FeedbackRepository
	userRepo     ports.UserRepository
	adminRepo    ports.AdminRepository
}

func NewFeedbackService(
	feedbackRepo ports.FeedbackRepository,
	userRepo ports.UserRepository,
	adminRepo ports.AdminRepository,
) ports.FeedbackService {
	return &feedbackService{
		feedbackRepo: feedbackRepo,
		userRepo:     userRepo,
		adminRepo:    adminRepo,
	}
}

func (s *feedbackService) CreateFeedback(ctx context.Context, userID string, req domain.CreateFeedbackRequest) (*domain.Feedback, error) {
	subject := strings.TrimSpace(req.Subject)
	message := strings.TrimSpace(req.Message)
	if subject == "" || message == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "subject and message are required", domain.ErrInvalidInput)
	}

	userName := "User"
	userEmail := ""
	if s.userRepo != nil {
		if user, err := s.userRepo.FindByID(ctx, userID); err == nil && user != nil {
			if strings.TrimSpace(user.Name) != "" {
				userName = user.Name
			}
			userEmail = user.Email
		}
	}

	now := time.Now().UTC()
	feedbackID := newUUIDv7()
	feedback := &domain.Feedback{
		ID:           feedbackID,
		UserID:       userID,
		UserName:     userName,
		UserEmail:    userEmail,
		Source:       domain.FeedbackSourceApp,
		Product:      strings.TrimSpace(req.Product),
		Topic:        strings.TrimSpace(req.Topic),
		Subject:      subject,
		Status:       domain.FeedbackStatusPending,
		OS:           strings.TrimSpace(req.OS),
		OSVersion:    strings.TrimSpace(req.OSVersion),
		LinuxDistro:  strings.TrimSpace(req.LinuxDistro),
		HardwareInfo: strings.TrimSpace(req.HardwareInfo),
		AppVersion:   strings.TrimSpace(req.AppVersion),
		LastMessage:  message,
		MessageCount: 1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	initialMsg := &domain.FeedbackMessage{
		ID:         newUUIDv7(),
		FeedbackID: feedbackID,
		SenderType: domain.FeedbackSenderUser,
		SenderID:   userID,
		SenderName: userName,
		Message:    message,
		CreatedAt:  now,
	}

	if err := s.feedbackRepo.Create(ctx, feedback, initialMsg); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create feedback", err)
	}

	feedback.Messages = []domain.FeedbackMessage{*initialMsg}
	return feedback, nil
}

func (s *feedbackService) CreatePublicFeedback(ctx context.Context, req domain.CreatePublicFeedbackRequest) (*domain.Feedback, error) {
	email := strings.TrimSpace(req.Email)
	message := strings.TrimSpace(req.Message)
	if email == "" || message == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "email and message are required", domain.ErrInvalidInput)
	}

	name := strings.TrimSpace(req.Name)
	product := strings.TrimSpace(req.Product)
	topic := strings.TrimSpace(req.Topic)
	subject := strings.TrimSpace(req.Subject)
	if subject == "" {
		switch {
		case product != "" && topic != "":
			subject = "[" + product + "] " + topic
		case product != "":
			subject = "[" + product + "] Support Request"
		case topic != "":
			subject = topic
		default:
			subject = "Web Support Request"
		}
	}

	displayName := name
	if displayName == "" {
		displayName = email
	}

	now := time.Now().UTC()
	feedbackID := newUUIDv7()
	feedback := &domain.Feedback{
		ID:           feedbackID,
		UserID:       "",
		UserName:     displayName,
		UserEmail:    email,
		Source:       domain.FeedbackSourceWeb,
		Product:      product,
		Topic:        topic,
		ContactName:  name,
		ContactEmail: email,
		Subject:      subject,
		Status:       domain.FeedbackStatusPending,
		OS:           strings.TrimSpace(req.OS),
		OSVersion:    strings.TrimSpace(req.OSVersion),
		AppVersion:   strings.TrimSpace(req.AppVersion),
		LastMessage:  message,
		MessageCount: 1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	initialMsg := &domain.FeedbackMessage{
		ID:         newUUIDv7(),
		FeedbackID: feedbackID,
		SenderType: domain.FeedbackSenderUser,
		SenderID:   "",
		SenderName: displayName,
		Message:    message,
		CreatedAt:  now,
	}

	if err := s.feedbackRepo.Create(ctx, feedback, initialMsg); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to submit support message", err)
	}

	feedback.Messages = []domain.FeedbackMessage{*initialMsg}
	return feedback, nil
}

func (s *feedbackService) ListUserFeedbacks(ctx context.Context, userID string, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error) {
	filter.UserID = userID
	res, err := s.feedbackRepo.ListByUser(ctx, filter)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list feedbacks", err)
	}
	return res, nil
}

func (s *feedbackService) GetUserFeedbackDetail(ctx context.Context, userID, feedbackID string) (*domain.Feedback, error) {
	feedback, err := s.feedbackRepo.GetByID(ctx, feedbackID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "feedback not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get feedback", err)
	}
	if feedback.UserID != userID {
		return nil, utils.NewAppError(http.StatusForbidden, "forbidden", domain.ErrForbidden)
	}

	msgs, err := s.feedbackRepo.ListMessages(ctx, feedbackID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load feedback messages", err)
	}
	feedback.Messages = msgs
	return feedback, nil
}

func (s *feedbackService) ReplyUserFeedback(ctx context.Context, userID, feedbackID, message string) (*domain.FeedbackMessage, *domain.Feedback, error) {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return nil, nil, utils.NewAppError(http.StatusBadRequest, "message is required", domain.ErrInvalidInput)
	}

	feedback, err := s.feedbackRepo.GetByID(ctx, feedbackID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil, utils.NewAppError(http.StatusNotFound, "feedback not found", err)
		}
		return nil, nil, utils.NewAppError(http.StatusInternalServerError, "failed to get feedback", err)
	}
	if feedback.UserID != userID {
		return nil, nil, utils.NewAppError(http.StatusForbidden, "forbidden", domain.ErrForbidden)
	}

	senderName := feedback.UserName
	if senderName == "" {
		senderName = "User"
	}

	msg := &domain.FeedbackMessage{
		ID:         newUUIDv7(),
		FeedbackID: feedbackID,
		SenderType: domain.FeedbackSenderUser,
		SenderID:   userID,
		SenderName: senderName,
		Message:    trimmed,
		CreatedAt:  time.Now().UTC(),
	}

	// Reopen ticket to pending if user replies to a done ticket.
	newStatus := ""
	if feedback.Status == domain.FeedbackStatusDone {
		newStatus = domain.FeedbackStatusPending
	}

	if err := s.feedbackRepo.AddMessage(ctx, msg, newStatus); err != nil {
		return nil, nil, utils.NewAppError(http.StatusInternalServerError, "failed to send reply", err)
	}

	updated, err := s.GetUserFeedbackDetail(ctx, userID, feedbackID)
	if err != nil {
		return msg, feedback, nil
	}
	return msg, updated, nil
}

func (s *feedbackService) AdminListFeedbacks(ctx context.Context, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error) {
	if strings.TrimSpace(filter.Status) == "" {
		filter.Status = domain.FeedbackStatusPending
	}
	res, err := s.feedbackRepo.ListAdmin(ctx, filter)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list feedbacks", err)
	}
	return res, nil
}

func (s *feedbackService) AdminGetFeedbackDetail(ctx context.Context, feedbackID string) (*domain.Feedback, error) {
	feedback, err := s.feedbackRepo.GetByID(ctx, feedbackID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "feedback not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get feedback", err)
	}

	msgs, err := s.feedbackRepo.ListMessages(ctx, feedbackID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load feedback messages", err)
	}
	feedback.Messages = msgs
	return feedback, nil
}

func (s *feedbackService) AdminReplyFeedback(ctx context.Context, adminID, feedbackID string, req domain.ReplyFeedbackRequest) (*domain.FeedbackMessage, *domain.Feedback, error) {
	trimmed := strings.TrimSpace(req.Message)
	if trimmed == "" {
		return nil, nil, utils.NewAppError(http.StatusBadRequest, "message is required", domain.ErrInvalidInput)
	}

	newStatus := strings.TrimSpace(strings.ToLower(req.Status))
	if newStatus != "" && newStatus != domain.FeedbackStatusPending && newStatus != domain.FeedbackStatusDone {
		return nil, nil, utils.NewAppError(http.StatusBadRequest, "invalid feedback status", domain.ErrInvalidInput)
	}

	if _, err := s.feedbackRepo.GetByID(ctx, feedbackID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, nil, utils.NewAppError(http.StatusNotFound, "feedback not found", err)
		}
		return nil, nil, utils.NewAppError(http.StatusInternalServerError, "failed to get feedback", err)
	}

	adminName := "Admin"
	if s.adminRepo != nil {
		if admin, err := s.adminRepo.GetAdminByID(ctx, adminID); err == nil && admin != nil && strings.TrimSpace(admin.Name) != "" {
			adminName = admin.Name
		}
	}

	msg := &domain.FeedbackMessage{
		ID:         newUUIDv7(),
		FeedbackID: feedbackID,
		SenderType: domain.FeedbackSenderAdmin,
		SenderID:   adminID,
		SenderName: adminName,
		Message:    trimmed,
		CreatedAt:  time.Now().UTC(),
	}

	if err := s.feedbackRepo.AddMessage(ctx, msg, newStatus); err != nil {
		return nil, nil, utils.NewAppError(http.StatusInternalServerError, "failed to send reply", err)
	}

	updated, err := s.AdminGetFeedbackDetail(ctx, feedbackID)
	if err != nil {
		return msg, nil, nil
	}
	return msg, updated, nil
}

func (s *feedbackService) AdminUpdateFeedbackStatus(ctx context.Context, feedbackID, status string) (*domain.Feedback, error) {
	normalized := strings.TrimSpace(strings.ToLower(status))
	if normalized != domain.FeedbackStatusPending && normalized != domain.FeedbackStatusDone {
		return nil, utils.NewAppError(http.StatusBadRequest, "status must be pending or done", domain.ErrInvalidInput)
	}

	if err := s.feedbackRepo.UpdateStatus(ctx, feedbackID, normalized); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "feedback not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update feedback status", err)
	}

	return s.AdminGetFeedbackDetail(ctx, feedbackID)
}
