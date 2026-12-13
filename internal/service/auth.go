package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type authService struct {
	userRepo           ports.UserRepository
	sessionRepo        ports.SessionRepository
	workspaceRepo      ports.WorkspaceRepository
	identityRepo       ports.UserIdentityRepository
	deviceApprovalRepo ports.DeviceApprovalRepository
	tokenMaker         ports.TokenMaker
	cacheStore         ports.CacheStore
	emailSender        ports.EmailSender
	config             *config.Config
}

func NewAuthService(
	userRepo ports.UserRepository,
	sessionRepo ports.SessionRepository,
	workspaceRepo ports.WorkspaceRepository,
	tokenMaker ports.TokenMaker,
	cacheStore ports.CacheStore,
	emailSender ports.EmailSender,
	cfg *config.Config,
) ports.AuthService {
	return NewAuthServiceWithRepos(userRepo, sessionRepo, workspaceRepo, nil, nil, tokenMaker, cacheStore, emailSender, cfg)
}

func NewAuthServiceWithRepos(
	userRepo ports.UserRepository,
	sessionRepo ports.SessionRepository,
	workspaceRepo ports.WorkspaceRepository,
	identityRepo ports.UserIdentityRepository,
	deviceApprovalRepo ports.DeviceApprovalRepository,
	tokenMaker ports.TokenMaker,
	cacheStore ports.CacheStore,
	emailSender ports.EmailSender,
	cfg *config.Config,
) ports.AuthService {
	return &authService{
		userRepo:           userRepo,
		sessionRepo:        sessionRepo,
		workspaceRepo:      workspaceRepo,
		identityRepo:       identityRepo,
		deviceApprovalRepo: deviceApprovalRepo,
		tokenMaker:         tokenMaker,
		cacheStore:         cacheStore,
		emailSender:        emailSender,
		config:             cfg,
	}
}

func isDevEnv(appEnv string) bool {
	e := strings.ToLower(strings.TrimSpace(appEnv))
	return e == "development" || e == "local" || e == "dev"
}

func generateOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()+100000), nil
}

