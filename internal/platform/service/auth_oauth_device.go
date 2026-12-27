package service

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

const deviceApprovalTTL = 5 * time.Minute

var oauthHTTPClient = utils.NewOutboundHTTPClient(20 * time.Second)

type oauthUserProfile struct {
	ProviderUserID string
	Email          string
	EmailVerified  bool
	Name           string
	Username       string
}

func (s *authService) checkUserBanStatus(ctx context.Context, user *domain.User) error {
	if user.Status != domain.UserStatusBanned {
		return nil
	}
	now := time.Now().UTC()
	if user.BannedUntil != nil && now.After(*user.BannedUntil) {
		user.Status = domain.UserStatusActive
		user.BannedUntil = nil
		user.BanReason = ""
		user.UpdatedAt = now
		_ = s.userRepo.Update(ctx, user)
		return nil
	}
	reason := strings.TrimSpace(user.BanReason)
	if user.BannedUntil != nil {
		untilStr := user.BannedUntil.UTC().Format("2006-01-02 15:04 UTC")
		msg := fmt.Sprintf("Your account is temporarily banned until %s", untilStr)
		if reason != "" {
			msg += fmt.Sprintf(". Reason: %s", reason)
		}
		return utils.NewAppError(http.StatusForbidden, msg, domain.ErrAccountLocked)
	}
	msg := "Your account has been permanently banned"
	if reason != "" {
		msg += fmt.Sprintf(". Reason: %s", reason)
	}
	return utils.NewAppError(http.StatusForbidden, msg, domain.ErrAccountLocked)
}

func (s *authService) issueSessionTokens(ctx context.Context, user *domain.User, deviceName, ipAddress, userAgent string) (*domain.LoginResponse, error) {
	product := domain.ProductFromContext(ctx)

	sessionTokenUUID, err := uuid.NewV7()
	if err != nil {
		sessionTokenUUID = uuid.Must(uuid.NewRandom())
	}
	sessionTokenID := sessionTokenUUID.String()

	accessToken, _, err := s.tokenMaker.CreateTokenWithIDAndProduct(sessionTokenID, user.ID, product, s.config.TokenDuration)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate access token", err)
	}

	refreshToken, refreshPayload, err := s.tokenMaker.CreateTokenWithIDAndProduct(sessionTokenID, user.ID, product, s.config.RefreshTokenDuration)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate refresh token", err)
	}

	if err := s.cacheStore.SetRefreshToken(ctx, sessionTokenID, user.ID, s.config.RefreshTokenDuration); err != nil {
		log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to store refresh token in Redis")
	}

	if s.sessionRepo != nil {
		devName := strings.TrimSpace(deviceName)
		if devName == "" {
			devName = "Desktop Client"
		}
		userSession := &domain.UserSession{
			UserID:       user.ID,
			ProductID:    domain.ResolveReleaseProductID(product),
			TokenID:      sessionTokenID,
			DeviceName:   devName,
			IPAddress:    ipAddress,
			UserAgent:    userAgent,
			CreatedAt:    time.Now().UTC(),
			LastActiveAt: time.Now().UTC(),
			ExpiresAt:    refreshPayload.ExpiredAt,
		}
		if err := s.sessionRepo.Create(ctx, userSession); err != nil {
			log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to create user session in database")
		}

		maxSessions := 3
		if s.config != nil && s.config.MaxUserSessions > 0 {
			maxSessions = s.config.MaxUserSessions
		}
		evicted, err := s.sessionRepo.EnforceMaxSessions(ctx, user.ID, maxSessions)
		if err != nil {
			log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to enforce max sessions limit")
		} else {
			for _, ev := range evicted {
				_ = s.cacheStore.DeleteRefreshToken(ctx, ev.TokenID)
			}
		}
	}

	return &domain.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		User:         user.ToResponse(),
	}, nil
}

