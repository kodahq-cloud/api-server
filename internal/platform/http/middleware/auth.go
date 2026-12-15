package middleware

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

func AuthMiddleware(tokenMaker ports.TokenMaker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				handler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "authorization header missing"))
				return
			}

			fields := strings.Fields(authHeader)
			if len(fields) < 2 || !strings.EqualFold(fields[0], "bearer") {
				handler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "invalid authorization header format"))
				return
			}

			accessToken := fields[1]
			payload, err := tokenMaker.VerifyToken(accessToken)
			if err != nil {
				handler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "invalid or expired token", err))
				return
			}

			ctx := context.WithValue(r.Context(), domain.AuthorizationPayloadKey, payload)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func AdminAuthMiddleware(tokenMaker ports.TokenMaker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var token string
			usedCookieAuth := false

			authHeader := r.Header.Get("Authorization")
			if authHeader != "" {
				fields := strings.Fields(authHeader)
				if len(fields) < 2 || !strings.EqualFold(fields[0], "bearer") {
					handler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "invalid authorization header format"))
					return
				}
				token = fields[1]
			} else if c, err := r.Cookie("koda_admin_access"); err == nil && strings.TrimSpace(c.Value) != "" {
				token = strings.TrimSpace(c.Value)
				usedCookieAuth = true
			} else {
				handler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "authorization header missing"))
				return
			}

			if usedCookieAuth {
				switch r.Method {
				case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
					csrfCookie, err := r.Cookie("koda_admin_csrf")
					csrfHeader := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
					if err != nil || strings.TrimSpace(csrfCookie.Value) == "" || csrfHeader == "" ||
						subtle.ConstantTimeCompare([]byte(strings.TrimSpace(csrfCookie.Value)), []byte(csrfHeader)) != 1 {
						handler.ResponseError(w, r, utils.NewAppError(http.StatusForbidden, "invalid or missing CSRF token"))
						return
					}
				}
			}

			payload, err := tokenMaker.VerifyToken(token)
			if err != nil {
				handler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "invalid or expired token", err))
				return
			}

			if payload.Role != "admin" {
				handler.ResponseError(w, r, utils.NewAppError(http.StatusForbidden, "admin access required"))
				return
			}

			ctx := context.WithValue(r.Context(), domain.AuthorizationPayloadKey, payload)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