func (s *authService) Register(ctx context.Context, req domain.RegisterRequest) (*domain.UserResponse, error) {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Name = strings.TrimSpace(req.Name)

	if req.Email == "" || req.Name == "" || req.Password == "" {
		return nil, domain.ErrInvalidInput
	}

	now := time.Now().UTC()

	existingUser, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check existing user", err)
	}

	var user *domain.User

	if existingUser != nil {
		if existingUser.Status == domain.UserStatusInvitation {
			// Update the invitation user record rather than throwing already exists error
			hashedPassword, err := security.HashPassword(req.Password)
			if err != nil {
				return nil, utils.NewAppError(http.StatusInternalServerError, "failed to hash password", err)
			}
			existingUser.Name = req.Name
			existingUser.Password = hashedPassword
			existingUser.PublicKey = req.PublicKey
			existingUser.EncryptedPrivateKey = req.EncryptedPrivateKey
			existingUser.Status = domain.UserStatusActive
			existingUser.EmailVerified = false
			existingUser.UpdatedAt = now

			if err := s.userRepo.Update(ctx, existingUser); err != nil {
				log.Error().Err(err).Str("email", req.Email).Msg("Failed to update invitation user")
				return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update user profile", err)
			}
			user = existingUser
		} else {
			return nil, domain.ErrUserAlreadyExists
		}
	} else {
		userID, err := uuid.NewV7()
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate user id", err)
		}

		hashedPassword, err := security.HashPassword(req.Password)
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to hash password", err)
		}

		user = &domain.User{
			ID:                  userID.String(),
			Name:                req.Name,
			Email:               req.Email,
			EmailVerified:       false,
			Password:            hashedPassword,
			PublicKey:           req.PublicKey,
			EncryptedPrivateKey: req.EncryptedPrivateKey,
			Status:              domain.UserStatusActive,
			Timezone:            "UTC",
			Language:            "en",
			Theme:               "system",
			Plan:                domain.SubscriptionPlanFree,
			CreatedAt:           now,
			UpdatedAt:           now,
		}

		if err := s.userRepo.Create(ctx, user); err != nil {
			log.Error().Err(err).Str("email", req.Email).Msg("Failed to persist user to database")
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create user in database", err)
		}
	}

	otp, err := generateOTP()
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate otp", err)
	}

	encryptedOTP, err := security.EncryptAES(otp, s.config.OTPEncryptionKey)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to encrypt otp", err)
	}

	// Create workspace & workspace member as owner
	if s.workspaceRepo != nil {
		wsID, err := uuid.NewV7()
		if err != nil {
			wsID = uuid.Must(uuid.NewRandom())
		}

		firstName := user.Name
		if parts := strings.Fields(user.Name); len(parts) > 0 {
			firstName = parts[0]
		}
		plainName := fmt.Sprintf("%s's Workspace", firstName)

		// Generate random 32-byte DEK (Data Encryption Key)
		rawDEKBytes, err := security.GenerateRandomKey(32)
		if err != nil {
			log.Error().Err(err).Msg("Failed to generate random DEK")
		} else {
			rawDEK := base64.StdEncoding.EncodeToString(rawDEKBytes)

			// Encrypt workspace name with DEK
			encWSName, err := security.EncryptAES(plainName, rawDEK)
			if err != nil {
				log.Error().Err(err).Msg("Failed to encrypt default workspace name with DEK")
				encWSName = plainName
			}

			workspace := &domain.Workspace{
				ID:                 wsID.String(),
				Name:               encWSName,
				Type:               domain.WorkspaceTypeFree,
				CurrentPeriodStart: nil,
				SubscriptionEndAt:  nil,
				Status:             domain.WorkspaceStatusActive,
				CreatedAt:          now,
				UpdatedAt:          now,
			}

			if err := s.workspaceRepo.CreateWorkspace(ctx, workspace); err != nil {
				log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to create default workspace for user")
			} else {
				var encryptedDEK string
				if user.PublicKey != "" {
					encryptedDEK, err = security.EncryptWithPublicKey([]byte(rawDEK), user.PublicKey)
					if err != nil {
						log.Warn().Err(err).Msg("Failed to encrypt DEK with RSA public key, falling back to AES")
						encryptedDEK, _ = security.EncryptAES(rawDEK, s.config.OTPEncryptionKey)
					}
				} else {
					encryptedDEK, _ = security.EncryptAES(rawDEK, s.config.OTPEncryptionKey)
				}

				memberID, err := uuid.NewV7()
				if err != nil {
					memberID = uuid.Must(uuid.NewRandom())
				}

				inviteKeyBytes, _ := security.GenerateRandomKey(16)
				inviteKey := hex.EncodeToString(inviteKeyBytes)

				member := &domain.WorkspaceUser{
					ID:           memberID.String(),
					WorkspaceID:  workspace.ID,
					UserID:       user.ID,
					Role:         domain.WorkspaceRoleOwner,
					InviteKey:    inviteKey,
					DEKEncrypted: encryptedDEK,
					Status:       domain.WorkspaceStatusActive,
					CreatedAt:    now,
					UpdatedAt:    now,
				}

				if err := s.workspaceRepo.CreateWorkspaceUser(ctx, member); err != nil {
					log.Error().Err(err).Str("workspace_id", workspace.ID).Str("user_id", user.ID).Msg("Failed to create workspace owner user")
				} else {
					log.Info().Str("workspace_id", workspace.ID).Str("user_id", user.ID).Msg("Default workspace created for new user")
				}
			}
		}
	}

	// Store OTP in Redis
	if err := s.cacheStore.SetOTP(ctx, user.Email, encryptedOTP, s.config.OTPExpiration); err != nil {
		log.Error().Err(err).Str("email", user.Email).Msg("Failed to store OTP in Redis")
	}

	// Send OTP email
	if isDevEnv(s.config.AppEnv) {
		log.Info().Str("action", "register").Str("email", user.Email).Str("otp", otp).Msg("🔑 [DEV MODE] Registration OTP Code")
	}
	if err := s.emailSender.SendOTPEmail(user.Email, otp); err != nil {
		log.Error().Err(err).Str("email", user.Email).Msg("Failed to send OTP email during registration")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to send verification email", err)
	}
	_ = s.cacheStore.SetOTPCooldown(ctx, user.Email, s.config.OTPCooldown)

	log.Info().Str("user_id", user.ID).Str("email", user.Email).Msg("User registered successfully")
	return user.ToResponse(), nil
}