func (s *authService) SetupEncryptionKeys(ctx context.Context, userID, publicKey, encryptedPrivateKey string) (*domain.UserResponse, error) {
	publicKey = strings.TrimSpace(publicKey)
	encryptedPrivateKey = strings.TrimSpace(encryptedPrivateKey)
	if userID == "" || publicKey == "" || encryptedPrivateKey == "" {
		return nil, domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to find user", err)
	}

	user.PublicKey = publicKey
	user.EncryptedPrivateKey = encryptedPrivateKey
	user.UpdatedAt = time.Now().UTC()

	if err := s.userRepo.Update(ctx, user); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update encryption keys", err)
	}

	return user.ToResponse(), nil
}

func (s *authService) VerifyPassword(ctx context.Context, userID, password string) (bool, error) {
	if userID == "" || password == "" {
		return false, domain.ErrInvalidInput
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return false, domain.ErrUserNotFound
		}
		return false, utils.NewAppError(http.StatusInternalServerError, "failed to find user", err)
	}
	if strings.TrimSpace(user.Password) == "" {
		return false, nil
	}
	if err := security.CheckPassword(password, user.Password); err != nil {
		return false, nil
	}
	return true, nil
}

func (s *authService) SetPassword(ctx context.Context, userID, newPassword string) error {
	if userID == "" || newPassword == "" {
		return domain.ErrInvalidInput
	}
	if len(newPassword) < 6 {
		return utils.NewAppError(http.StatusBadRequest, "password must be at least 6 characters", nil)
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrUserNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to find user", err)
	}
	if strings.TrimSpace(user.Password) != "" {
		return utils.NewAppError(http.StatusBadRequest, "password is already set; use change password instead", nil)
	}
	hashed, err := security.HashPassword(newPassword)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to hash password", err)
	}
	user.Password = hashed
	user.UpdatedAt = time.Now().UTC()
	if err := s.userRepo.Update(ctx, user); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to save password", err)
	}
	return nil
}

func (s *authService) GetOAuthConfig(ctx context.Context, provider string) (*domain.OAuthConfigResponse, error) {
	p := strings.ToLower(strings.TrimSpace(provider))
	switch p {
	case domain.OAuthProviderGoogle:
		if strings.TrimSpace(s.config.GoogleClientID) == "" {
			return nil, utils.NewAppError(http.StatusBadRequest, "Google OAuth is not configured on the server", nil)
		}
		return &domain.OAuthConfigResponse{
			Provider: domain.OAuthProviderGoogle,
			ClientID: s.config.GoogleClientID,
			AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
			Scopes:   "openid email profile",
		}, nil
	case domain.OAuthProviderGitHub:
		if strings.TrimSpace(s.config.GitHubClientID) == "" {
			return nil, utils.NewAppError(http.StatusBadRequest, "GitHub OAuth is not configured on the server", nil)
		}
		return &domain.OAuthConfigResponse{
			Provider: domain.OAuthProviderGitHub,
			ClientID: s.config.GitHubClientID,
			AuthURL:  "https://github.com/login/oauth/authorize",
			Scopes:   "read:user user:email",
		}, nil
	default:
		return nil, utils.NewAppError(http.StatusBadRequest, "unsupported OAuth provider", nil)
	}
}

