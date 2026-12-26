package middleware

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

// NewSessionValidator returns a SessionValidator that verifies the token's session
// is still active in Redis or PostgreSQL (so logout, revocation, and bans take effect immediately).
func NewSessionValidator(cacheStore ports.CacheStore, sessionRepo ports.SessionRepository) ports.SessionValidator {
	return func(ctx context.Context, payload *domain.TokenPayload) error {
		if payload == nil || payload.Role == "admin" {
			return nil
		}
		if cacheStore != nil {
			if uid, err := cacheStore.GetRefreshToken(ctx, payload.ID); err == nil && uid == payload.UserID {
				return nil
			}
		}
		if sessionRepo != nil {
			if sess, err := sessionRepo.FindByTokenID(ctx, payload.ID); err == nil && sess != nil && sess.UserID == payload.UserID && sess.ExpiresAt.After(time.Now().UTC()) {
				return nil
			}
		}
		if cacheStore == nil && sessionRepo == nil {
			return nil
		}
		return errors.New("session revoked or expired")
	}
}

func AuthMiddleware(tokenMaker ports.TokenMaker, validators ...ports.SessionValidator) func(http.Handler) http.Handler {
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

			product := domain.NormalizeProduct(r.Header.Get(domain.ProductMetadataKey))
			reqCtx := domain.WithProduct(r.Context(), product)
			if payload.Role != "admin" && payload.EffectiveProduct() != product {
				handler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "invalid token product"))
				return
			}

			for _, validate := range validators {
				if validate != nil {
					if valErr := validate(reqCtx, payload); valErr != nil {
						handler.ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "session has been revoked", valErr))
						return
					}
				}
			}

			ctx := context.WithValue(reqCtx, domain.AuthorizationPayloadKey, payload)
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