func (s *authService) VerifyOTP(ctx context.Context, req domain.VerifyOTPRequest) error {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.OTP = strings.TrimSpace(req.OTP)

	if req.Email == "" || req.OTP == "" {
		return domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrUserNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to retrieve user", err)
	}

	encryptedOTP, err := s.cacheStore.GetOTP(ctx, req.Email)
	if err != nil || encryptedOTP == "" {
		return domain.ErrOTPExpired
	}

	decryptedOTP, err := security.DecryptAES(encryptedOTP, s.config.OTPEncryptionKey)
	if err != nil || decryptedOTP != req.OTP {
		return domain.ErrOTPInvalid
	}

	_ = s.cacheStore.DeleteOTP(ctx, req.Email)

	user.EmailVerified = true
	user.UpdatedAt = time.Now().UTC()

	if err := s.userRepo.Update(ctx, user); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to update user verification status", err)
	}

	log.Info().Str("user_id", user.ID).Str("email", user.Email).Msg("User email verified successfully")
	return nil
}

func (s *authService) ResendOTP(ctx context.Context, req domain.ResendOTPRequest) error {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" {
		return domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrUserNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to retrieve user", err)
	}

	cooldown, err := s.cacheStore.GetOTPCooldown(ctx, user.Email)
	if err == nil && cooldown > 0 {
		nextAllowedTime := time.Now().UTC().Add(cooldown).Format("15:04:05 UTC")
		return utils.NewAppError(http.StatusTooManyRequests, fmt.Sprintf("OTP request limit reached (1 request per 3 minutes). Please try again at %s", nextAllowedTime))
	}

	otp, err := generateOTP()
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to generate otp", err)
	}

	encryptedOTP, err := security.EncryptAES(otp, s.config.OTPEncryptionKey)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to encrypt otp", err)
	}

	if err := s.cacheStore.SetOTP(ctx, user.Email, encryptedOTP, s.config.OTPExpiration); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to save OTP in Redis", err)
	}

	if isDevEnv(s.config.AppEnv) {
		log.Info().Str("action", "resend_otp").Str("email", user.Email).Str("otp", otp).Msg("🔑 [DEV MODE] Resend OTP Code")
	}
	if err := s.emailSender.SendOTPEmail(user.Email, otp); err != nil {
		log.Error().Err(err).Str("email", user.Email).Msg("Failed to send OTP email during resend")
		return utils.NewAppError(http.StatusInternalServerError, "failed to send verification email", err)
	}
	_ = s.cacheStore.SetOTPCooldown(ctx, user.Email, s.config.OTPCooldown)

	log.Info().Str("user_id", user.ID).Str("email", user.Email).Msg("OTP resent successfully")
	return nil
}

func (s *authService) ForgotPassword(ctx context.Context, req domain.ForgotPasswordRequest) error {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" {
		return domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrUserNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to retrieve user", err)
	}

	cooldown, err := s.cacheStore.GetOTPCooldown(ctx, user.Email)
	if err == nil && cooldown > 0 {
		nextAllowedTime := time.Now().UTC().Add(cooldown).Format("15:04:05 UTC")
		return utils.NewAppError(http.StatusTooManyRequests, fmt.Sprintf("OTP request limit reached (1 request per 3 minutes). Please try again at %s", nextAllowedTime))
	}

	otp, err := generateOTP()
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to generate otp", err)
	}

	encryptedOTP, err := security.EncryptAES(otp, s.config.OTPEncryptionKey)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to encrypt otp", err)
	}

	if err := s.cacheStore.SetOTP(ctx, user.Email, encryptedOTP, s.config.OTPExpiration); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to save OTP in Redis", err)
	}

	if isDevEnv(s.config.AppEnv) {
		log.Info().Str("action", "forgot_password").Str("email", user.Email).Str("otp", otp).Msg("🔑 [DEV MODE] Forgot Password OTP Code")
	}
	if err := s.emailSender.SendOTPEmail(user.Email, otp); err != nil {
		log.Error().Err(err).Str("email", user.Email).Msg("Failed to send OTP email for password reset")
		return utils.NewAppError(http.StatusInternalServerError, "failed to send password reset email", err)
	}
	_ = s.cacheStore.SetOTPCooldown(ctx, user.Email, s.config.OTPCooldown)

	log.Info().Str("user_id", user.ID).Str("email", user.Email).Msg("Password reset OTP sent successfully")
	return nil
}

