package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type mockFeedbackService struct {
	adminListFilter domain.FeedbackListFilter
	updatedStatus   string
}

func (m *mockFeedbackService) CreateFeedback(_ context.Context, userID string, req domain.CreateFeedbackRequest) (*domain.Feedback, error) {
	return &domain.Feedback{
		ID:      "fb-1",
		UserID:  userID,
		Source:  domain.FeedbackSourceApp,
		Subject: req.Subject,
		Status:  domain.FeedbackStatusPending,
	}, nil
}

func (m *mockFeedbackService) CreatePublicFeedback(_ context.Context, req domain.CreatePublicFeedbackRequest) (*domain.Feedback, error) {
	return &domain.Feedback{
		ID:           "fb-web-1",
		Source:       domain.FeedbackSourceWeb,
		Product:      req.Product,
		Topic:        req.Topic,
		ContactName:  req.Name,
		ContactEmail: req.Email,
		Subject:      req.Subject,
		Status:       domain.FeedbackStatusPending,
	}, nil
}

func (m *mockFeedbackService) ListUserFeedbacks(_ context.Context, _ string, _ domain.FeedbackListFilter) (*domain.FeedbackListResponse, error) {
	return &domain.FeedbackListResponse{Feedbacks: []domain.Feedback{}, Total: 0, Page: 1, Limit: 20, TotalPages: 1}, nil
}

func (m *mockFeedbackService) GetUserFeedbackDetail(_ context.Context, userID, feedbackID string) (*domain.Feedback, error) {
	return &domain.Feedback{ID: feedbackID, UserID: userID, Subject: "Help", Status: domain.FeedbackStatusPending}, nil
}

func (m *mockFeedbackService) ReplyUserFeedback(_ context.Context, userID, feedbackID, message string) (*domain.FeedbackMessage, *domain.Feedback, error) {
	return &domain.FeedbackMessage{ID: "msg-1", FeedbackID: feedbackID, SenderType: domain.FeedbackSenderUser, SenderID: userID, Message: message},
		&domain.Feedback{ID: feedbackID, UserID: userID, Status: domain.FeedbackStatusPending}, nil
}

func (m *mockFeedbackService) AdminListFeedbacks(_ context.Context, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error) {
	m.adminListFilter = filter
	return &domain.FeedbackListResponse{Feedbacks: []domain.Feedback{}, Total: 0, Page: 1, Limit: 20, TotalPages: 1}, nil
}

func (m *mockFeedbackService) AdminGetFeedbackDetail(_ context.Context, feedbackID string) (*domain.Feedback, error) {
	return &domain.Feedback{ID: feedbackID, Subject: "Help", Status: domain.FeedbackStatusPending}, nil
}

func (m *mockFeedbackService) AdminReplyFeedback(_ context.Context, adminID, feedbackID string, req domain.ReplyFeedbackRequest) (*domain.FeedbackMessage, *domain.Feedback, error) {
	status := req.Status
	if status == "" {
		status = domain.FeedbackStatusPending
	}
	return &domain.FeedbackMessage{ID: "msg-2", FeedbackID: feedbackID, SenderType: domain.FeedbackSenderAdmin, SenderID: adminID, Message: req.Message},
		&domain.Feedback{ID: feedbackID, Status: status}, nil
}

func (m *mockFeedbackService) AdminUpdateFeedbackStatus(_ context.Context, feedbackID, status string) (*domain.Feedback, error) {
	m.updatedStatus = status
	return &domain.Feedback{ID: feedbackID, Status: status}, nil
}

func TestFeedbackHandler_AdminEndpoints(t *testing.T) {
	svc := &mockFeedbackService{}
	h := NewFeedbackHandler(svc, validator.New())

	// List feedbacks with status=done&source=web
	req := httptest.NewRequest(http.MethodGet, "/admin/feedbacks?status=done&source=web&page=1&limit=10", nil)
	rec := httptest.NewRecorder()
	h.AdminListFeedbacks(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if svc.adminListFilter.Status != "done" {
		t.Fatalf("expected filter status 'done', got %q", svc.adminListFilter.Status)
	}
	if svc.adminListFilter.Source != "web" {
		t.Fatalf("expected filter source 'web', got %q", svc.adminListFilter.Source)
	}

	// Public web support submission
	pubBody, _ := json.Marshal(domain.CreatePublicFeedbackRequest{
		Name:    "Budi",
		Email:   "budi@example.com",
		Product: "Koda API",
		Topic:   "Bug Report",
		Message: "Crash when importing Postman collection",
	})
	reqPub := httptest.NewRequest(http.MethodPost, "/support", bytes.NewReader(pubBody))
	recPub := httptest.NewRecorder()
	h.CreatePublicFeedback(recPub, reqPub)
	if recPub.Code != http.StatusCreated {
		t.Fatalf("expected status 201 for public feedback, got %d: %s", recPub.Code, recPub.Body.String())
	}

	// Admin reply
	r := chi.NewRouter()
	r.Post("/admin/feedbacks/{id}/reply", h.AdminReplyFeedback)
	r.Patch("/admin/feedbacks/{id}/status", h.AdminUpdateFeedbackStatus)

	body, _ := json.Marshal(domain.ReplyFeedbackRequest{Message: "We are checking this", Status: "done"})
	reqReply := httptest.NewRequest(http.MethodPost, "/admin/feedbacks/fb-1/reply", bytes.NewReader(body))
	reqReply = reqReply.WithContext(context.WithValue(reqReply.Context(), domain.AuthorizationPayloadKey, &domain.TokenPayload{UserID: "admin-1"}))
	recReply := httptest.NewRecorder()
	r.ServeHTTP(recReply, reqReply)
	if recReply.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d", recReply.Code)
	}

	// Admin status update
	statusBody, _ := json.Marshal(domain.UpdateFeedbackStatusRequest{Status: "pending"})
	reqStatus := httptest.NewRequest(http.MethodPatch, "/admin/feedbacks/fb-1/status", bytes.NewReader(statusBody))
	recStatus := httptest.NewRecorder()
	r.ServeHTTP(recStatus, reqStatus)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recStatus.Code)
	}
	if svc.updatedStatus != "pending" {
		t.Fatalf("expected updated status 'pending', got %q", svc.updatedStatus)
	}
}