func (s *authService) verifyGoogleIDToken(ctx context.Context, httpClient *http.Client, idToken string) (*oauthUserProfile, error) {
	if idToken == "" {
		return nil, domain.ErrInvalidInput
	}
	allowedAudiences := make([]string, 0, 3)
	for _, id := range []string{s.config.GoogleClientID, s.config.GoogleAndroidClientID, s.config.GoogleIOSClientID} {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			allowedAudiences = append(allowedAudiences, trimmed)
		}
	}
	if len(allowedAudiences) == 0 {
		return nil, utils.NewAppError(http.StatusBadRequest, "Google OAuth client ID is not configured", nil)
	}

	endpoint := "https://oauth2.googleapis.com/tokeninfo?id_token=" + url.QueryEscape(idToken)
	infoReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	infoResp, err := httpClient.Do(infoReq)
	if err != nil {
		return nil, utils.NewAppError(http.StatusBadGateway, "failed to verify Google ID token", err)
	}
	defer infoResp.Body.Close()
	body, _ := io.ReadAll(infoResp.Body)
	if infoResp.StatusCode >= 400 {
		return nil, utils.NewAppError(http.StatusUnauthorized, "invalid Google ID token", nil)
	}

	var claims struct {
		Iss           string          `json:"iss"`
		Aud           string          `json:"aud"`
		Sub           string          `json:"sub"`
		Email         string          `json:"email"`
		EmailVerified json.RawMessage `json:"email_verified"`
		Name          string          `json:"name"`
	}
	if err := json.Unmarshal(body, &claims); err != nil || strings.TrimSpace(claims.Sub) == "" {
		return nil, utils.NewAppError(http.StatusBadGateway, "invalid Google tokeninfo payload", err)
	}
	if claims.Iss != "https://accounts.google.com" && claims.Iss != "accounts.google.com" {
		return nil, utils.NewAppError(http.StatusUnauthorized, "invalid Google ID token issuer", nil)
	}
	audOK := false
	for _, aud := range allowedAudiences {
		if claims.Aud == aud {
			audOK = true
			break
		}
	}
	if !audOK {
		return nil, utils.NewAppError(http.StatusUnauthorized, "Google ID token audience mismatch", nil)
	}
	verifiedStr := strings.Trim(strings.TrimSpace(string(claims.EmailVerified)), `"`)
	if !strings.EqualFold(verifiedStr, "true") || strings.TrimSpace(claims.Email) == "" {
		return nil, utils.NewAppError(http.StatusUnauthorized, "Google account email is not verified", nil)
	}
	name := strings.TrimSpace(claims.Name)
	if name == "" {
		name = strings.Split(claims.Email, "@")[0]
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	return &oauthUserProfile{
		ProviderUserID: claims.Sub,
		Email:          email,
		EmailVerified:  true,
		Name:           name,
		Username:       email,
	}, nil
}

