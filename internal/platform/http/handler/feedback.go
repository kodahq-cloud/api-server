package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

type FeedbackHandler struct {
	feedbackService ports.FeedbackService
	validate        *validator.Validate
}

func NewFeedbackHandler(feedbackService ports.FeedbackService, validate *validator.Validate) *FeedbackHandler {
	return &FeedbackHandler{
		feedbackService: feedbackService,
		validate:        validate,
	}
}

func (h *FeedbackHandler) CreateFeedback(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	var req domain.CreateFeedbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}
	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.feedbackService.CreateFeedback(r.Context(), payload.UserID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseCreated(w, r, "Feedback submitted successfully", res)
}

func (h *FeedbackHandler) CreatePublicFeedback(w http.ResponseWriter, r *http.Request) {
	var req domain.CreatePublicFeedbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}
	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.feedbackService.CreatePublicFeedback(r.Context(), req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseCreated(w, r, "Support message submitted successfully", map[string]any{
		"id":      res.ID,
		"source":  res.Source,
		"status":  res.Status,
		"subject": res.Subject,
	})
}

func (h *FeedbackHandler) ListMyFeedbacks(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	res, err := h.feedbackService.ListUserFeedbacks(r.Context(), payload.UserID, domain.FeedbackListFilter{
		Status: q.Get("status"),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Feedbacks retrieved successfully", res)
}

func (h *FeedbackHandler) GetMyFeedbackDetail(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "feedback id is required", domain.ErrInvalidInput))
		return
	}

	res, err := h.feedbackService.GetUserFeedbackDetail(r.Context(), payload.UserID, id)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Feedback detail retrieved successfully", res)
}

func (h *FeedbackHandler) ReplyMyFeedback(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "feedback id is required", domain.ErrInvalidInput))
		return
	}

	var req domain.ReplyFeedbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}
	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	msg, feedback, err := h.feedbackService.ReplyUserFeedback(r.Context(), payload.UserID, id, req.Message)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseCreated(w, r, "Reply sent successfully", map[string]any{
		"message":  msg,
		"feedback": feedback,
	})
}

func (h *FeedbackHandler) AdminListFeedbacks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	res, err := h.feedbackService.AdminListFeedbacks(r.Context(), domain.FeedbackListFilter{
		Status: q.Get("status"),
		Source: q.Get("source"),
		Search: q.Get("search"),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Feedbacks retrieved successfully", res)
}

func (h *FeedbackHandler) AdminGetFeedbackDetail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "feedback id is required", domain.ErrInvalidInput))
		return
	}

	res, err := h.feedbackService.AdminGetFeedbackDetail(r.Context(), id)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Feedback detail retrieved successfully", res)
}

func (h *FeedbackHandler) AdminReplyFeedback(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "feedback id is required", domain.ErrInvalidInput))
		return
	}

	var req domain.ReplyFeedbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}
	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	msg, feedback, err := h.feedbackService.AdminReplyFeedback(r.Context(), payload.UserID, id, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseCreated(w, r, "Reply sent successfully", map[string]any{
		"message":  msg,
		"feedback": feedback,
	})
}

func (h *FeedbackHandler) AdminUpdateFeedbackStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "feedback id is required", domain.ErrInvalidInput))
		return
	}

	var req domain.UpdateFeedbackStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}
	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.feedbackService.AdminUpdateFeedbackStatus(r.Context(), id, req.Status)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Feedback status updated successfully", res)
}