func (s *authService) ResetPassword(ctx context.Context, req domain.ResetPasswordRequest) error {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.OTP = strings.TrimSpace(req.OTP)
	req.NewPassword = strings.TrimSpace(req.NewPassword)

	if req.Email == "" || req.OTP == "" || req.NewPassword == "" {
		return domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrUserNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to retrieve user", err)
	}

	encryptedOTP, err := s.cacheStore.GetOTP(ctx, req.Email)
	if err != nil || encryptedOTP == "" {
		return domain.ErrOTPExpired
	}

	decryptedOTP, err := security.DecryptAES(encryptedOTP, s.config.OTPEncryptionKey)
	if err != nil || decryptedOTP != req.OTP {
		return domain.ErrOTPInvalid
	}

	_ = s.cacheStore.DeleteOTP(ctx, req.Email)

	hashedPassword, err := security.HashPassword(req.NewPassword)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to hash new password", err)
	}

	user.Password = hashedPassword
	user.UpdatedAt = time.Now().UTC()

	if err := s.userRepo.Update(ctx, user); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to update user password", err)
	}

	_ = s.cacheStore.ResetFailedLoginAttempts(ctx, user.Email)

	log.Info().Str("user_id", user.ID).Str("email", user.Email).Msg("User password reset successfully")
	return nil
}

