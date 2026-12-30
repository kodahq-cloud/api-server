package service

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type mockFeedbackRepo struct {
	feedbacks map[string]*domain.Feedback
	messages  map[string][]domain.FeedbackMessage
	lastAdminFilter domain.FeedbackListFilter
}

func newMockFeedbackRepo() *mockFeedbackRepo {
	return &mockFeedbackRepo{
		feedbacks: make(map[string]*domain.Feedback),
		messages:  make(map[string][]domain.FeedbackMessage),
	}
}

func (m *mockFeedbackRepo) Create(_ context.Context, f *domain.Feedback, msg *domain.FeedbackMessage) error {
	copyF := *f
	m.feedbacks[f.ID] = &copyF
	m.messages[f.ID] = append(m.messages[f.ID], *msg)
	return nil
}

func (m *mockFeedbackRepo) GetByID(_ context.Context, id string) (*domain.Feedback, error) {
	f, ok := m.feedbacks[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	copyF := *f
	return &copyF, nil
}

func (m *mockFeedbackRepo) ListByUser(_ context.Context, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error) {
	var items []domain.Feedback
	for _, f := range m.feedbacks {
		if f.UserID != filter.UserID {
			continue
		}
		if filter.Status != "" && filter.Status != "all" && f.Status != filter.Status {
			continue
		}
		items = append(items, *f)
	}
	return &domain.FeedbackListResponse{
		Feedbacks:  items,
		Total:      int64(len(items)),
		Page:       1,
		Limit:      20,
		TotalPages: 1,
	}, nil
}

func (m *mockFeedbackRepo) ListAdmin(_ context.Context, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error) {
	m.lastAdminFilter = filter
	status := filter.Status
	if status == "" {
		status = domain.FeedbackStatusPending
	}
	var items []domain.Feedback
	for _, f := range m.feedbacks {
		if status != "all" && f.Status != status {
			continue
		}
		items = append(items, *f)
	}
	return &domain.FeedbackListResponse{
		Feedbacks:  items,
		Total:      int64(len(items)),
		Page:       1,
		Limit:      20,
		TotalPages: 1,
	}, nil
}

func (m *mockFeedbackRepo) AddMessage(_ context.Context, msg *domain.FeedbackMessage, newStatus string) error {
	f, ok := m.feedbacks[msg.FeedbackID]
	if !ok {
		return domain.ErrNotFound
	}
	m.messages[msg.FeedbackID] = append(m.messages[msg.FeedbackID], *msg)
	f.LastMessage = msg.Message
	f.MessageCount = len(m.messages[msg.FeedbackID])
	f.UpdatedAt = time.Now().UTC()
	if newStatus != "" {
		f.Status = newStatus
	}
	return nil
}

func (m *mockFeedbackRepo) UpdateStatus(_ context.Context, id, status string) error {
	f, ok := m.feedbacks[id]
	if !ok {
		return domain.ErrNotFound
	}
	f.Status = status
	f.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *mockFeedbackRepo) ListMessages(_ context.Context, feedbackID string) ([]domain.FeedbackMessage, error) {
	return append([]domain.FeedbackMessage(nil), m.messages[feedbackID]...), nil
}

func TestFeedbackService_CreateMultipleAndMetadata(t *testing.T) {
	repo := newMockFeedbackRepo()
	svc := NewFeedbackService(repo, nil, nil)

	f1, err := svc.CreateFeedback(context.Background(), "user-1", domain.CreateFeedbackRequest{
		Subject:      "Bug on login",
		Message:      "Tab key goes to forgot button",
		OS:           "linux",
		OSVersion:    "6.8.0",
		LinuxDistro:  "Ubuntu 24.04",
		HardwareInfo: "amd64 / 8 cores",
		AppVersion:   "1.2.3",
	})
	if err != nil {
		t.Fatalf("unexpected error creating feedback: %v", err)
	}
	if f1.Status != domain.FeedbackStatusPending {
		t.Fatalf("expected status pending, got %q", f1.Status)
	}
	if f1.OS != "linux" || f1.LinuxDistro != "Ubuntu 24.04" || f1.HardwareInfo != "amd64 / 8 cores" || f1.AppVersion != "1.2.3" {
		t.Fatalf("unexpected metadata on feedback: %+v", f1)
	}
	if len(f1.Messages) != 1 || f1.Messages[0].SenderType != domain.FeedbackSenderUser {
		t.Fatalf("expected 1 initial user message, got %+v", f1.Messages)
	}

	f2, err := svc.CreateFeedback(context.Background(), "user-1", domain.CreateFeedbackRequest{
		Subject: "Feature request",
		Message: "Add dark theme toggle",
	})
	if err != nil {
		t.Fatalf("unexpected error creating second feedback: %v", err)
	}
	if f1.ID == f2.ID {
		t.Fatalf("expected distinct feedback IDs")
	}

	list, err := svc.ListUserFeedbacks(context.Background(), "user-1", domain.FeedbackListFilter{})
	if err != nil {
		t.Fatalf("unexpected error listing feedbacks: %v", err)
	}
	if list.Total != 2 {
		t.Fatalf("expected 2 feedbacks, got %d", list.Total)
	}
}

func TestFeedbackService_AdminDefaultsPendingAndTicketChat(t *testing.T) {
	repo := newMockFeedbackRepo()
	svc := NewFeedbackService(repo, nil, nil)

	f, err := svc.CreateFeedback(context.Background(), "user-1", domain.CreateFeedbackRequest{
		Subject: "Sync issue",
		Message: "Workspace sync failed",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Default admin list should request pending
	adminList, err := svc.AdminListFeedbacks(context.Background(), domain.FeedbackListFilter{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.lastAdminFilter.Status != domain.FeedbackStatusPending {
		t.Fatalf("expected default admin status pending, got %q", repo.lastAdminFilter.Status)
	}
	if adminList.Total != 1 {
		t.Fatalf("expected 1 pending feedback, got %d", adminList.Total)
	}

	// Admin replies and marks done
	replyMsg, updated, err := svc.AdminReplyFeedback(context.Background(), "admin-1", f.ID, domain.ReplyFeedbackRequest{
		Message: "Fixed in v1.2.4, please update.",
		Status:  domain.FeedbackStatusDone,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if replyMsg.SenderType != domain.FeedbackSenderAdmin || updated.Status != domain.FeedbackStatusDone || len(updated.Messages) != 2 {
		t.Fatalf("unexpected admin reply state: msg=%+v updated=%+v", replyMsg, updated)
	}

	// User cannot access another user's feedback
	if _, err = svc.GetUserFeedbackDetail(context.Background(), "user-2", f.ID); err == nil {
		t.Fatalf("expected forbidden error when accessing another user's feedback")
	}

	// User replies to done ticket -> reopens to pending
	userReply, reopened, err := svc.ReplyUserFeedback(context.Background(), "user-1", f.ID, "Still happening on v1.2.4")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if userReply.SenderType != domain.FeedbackSenderUser || reopened.Status != domain.FeedbackStatusPending || len(reopened.Messages) != 3 {
		t.Fatalf("expected ticket reopened to pending with 3 messages, got status=%q msgs=%d", reopened.Status, len(reopened.Messages))
	}
}

func TestFeedbackService_CreatePublicWebFeedback(t *testing.T) {
	repo := newMockFeedbackRepo()
	svc := NewFeedbackService(repo, nil, nil)

	f, err := svc.CreatePublicFeedback(context.Background(), domain.CreatePublicFeedbackRequest{
		Name:    "Siti",
		Email:   "siti@example.com",
		Product: "Koda DB",
		Topic:   "Billing & License",
		Message: "Need invoice for team plan",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.Source != domain.FeedbackSourceWeb {
		t.Fatalf("expected source 'web', got %q", f.Source)
	}
	if f.UserID != "" {
		t.Fatalf("expected empty user_id for web feedback, got %q", f.UserID)
	}
	if f.ContactEmail != "siti@example.com" || f.ContactName != "Siti" {
		t.Fatalf("unexpected contact info: %+v", f)
	}
	if f.Subject != "[Koda DB] Billing & License" {
		t.Fatalf("unexpected generated subject: %q", f.Subject)
	}
}
