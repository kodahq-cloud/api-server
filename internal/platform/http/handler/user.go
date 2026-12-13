package handler

import (
	"net/http"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/go-playground/validator/v10"
)

type UserHandler struct {
	service  ports.UserService
	validate *validator.Validate
}

func NewUserHandler(service ports.UserService, validate *validator.Validate) *UserHandler {
	return &UserHandler{
		service:  service,
		validate: validate,
	}
}

func (h *UserHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	res, err := h.service.GetUserByID(r.Context(), payload.UserID)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "User profile retrieved successfully", res)
}