func (s *authService) Login(ctx context.Context, req domain.LoginRequest) (*domain.LoginResponse, error) {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	user, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to query user for login", err)
	}

	if user.Status == domain.UserStatusBanned {
		now := time.Now().UTC()
		if user.BannedUntil != nil && now.After(*user.BannedUntil) {
			user.Status = domain.UserStatusActive
			user.BannedUntil = nil
			user.BanReason = ""
			user.UpdatedAt = now
			_ = s.userRepo.Update(ctx, user)
		} else {
			reason := strings.TrimSpace(user.BanReason)
			if user.BannedUntil != nil {
				untilStr := user.BannedUntil.UTC().Format("2006-01-02 15:04 UTC")
				msg := fmt.Sprintf("Your account is temporarily banned until %s", untilStr)
				if reason != "" {
					msg += fmt.Sprintf(". Reason: %s", reason)
				}
				return nil, utils.NewAppError(http.StatusForbidden, msg, domain.ErrAccountLocked)
			}
			msg := "Your account has been permanently banned"
			if reason != "" {
				msg += fmt.Sprintf(". Reason: %s", reason)
			}
			return nil, utils.NewAppError(http.StatusForbidden, msg, domain.ErrAccountLocked)
		}
	}

	// Check Redis lockout
	unlockAt, err := s.cacheStore.GetLoginLockout(ctx, req.Email)
	if err == nil && unlockAt != nil {
		unlockTime := unlockAt.UTC().Format("15:04:05 UTC")
		return nil, utils.NewAppError(http.StatusForbidden, fmt.Sprintf("Your account is temporarily locked due to 3 failed password attempts. You can try logging in again at %s", unlockTime), domain.ErrAccountLocked)
	}

	// Verify hashed password match (with fallback to plain text for legacy backward compatibility)
	isPasswordMatch := false
	if strings.TrimSpace(user.Password) != "" {
		if err := security.CheckPassword(req.Password, user.Password); err == nil {
			isPasswordMatch = true
		} else if req.Password == user.Password {
			// Legacy plain-text password match -> automatically upgrade to bcrypt hash
			isPasswordMatch = true
			if newHashed, hashErr := security.HashPassword(req.Password); hashErr == nil {
				user.Password = newHashed
				user.UpdatedAt = time.Now().UTC()
				_ = s.userRepo.Update(ctx, user)
			}
		}
	}

	if !isPasswordMatch {
		attempts, _ := s.cacheStore.IncrementFailedLoginAttempts(ctx, req.Email, s.config.LoginLockoutDuration)

		if attempts >= s.config.MaxLoginAttempts {
			unlockAt := time.Now().UTC().Add(s.config.LoginLockoutDuration)
			_ = s.cacheStore.SetLoginLockout(ctx, req.Email, unlockAt, s.config.LoginLockoutDuration)
			_ = s.cacheStore.ResetFailedLoginAttempts(ctx, req.Email)

			unlockTime := unlockAt.UTC().Format("15:04:05 UTC")
			return nil, utils.NewAppError(http.StatusForbidden, fmt.Sprintf("Incorrect password 3 times. Your account is temporarily locked until %s", unlockTime), domain.ErrAccountLocked)
		}

		return nil, domain.ErrInvalidCredentials
	}

	// Password correct -> reset failed login counter in Redis
	_ = s.cacheStore.ResetFailedLoginAttempts(ctx, req.Email)

	// Update public key if provided by client on login
	if req.PublicKey != "" && req.PublicKey != user.PublicKey {
		user.PublicKey = req.PublicKey
		user.UpdatedAt = time.Now().UTC()
		_ = s.userRepo.Update(ctx, user)
	}

	// If email not verified, generate & send OTP via Redis if cooldown passed
	if !user.EmailVerified {
		cooldown, _ := s.cacheStore.GetOTPCooldown(ctx, req.Email)
		if cooldown <= 0 {
			n, err := rand.Int(rand.Reader, big.NewInt(900000))
			if err == nil {
				otp := fmt.Sprintf("%06d", n.Int64()+100000)
				encryptedOTP, err := security.EncryptAES(otp, s.config.OTPEncryptionKey)
				if err == nil {
					_ = s.cacheStore.SetOTP(ctx, req.Email, encryptedOTP, s.config.OTPExpiration)
					if isDevEnv(s.config.AppEnv) {
						log.Info().Str("action", "unverified_login").Str("email", req.Email).Str("otp", otp).Msg("🔑 [DEV MODE] Unverified Login OTP Code")
					}
					if err := s.emailSender.SendOTPEmail(req.Email, otp); err != nil {
						log.Error().Err(err).Str("email", req.Email).Msg("Failed to send OTP email during unverified login")
						return nil, utils.NewAppError(http.StatusInternalServerError, "failed to send verification email", err)
					}
					_ = s.cacheStore.SetOTPCooldown(ctx, req.Email, s.config.OTPCooldown)
				}
			}
		}
		return nil, domain.ErrEmailNotVerified
	}

	// Generate unique Session Token ID for both Access & Refresh tokens
	sessionTokenUUID, err := uuid.NewV7()
	if err != nil {
		sessionTokenUUID = uuid.Must(uuid.NewRandom())
	}
	sessionTokenID := sessionTokenUUID.String()

	// Generate PASETO Access Token
	accessToken, _, err := s.tokenMaker.CreateTokenWithID(sessionTokenID, user.ID, s.config.TokenDuration)
	if err != nil {
		log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to generate PASETO access token")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate access token", err)
	}

	// Generate PASETO Refresh Token (48h expiration)
	refreshToken, refreshPayload, err := s.tokenMaker.CreateTokenWithID(sessionTokenID, user.ID, s.config.RefreshTokenDuration)
	if err != nil {
		log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to generate PASETO refresh token")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate refresh token", err)
	}

	// Store refresh token session in Redis
	if err := s.cacheStore.SetRefreshToken(ctx, sessionTokenID, user.ID, s.config.RefreshTokenDuration); err != nil {
		log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to store refresh token in Redis")
	}

	// Persist User Session in database and enforce max 3 sessions (linked with sessionTokenID)
	if s.sessionRepo != nil {
		deviceName := strings.TrimSpace(req.DeviceName)
		if deviceName == "" {
			deviceName = "Desktop Client"
		}
		userSession := &domain.UserSession{
			UserID:       user.ID,
			TokenID:      sessionTokenID,
			DeviceName:   deviceName,
			IPAddress:    req.IPAddress,
			UserAgent:    req.UserAgent,
			CreatedAt:    time.Now().UTC(),
			LastActiveAt: time.Now().UTC(),
			ExpiresAt:    refreshPayload.ExpiredAt,
		}
		if err := s.sessionRepo.Create(ctx, userSession); err != nil {
			log.Error().Err(err).Str("user_id", user.ID).Msg("Failed to create user session in database")
		}

		// Enforce Max Sessions limit per user (FIFO - evict oldest beyond limit)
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
				log.Info().Str("user_id", user.ID).Str("evicted_session_id", ev.ID).Str("token_id", ev.TokenID).Int("limit", maxSessions).Msg("Evicted oldest session due to max sessions limit")
			}
		}
	}

	log.Info().Str("user_id", user.ID).Str("email", user.Email).Msg("User logged in successfully via PASETO")
	return &domain.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		User:         user.ToResponse(),
	}, nil
}