func (s *authService) exchangeOAuthCode(ctx context.Context, req domain.OAuthLoginRequest) (*oauthUserProfile, error) {
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	idToken := strings.TrimSpace(req.IDToken)
	if idToken == "" && provider == domain.OAuthProviderGoogle && strings.TrimSpace(req.RedirectURI) == "id_token" {
		idToken = strings.TrimSpace(req.Code)
	}
	if idToken == "" && (strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.RedirectURI) == "") {
		return nil, domain.ErrInvalidInput
	}

	httpClient := oauthHTTPClient

	switch provider {
	case domain.OAuthProviderGoogle:
		if idToken != "" {
			return s.verifyGoogleIDToken(ctx, httpClient, idToken)
		}
		if s.config.GoogleClientID == "" || s.config.GoogleClientSecret == "" {
			return nil, utils.NewAppError(http.StatusBadRequest, "Google OAuth credentials are not configured", nil)
		}
		form := url.Values{
			"client_id":     {s.config.GoogleClientID},
			"client_secret": {s.config.GoogleClientSecret},
			"code":          {req.Code},
			"redirect_uri":  {req.RedirectURI},
			"grant_type":    {"authorization_code"},
		}
		if strings.TrimSpace(req.CodeVerifier) != "" {
			form.Set("code_verifier", req.CodeVerifier)
		}
		tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
		if err != nil {
			return nil, err
		}
		tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		tokenResp, err := httpClient.Do(tokenReq)
		if err != nil {
			return nil, utils.NewAppError(http.StatusBadGateway, "failed to exchange Google OAuth code", err)
		}
		defer tokenResp.Body.Close()
		body, _ := io.ReadAll(tokenResp.Body)
		if tokenResp.StatusCode >= 400 {
			return nil, utils.NewAppError(http.StatusUnauthorized, fmt.Sprintf("Google OAuth token exchange failed: %s", string(body)), nil)
		}
		var tok struct {
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(body, &tok); err != nil || tok.AccessToken == "" {
			return nil, utils.NewAppError(http.StatusBadGateway, "invalid Google OAuth token response", err)
		}

		userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", nil)
		if err != nil {
			return nil, err
		}
		userReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		userResp, err := httpClient.Do(userReq)
		if err != nil {
			return nil, utils.NewAppError(http.StatusBadGateway, "failed to fetch Google user profile", err)
		}
		defer userResp.Body.Close()
		userBody, _ := io.ReadAll(userResp.Body)
		if userResp.StatusCode >= 400 {
			return nil, utils.NewAppError(http.StatusUnauthorized, "failed to verify Google user profile", nil)
		}
		var gUser struct {
			Sub           string `json:"sub"`
			Email         string `json:"email"`
			EmailVerified bool   `json:"email_verified"`
			Name          string `json:"name"`
		}
		if err := json.Unmarshal(userBody, &gUser); err != nil || gUser.Sub == "" {
			return nil, utils.NewAppError(http.StatusBadGateway, "invalid Google userinfo payload", err)
		}
		if !gUser.EmailVerified || strings.TrimSpace(gUser.Email) == "" {
			return nil, utils.NewAppError(http.StatusUnauthorized, "Google account email is not verified", nil)
		}
		name := strings.TrimSpace(gUser.Name)
		if name == "" {
			name = strings.Split(gUser.Email, "@")[0]
		}
		return &oauthUserProfile{
			ProviderUserID: gUser.Sub,
			Email:          strings.ToLower(strings.TrimSpace(gUser.Email)),
			EmailVerified:  gUser.EmailVerified,
			Name:           name,
			Username:       strings.ToLower(strings.TrimSpace(gUser.Email)),
		}, nil

	case domain.OAuthProviderGitHub:
		if s.config.GitHubClientID == "" || s.config.GitHubClientSecret == "" {
			return nil, utils.NewAppError(http.StatusBadRequest, "GitHub OAuth credentials are not configured", nil)
		}
		form := url.Values{
			"client_id":     {s.config.GitHubClientID},
			"client_secret": {s.config.GitHubClientSecret},
			"code":          {req.Code},
			"redirect_uri":  {req.RedirectURI},
		}
		if strings.TrimSpace(req.CodeVerifier) != "" {
			form.Set("code_verifier", req.CodeVerifier)
		}
		tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
		if err != nil {
			return nil, err
		}
		tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		tokenReq.Header.Set("Accept", "application/json")
		tokenResp, err := httpClient.Do(tokenReq)
		if err != nil {
			return nil, utils.NewAppError(http.StatusBadGateway, "failed to exchange GitHub OAuth code", err)
		}
		defer tokenResp.Body.Close()
		body, _ := io.ReadAll(tokenResp.Body)
		if tokenResp.StatusCode >= 400 {
			return nil, utils.NewAppError(http.StatusUnauthorized, "GitHub OAuth token exchange failed", nil)
		}
		var tok struct {
			AccessToken string `json:"access_token"`
			Error       string `json:"error"`
		}
		if err := json.Unmarshal(body, &tok); err != nil || tok.AccessToken == "" {
			return nil, utils.NewAppError(http.StatusUnauthorized, "GitHub OAuth returned no access token", nil)
		}

		userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
		if err != nil {
			return nil, err
		}
		userReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		userReq.Header.Set("Accept", "application/vnd.github+json")
		userResp, err := httpClient.Do(userReq)
		if err != nil {
			return nil, utils.NewAppError(http.StatusBadGateway, "failed to fetch GitHub user profile", err)
		}
		defer userResp.Body.Close()
		userBody, _ := io.ReadAll(userResp.Body)
		if userResp.StatusCode >= 400 {
			return nil, utils.NewAppError(http.StatusUnauthorized, "failed to verify GitHub user profile", nil)
		}
		var ghUser struct {
			ID    int64  `json:"id"`
			Login string `json:"login"`
			Name  string `json:"name"`
			Email string `json:"email"`
		}
		if err := json.Unmarshal(userBody, &ghUser); err != nil || ghUser.ID == 0 {
			return nil, utils.NewAppError(http.StatusBadGateway, "invalid GitHub user payload", err)
		}

		// Fetch verified primary email from /user/emails
		emailReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user/emails", nil)
		if err != nil {
			return nil, err
		}
		emailReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		emailReq.Header.Set("Accept", "application/vnd.github+json")
		emailResp, err := httpClient.Do(emailReq)
		var verifiedEmail string
		if err == nil {
			defer emailResp.Body.Close()
			emailBody, _ := io.ReadAll(emailResp.Body)
			var emails []struct {
				Email    string `json:"email"`
				Primary  bool   `json:"primary"`
				Verified bool   `json:"verified"`
			}
			if json.Unmarshal(emailBody, &emails) == nil {
				for _, e := range emails {
					if e.Verified && e.Primary {
						verifiedEmail = e.Email
						break
					}
				}
				if verifiedEmail == "" {
					for _, e := range emails {
						if e.Verified {
							verifiedEmail = e.Email
							break
						}
					}
				}
			}
		}
		if verifiedEmail == "" {
			return nil, utils.NewAppError(http.StatusUnauthorized, "GitHub account does not have a verified email", nil)
		}
		name := strings.TrimSpace(ghUser.Name)
		if name == "" {
			name = ghUser.Login
		}
		return &oauthUserProfile{
			ProviderUserID: fmt.Sprintf("%d", ghUser.ID),
			Email:          strings.ToLower(strings.TrimSpace(verifiedEmail)),
			EmailVerified:  true,
			Name:           name,
			Username:       ghUser.Login,
		}, nil

	default:
		return nil, utils.NewAppError(http.StatusBadRequest, "unsupported OAuth provider", nil)
	}
}

