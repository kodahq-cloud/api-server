package handler

import (
	"encoding/json"
	"net/http"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/go-playground/validator/v10"
)

type AuthHandler struct {
	authService ports.AuthService
	validate    *validator.Validate
}

func NewAuthHandler(authService ports.AuthService, validate *validator.Validate) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		validate:    validate,
	}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req domain.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.authService.Register(r.Context(), req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseCreated(w, r, "User registered successfully. Kode OTP telah dikirimkan ke email Anda", res)
}

func (h *AuthHandler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req domain.VerifyOTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	if err := h.authService.VerifyOTP(r.Context(), req); err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Email successfully verified", nil)
}

func (h *AuthHandler) ResendOTP(w http.ResponseWriter, r *http.Request) {
	var req domain.ResendOTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	if err := h.authService.ResendOTP(r.Context(), req); err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "OTP code has been successfully resent to your email", nil)
}

func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req domain.ForgotPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	if err := h.authService.ForgotPassword(r.Context(), req); err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "If an account with that email exists, a password reset OTP code has been sent.", nil)
}

func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req domain.ResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	if err := h.authService.ResetPassword(r.Context(), req); err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Your password has been successfully reset. Please login with your new password.", nil)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req domain.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.authService.Login(r.Context(), req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Login successful", res)
}

func (h *AuthHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	var req domain.RefreshTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	res, err := h.authService.RefreshToken(r.Context(), req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Token refreshed successfully", res)
}
