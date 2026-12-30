package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type FeedbackRepository interface {
	Create(ctx context.Context, feedback *domain.Feedback, initialMessage *domain.FeedbackMessage) error
	GetByID(ctx context.Context, id string) (*domain.Feedback, error)
	ListByUser(ctx context.Context, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error)
	ListAdmin(ctx context.Context, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error)
	AddMessage(ctx context.Context, msg *domain.FeedbackMessage, newStatus string) error
	UpdateStatus(ctx context.Context, id, status string) error
	ListMessages(ctx context.Context, feedbackID string) ([]domain.FeedbackMessage, error)
}

type FeedbackService interface {
	CreateFeedback(ctx context.Context, userID string, req domain.CreateFeedbackRequest) (*domain.Feedback, error)
	CreatePublicFeedback(ctx context.Context, req domain.CreatePublicFeedbackRequest) (*domain.Feedback, error)
	ListUserFeedbacks(ctx context.Context, userID string, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error)
	GetUserFeedbackDetail(ctx context.Context, userID, feedbackID string) (*domain.Feedback, error)
	ReplyUserFeedback(ctx context.Context, userID, feedbackID, message string) (*domain.FeedbackMessage, *domain.Feedback, error)

	AdminListFeedbacks(ctx context.Context, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error)
	AdminGetFeedbackDetail(ctx context.Context, feedbackID string) (*domain.Feedback, error)
	AdminReplyFeedback(ctx context.Context, adminID, feedbackID string, req domain.ReplyFeedbackRequest) (*domain.FeedbackMessage, *domain.Feedback, error)
	AdminUpdateFeedbackStatus(ctx context.Context, feedbackID, status string) (*domain.Feedback, error)
}