func (s *authService) OAuthLogin(ctx context.Context, req domain.OAuthLoginRequest) (*domain.OAuthLoginResponse, error) {
	if s.identityRepo == nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "OAuth identity repository is not initialized", nil)
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	profile, err := s.exchangeOAuthCode(ctx, req)
	if err != nil {
		return nil, err
	}

	identity, err := s.identityRepo.FindByProvider(ctx, provider, profile.ProviderUserID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to lookup OAuth identity", err)
	}

	var user *domain.User
	isNewUser := false

	if identity != nil {
		user, err = s.userRepo.FindByID(ctx, identity.UserID)
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load user for OAuth identity", err)
		}
	} else {
		existingUser, err := s.userRepo.FindByEmail(ctx, profile.Email)
		if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check existing user email", err)
		}
		if existingUser != nil && existingUser.Status != domain.UserStatusInvitation {
			return nil, utils.NewAppError(http.StatusConflict, "an account with this email already exists; please sign in with your existing method and link this provider in Settings", nil)
		}

		now := time.Now().UTC()
		if existingUser != nil && existingUser.Status == domain.UserStatusInvitation {
			existingUser.Name = profile.Name
			existingUser.EmailVerified = true
			existingUser.Status = domain.UserStatusActive
			existingUser.UpdatedAt = now
			if err := s.userRepo.Update(ctx, existingUser); err != nil {
				return nil, utils.NewAppError(http.StatusInternalServerError, "failed to activate invited user", err)
			}
			user = existingUser
		} else {
			userID, err := uuid.NewV7()
			if err != nil {
				userID = uuid.Must(uuid.NewRandom())
			}
			user = &domain.User{
				ID:            userID.String(),
				Name:          profile.Name,
				Email:         profile.Email,
				EmailVerified: true,
				Password:      "",
				Status:        domain.UserStatusActive,
				Timezone:      "UTC",
				Language:      "en",
				Theme:         "system",
				Plan:          domain.SubscriptionPlanFree,
				CreatedAt:     now,
				UpdatedAt:     now,
			}
			if err := s.userRepo.Create(ctx, user); err != nil {
				return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create OAuth user", err)
			}
		}

		newIdentity := &domain.OAuthIdentity{
			UserID:           user.ID,
			Provider:         provider,
			ProviderUserID:   profile.ProviderUserID,
			ProviderEmail:    profile.Email,
			ProviderUsername: profile.Username,
			CreatedAt:        now,
		}
		if err := s.identityRepo.Create(ctx, newIdentity); err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to save OAuth identity", err)
		}
		isNewUser = true
	}

	if err := s.checkUserBanStatus(ctx, user); err != nil {
		return nil, err
	}

	loginResp, err := s.issueSessionTokens(ctx, user, req.DeviceName, req.IPAddress, req.UserAgent)
	if err != nil {
		return nil, err
	}

	return &domain.OAuthLoginResponse{
		AccessToken:  loginResp.AccessToken,
		RefreshToken: loginResp.RefreshToken,
		User:         loginResp.User,
		IsNewUser:    isNewUser,
	}, nil
}