func (s *authService) RefreshToken(ctx context.Context, req domain.RefreshTokenRequest) (*domain.RefreshTokenResponse, error) {
	req.RefreshToken = strings.TrimSpace(req.RefreshToken)
	if req.RefreshToken == "" {
		return nil, domain.ErrInvalidInput
	}

	payload, err := s.tokenMaker.VerifyToken(req.RefreshToken)
	if err != nil {
		return nil, domain.ErrInvalidRefreshToken
	}

	cachedUserID, err := s.cacheStore.GetRefreshToken(ctx, payload.ID)
	if err != nil || cachedUserID == "" || cachedUserID != payload.UserID {
		// Fallback: Check persistent database session in case Redis was restarted or evicted
		if s.sessionRepo != nil {
			sess, sessErr := s.sessionRepo.FindByTokenID(ctx, payload.ID)
			if sessErr == nil && sess != nil && sess.UserID == payload.UserID && sess.ExpiresAt.After(time.Now().UTC()) {
				cachedUserID = sess.UserID
			}
		}
		if cachedUserID == "" || cachedUserID != payload.UserID {
			return nil, domain.ErrInvalidRefreshToken
		}
	}

	// Revoke old refresh token (Token Rotation)
	_ = s.cacheStore.DeleteRefreshToken(ctx, payload.ID)

	// Verify user exists
	user, err := s.userRepo.FindByID(ctx, payload.UserID)
	if err != nil {
		return nil, domain.ErrInvalidRefreshToken
	}

	// Generate new rotated session token ID
	newTokenUUID, err := uuid.NewV7()
	if err != nil {
		newTokenUUID = uuid.Must(uuid.NewRandom())
	}
	newTokenID := newTokenUUID.String()

	// Create new access token with fresh rotated token ID
	newAccessToken, _, err := s.tokenMaker.CreateTokenWithID(newTokenID, user.ID, s.config.TokenDuration)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate new access token", err)
	}

	// Create new rotated refresh token (48h expiration) with fresh token ID
	newRefreshToken, _, err := s.tokenMaker.CreateTokenWithID(newTokenID, user.ID, s.config.RefreshTokenDuration)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate new refresh token", err)
	}

	// Store new refresh token in Redis
	if err := s.cacheStore.SetRefreshToken(ctx, newTokenID, user.ID, s.config.RefreshTokenDuration); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to save refresh token in Redis", err)
	}

	// Update session token_id and last active time in database
	if s.sessionRepo != nil {
		_ = s.sessionRepo.UpdateTokenID(ctx, payload.ID, newTokenID)
	}

	log.Info().Str("user_id", user.ID).Msg("Token refreshed successfully")
	return &domain.RefreshTokenResponse{
		AccessToken:  newAccessToken,
		RefreshToken: newRefreshToken,
	}, nil
}

func (s *authService) UpdateProfile(ctx context.Context, userID, name, timezone, language, theme string) (*domain.UserResponse, error) {
	name = strings.TrimSpace(name)
	timezone = strings.TrimSpace(timezone)
	language = strings.TrimSpace(strings.ToLower(language))
	theme = strings.TrimSpace(strings.ToLower(theme))
	if name == "" && timezone == "" && language == "" && theme == "" {
		return nil, domain.ErrInvalidInput
	}

	if timezone != "" {
		if _, err := time.LoadLocation(timezone); err != nil {
			return nil, utils.NewAppError(http.StatusBadRequest, "invalid timezone identifier", err)
		}
	}

	if language != "" {
		switch language {
		case "en", "id", "zh", "ja":
			// valid supported language
		default:
			return nil, utils.NewAppError(http.StatusBadRequest, "unsupported language identifier (allowed: en, id, zh, ja)", nil)
		}
	}

	if theme != "" {
		switch theme {
		case "system", "light", "dark":
			// valid supported theme
		default:
			return nil, utils.NewAppError(http.StatusBadRequest, "unsupported theme identifier (allowed: system, light, dark)", nil)
		}
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to find user", err)
	}

	if name != "" {
		user.Name = name
	}
	if timezone != "" {
		user.Timezone = timezone
	}
	if language != "" {
		user.Language = language
	}
	if theme != "" {
		user.Theme = theme
	}
	user.UpdatedAt = time.Now().UTC()

	if err := s.userRepo.Update(ctx, user); err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to update user profile")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update user profile", err)
	}

	log.Info().Str("user_id", userID).Str("name", user.Name).Str("timezone", user.Timezone).Str("language", user.Language).Str("theme", user.Theme).Msg("User profile updated successfully")
	return user.ToResponse(), nil
}

