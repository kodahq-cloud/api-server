package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/go-chi/chi/v5/middleware"
)

// Response represents the standard JSON API response structure
type Response struct {
	RequestID string      `json:"request_id"`
	Msg       string      `json:"msg"`
	Data      interface{} `json:"data"`
}

// ResponseJSON sends a standardized JSON response
func ResponseJSON(w http.ResponseWriter, r *http.Request, statusCode int, msg string, data interface{}) {
	reqID := middleware.GetReqID(r.Context())
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	resp := Response{
		RequestID: reqID,
		Msg:       msg,
		Data:      data,
	}

	_ = json.NewEncoder(w).Encode(resp)
}

// ResponseOK sends an HTTP 200 OK standard response
func ResponseOK(w http.ResponseWriter, r *http.Request, msg string, data interface{}) {
	ResponseJSON(w, r, http.StatusOK, msg, data)
}

// ResponseCreated sends an HTTP 201 Created standard response
func ResponseCreated(w http.ResponseWriter, r *http.Request, msg string, data interface{}) {
	ResponseJSON(w, r, http.StatusCreated, msg, data)
}

// ResponseError handles AppError or standard error rendering with the appropriate HTTP status code
func ResponseError(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *utils.AppError
	if errors.As(err, &appErr) {
		ResponseJSON(w, r, appErr.Code, appErr.Message, nil)
		return
	}

	ResponseJSON(w, r, http.StatusInternalServerError, err.Error(), nil)
}