func (s *authService) ListLinkedIdentities(ctx context.Context, userID string) ([]*domain.OAuthIdentity, bool, error) {
	if s.identityRepo == nil {
		return nil, false, utils.NewAppError(http.StatusInternalServerError, "OAuth identity repository is not initialized", nil)
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	identities, err := s.identityRepo.ListByUserID(ctx, userID)
	if err != nil {
		return nil, false, utils.NewAppError(http.StatusInternalServerError, "failed to list linked identities", err)
	}
	return identities, strings.TrimSpace(user.Password) != "", nil
}

func (s *authService) LinkOAuthIdentity(ctx context.Context, userID string, req domain.OAuthLoginRequest) (*domain.OAuthIdentity, error) {
	if s.identityRepo == nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "OAuth identity repository is not initialized", nil)
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	profile, err := s.exchangeOAuthCode(ctx, req)
	if err != nil {
		return nil, err
	}

	existing, err := s.identityRepo.FindByProvider(ctx, provider, profile.ProviderUserID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check OAuth identity", err)
	}
	if existing != nil {
		if existing.UserID == userID {
			return existing, nil
		}
		return nil, utils.NewAppError(http.StatusConflict, "this external account is already linked to another Koda user", nil)
	}

	identity := &domain.OAuthIdentity{
		UserID:           userID,
		Provider:         provider,
		ProviderUserID:   profile.ProviderUserID,
		ProviderEmail:    profile.Email,
		ProviderUsername: profile.Username,
		CreatedAt:        time.Now().UTC(),
	}
	if err := s.identityRepo.Create(ctx, identity); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to link OAuth identity", err)
	}
	return identity, nil
}

func (s *authService) UnlinkOAuthIdentity(ctx context.Context, userID, provider string) error {
	if s.identityRepo == nil {
		return utils.NewAppError(http.StatusInternalServerError, "OAuth identity repository is not initialized", nil)
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	identities, err := s.identityRepo.ListByUserID(ctx, userID)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to check linked identities", err)
	}

	remainingProviders := 0
	found := false
	for _, id := range identities {
		if id.Provider == provider {
			found = true
		} else {
			remainingProviders++
		}
	}
	if !found {
		return utils.NewAppError(http.StatusNotFound, "provider is not linked to this account", nil)
	}
	if strings.TrimSpace(user.Password) == "" && remainingProviders == 0 {
		return utils.NewAppError(http.StatusBadRequest, "cannot unlink your only login method; set a password or link another provider first", nil)
	}

	if err := s.identityRepo.DeleteByUserAndProvider(ctx, userID, provider); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to unlink OAuth identity", err)
	}
	return nil
}

func generateDeviceVerificationCode(tempPublicKey string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(tempPublicKey)))
	num := binary.BigEndian.Uint32(sum[:4]) % 1000000
	return fmt.Sprintf("%03d-%03d", num/1000, num%1000)
}

func (s *authService) CreateDeviceApproval(ctx context.Context, userID, tempPublicKey, deviceName string) (*domain.DeviceApprovalRequest, error) {
	if s.deviceApprovalRepo == nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "device approval repository is not initialized", nil)
	}
	tempPublicKey = strings.TrimSpace(tempPublicKey)
	deviceName = strings.TrimSpace(deviceName)
	if userID == "" || tempPublicKey == "" {
		return nil, domain.ErrInvalidInput
	}
	if deviceName == "" {
		deviceName = "New Device"
	}

	now := time.Now().UTC()
	req := &domain.DeviceApprovalRequest{
		UserID:           userID,
		DeviceName:       deviceName,
		TempPublicKey:    tempPublicKey,
		VerificationCode: generateDeviceVerificationCode(tempPublicKey),
		Status:           domain.DeviceApprovalStatusPending,
		CreatedAt:        now,
		ExpiresAt:        now.Add(deviceApprovalTTL),
	}
	if err := s.deviceApprovalRepo.Create(ctx, req); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create device approval request", err)
	}
	return req, nil
}