func (s *authService) Logout(ctx context.Context, tokenID string) error {
	if tokenID == "" {
		return nil
	}

	if s.sessionRepo != nil {
		if err := s.sessionRepo.DeleteByTokenID(ctx, tokenID); err != nil {
			log.Warn().Err(err).Str("token_id", tokenID).Msg("Failed to delete session on logout")
		}
	}

	if s.cacheStore != nil {
		_ = s.cacheStore.DeleteRefreshToken(ctx, tokenID)
	}

	log.Info().Str("token_id", tokenID).Msg("User logged out and session deleted")
	return nil
}

func (s *authService) ListSessions(ctx context.Context, userID, currentTokenID string) ([]*domain.UserSessionResponse, error) {
	if s.sessionRepo == nil {
		return []*domain.UserSessionResponse{}, nil
	}

	sessions, err := s.sessionRepo.ListByUserID(ctx, userID)
	if err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to list user sessions")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list user sessions", err)
	}

	var res []*domain.UserSessionResponse
	for _, sess := range sessions {
		res = append(res, &domain.UserSessionResponse{
			ID:           sess.ID,
			DeviceName:   sess.DeviceName,
			IPAddress:    sess.IPAddress,
			UserAgent:    sess.UserAgent,
			IsCurrent:    sess.TokenID == currentTokenID,
			CreatedAt:    sess.CreatedAt.Format(time.RFC3339),
			LastActiveAt: sess.LastActiveAt.Format(time.RFC3339),
		})
	}

	return res, nil
}

func (s *authService) RevokeSession(ctx context.Context, userID, sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return domain.ErrInvalidInput
	}

	if s.sessionRepo == nil {
		return nil
	}

	deleted, err := s.sessionRepo.DeleteByID(ctx, sessionID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrNotFound
		}
		log.Error().Err(err).Str("session_id", sessionID).Msg("Failed to delete session from database")
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete session", err)
	}

	if deleted != nil && deleted.TokenID != "" {
		_ = s.cacheStore.DeleteRefreshToken(ctx, deleted.TokenID)
	}

	log.Info().Str("user_id", userID).Str("session_id", sessionID).Msg("Session revoked successfully")
	return nil
}

func (s *authService) RevokeAllOtherSessions(ctx context.Context, userID, currentTokenID string) error {
	if s.sessionRepo == nil {
		return nil
	}

	deletedList, err := s.sessionRepo.DeleteAllExcept(ctx, userID, currentTokenID)
	if err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to delete all other sessions")
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete all other sessions", err)
	}

	for _, ssn := range deletedList {
		if ssn.TokenID != "" {
			_ = s.cacheStore.DeleteRefreshToken(ctx, ssn.TokenID)
		}
	}

	log.Info().Str("user_id", userID).Int("revoked_count", len(deletedList)).Msg("All other sessions revoked successfully")
	return nil
}