func (s *authService) ListPendingDeviceApprovals(ctx context.Context, userID string) ([]*domain.DeviceApprovalRequest, error) {
	if s.deviceApprovalRepo == nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "device approval repository is not initialized", nil)
	}
	list, err := s.deviceApprovalRepo.ListPendingByUserID(ctx, userID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list pending device approvals", err)
	}
	return list, nil
}

func (s *authService) ApproveDevice(ctx context.Context, userID, requestID, encryptedPayload string) error {
	if s.deviceApprovalRepo == nil {
		return utils.NewAppError(http.StatusInternalServerError, "device approval repository is not initialized", nil)
	}
	if userID == "" || strings.TrimSpace(requestID) == "" || strings.TrimSpace(encryptedPayload) == "" {
		return domain.ErrInvalidInput
	}
	req, err := s.deviceApprovalRepo.FindByID(ctx, requestID)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to find device approval request", err)
	}
	if req == nil || req.UserID != userID {
		return utils.NewAppError(http.StatusNotFound, "device approval request not found", nil)
	}
	if time.Now().UTC().After(req.ExpiresAt) {
		_ = s.deviceApprovalRepo.UpdateStatusAndPayload(ctx, requestID, userID, domain.DeviceApprovalStatusExpired, "")
		return utils.NewAppError(http.StatusGone, "device approval request has expired", nil)
	}
	if req.Status != domain.DeviceApprovalStatusPending {
		return utils.NewAppError(http.StatusBadRequest, "device approval request is no longer pending", nil)
	}
	return s.deviceApprovalRepo.UpdateStatusAndPayload(ctx, requestID, userID, domain.DeviceApprovalStatusApproved, encryptedPayload)
}

func (s *authService) RejectDeviceApproval(ctx context.Context, userID, requestID string) error {
	if s.deviceApprovalRepo == nil {
		return utils.NewAppError(http.StatusInternalServerError, "device approval repository is not initialized", nil)
	}
	req, err := s.deviceApprovalRepo.FindByID(ctx, requestID)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to find device approval request", err)
	}
	if req == nil || req.UserID != userID {
		return utils.NewAppError(http.StatusNotFound, "device approval request not found", nil)
	}
	return s.deviceApprovalRepo.UpdateStatusAndPayload(ctx, requestID, userID, domain.DeviceApprovalStatusRejected, "")
}

func (s *authService) GetDeviceApprovalStatus(ctx context.Context, userID, requestID string) (*domain.DeviceApprovalRequest, error) {
	if s.deviceApprovalRepo == nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "device approval repository is not initialized", nil)
	}
	req, err := s.deviceApprovalRepo.FindByID(ctx, requestID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to find device approval request", err)
	}
	if req == nil || req.UserID != userID {
		return nil, utils.NewAppError(http.StatusNotFound, "device approval request not found", nil)
	}
	if req.Status == domain.DeviceApprovalStatusPending && time.Now().UTC().After(req.ExpiresAt) {
		req.Status = domain.DeviceApprovalStatusExpired
		_ = s.deviceApprovalRepo.UpdateStatusAndPayload(ctx, requestID, userID, domain.DeviceApprovalStatusExpired, "")
	}
	if req.Status == domain.DeviceApprovalStatusApproved && req.EncryptedPayload != "" {
		// One-time read: clear encrypted payload in DB once fetched
		_ = s.deviceApprovalRepo.UpdateStatusAndPayload(ctx, requestID, userID, domain.DeviceApprovalStatusCompleted, "")
	}
	return req, nil
}