func (s *authService) RequestChangeEmail(ctx context.Context, userID, newEmail string) error {
	newEmail = strings.TrimSpace(strings.ToLower(newEmail))
	if newEmail == "" || !strings.Contains(newEmail, "@") {
		return domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrUserNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to find user", err)
	}

	if strings.EqualFold(user.Email, newEmail) {
		return utils.NewAppError(http.StatusBadRequest, "new email must be different from current email", nil)
	}

	existing, err := s.userRepo.FindByEmail(ctx, newEmail)
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return utils.NewAppError(http.StatusInternalServerError, "failed to check existing email", err)
	}
	if existing != nil && existing.ID != userID && existing.Status == domain.UserStatusActive {
		return domain.ErrUserAlreadyExists
	}

	cooldown, err := s.cacheStore.GetOTPCooldown(ctx, "change_email:"+newEmail)
	if err == nil && cooldown > 0 {
		return domain.ErrOTPTooFrequent
	}

	otp, err := generateOTP()
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to generate OTP", err)
	}

	encryptedOTP, err := security.EncryptAES(otp, s.config.OTPEncryptionKey)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to encrypt OTP", err)
	}

	cacheKey := fmt.Sprintf("change_email:%s:%s", userID, newEmail)
	if err := s.cacheStore.SetOTP(ctx, cacheKey, encryptedOTP, s.config.OTPExpiration); err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to store change email OTP in cache")
		return utils.NewAppError(http.StatusInternalServerError, "failed to store OTP", err)
	}

	_ = s.cacheStore.SetOTPCooldown(ctx, "change_email:"+newEmail, s.config.OTPCooldown)

	if isDevEnv(s.config.AppEnv) {
		log.Info().Str("action", "change_email").Str("email", newEmail).Str("otp", otp).Msg("🔑 [DEV MODE] Change Email OTP Code")
	}

	if err := s.emailSender.SendOTPEmail(newEmail, otp); err != nil {
		log.Error().Err(err).Str("email", newEmail).Msg("Failed to send change email OTP")
		return utils.NewAppError(http.StatusInternalServerError, "failed to send verification email", err)
	}

	log.Info().Str("user_id", userID).Str("new_email", newEmail).Msg("Change email OTP sent successfully")
	return nil
}

func (s *authService) VerifyChangeEmail(ctx context.Context, userID, newEmail, otp string) (*domain.UserResponse, error) {
	newEmail = strings.TrimSpace(strings.ToLower(newEmail))
	otp = strings.TrimSpace(otp)
	if newEmail == "" || otp == "" {
		return nil, domain.ErrInvalidInput
	}

	cacheKey := fmt.Sprintf("change_email:%s:%s", userID, newEmail)
	cachedEncryptedOTP, err := s.cacheStore.GetOTP(ctx, cacheKey)
	if err != nil || cachedEncryptedOTP == "" {
		return nil, domain.ErrOTPExpired
	}

	decryptedOTP, err := security.DecryptAES(cachedEncryptedOTP, s.config.OTPEncryptionKey)
	if err != nil || decryptedOTP != otp {
		return nil, domain.ErrOTPInvalid
	}

	_ = s.cacheStore.DeleteOTP(ctx, cacheKey)

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to find user", err)
	}

	user.Email = newEmail
	user.EmailVerified = true
	user.UpdatedAt = time.Now().UTC()

	if err := s.userRepo.Update(ctx, user); err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to update user email")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update user email", err)
	}

	log.Info().Str("user_id", userID).Str("email", newEmail).Msg("User email changed successfully")
	return user.ToResponse(), nil
}

func (s *authService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	if oldPassword == "" || newPassword == "" {
		return domain.ErrInvalidInput
	}
	if len(newPassword) < 8 {
		return utils.NewAppError(http.StatusBadRequest, "password must be at least 8 characters", nil)
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrUserNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to find user", err)
	}

	if err := security.CheckPassword(oldPassword, user.Password); err != nil {
		return domain.ErrInvalidCredentials
	}

	hashedPassword, err := security.HashPassword(newPassword)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to hash password", err)
	}

	user.Password = hashedPassword
	user.UpdatedAt = time.Now().UTC()

	if err := s.userRepo.Update(ctx, user); err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to update user password")
		return utils.NewAppError(http.StatusInternalServerError, "failed to update password", err)
	}

	log.Info().Str("user_id", userID).Msg("User password changed successfully")
	return nil
}

func (s *authService) DowngradeToFree(ctx context.Context, userID string) (*domain.UserResponse, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to find user", err)
	}

	user.Plan = domain.SubscriptionPlanFree
	user.CurrentPeriodStart = nil
	user.SubscriptionEndAt = nil
	user.UpdatedAt = time.Now().UTC()

	if err := s.userRepo.Update(ctx, user); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to downgrade user to free", err)
	}

	log.Info().Str("user_id", userID).Msg("User downgraded to free plan")
	return user.ToResponse(), nil
}
