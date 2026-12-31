package grpc

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/grpc/interceptor"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/go-playground/validator/v10"
	pb "github.com/kodahq-cloud/proto/gen/go/platform/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type AuthHandler struct {
	pb.UnimplementedAuthServiceServer
	authService ports.AuthService
	userService ports.UserService
	validate    *validator.Validate
}

func NewAuthHandler(authService ports.AuthService, userService ports.UserService, validate *validator.Validate) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		userService: userService,
		validate:    validate,
	}
}

func clientIPFromContext(ctx context.Context) string {
	ip := interceptor.ExtractGRPCPeerIP(ctx)
	if ip == "unknown" {
		return ""
	}
	return ip
}

func (h *AuthHandler) Login(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
	loginReq := domain.LoginRequest{
		Email:      req.GetEmail(),
		Password:   req.GetPassword(),
		PublicKey:  req.GetPublicKey(),
		DeviceName: req.GetDeviceName(),
		IPAddress:  clientIPFromContext(ctx),
	}

	if err := h.validate.StructCtx(ctx, &loginReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	res, err := h.authService.Login(ctx, loginReq)
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "%v", err)
	}

	return &pb.LoginResponse{
		User: domainUserToPBForContext(ctx, res.User),
		Tokens: &pb.AuthTokens{
			AccessToken:  res.AccessToken,
			RefreshToken: res.RefreshToken,
		},
	}, nil
}

func (h *AuthHandler) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	regReq := domain.RegisterRequest{
		Name:                req.GetName(),
		Email:               req.GetEmail(),
		Password:            req.GetPassword(),
		PublicKey:           req.GetPublicKey(),
		EncryptedPrivateKey: req.GetEncryptedPrivateKey(),
	}

	if err := h.validate.StructCtx(ctx, &regReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	user, err := h.authService.Register(ctx, regReq)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.RegisterResponse{
		User: domainUserToPBForContext(ctx, user),
	}, nil
}

func (h *AuthHandler) VerifyOTP(ctx context.Context, req *pb.VerifyOTPRequest) (*pb.VerifyOTPResponse, error) {
	otpReq := domain.VerifyOTPRequest{
		Email: req.GetEmail(),
		OTP:   req.GetOtp(),
	}

	if err := h.validate.StructCtx(ctx, &otpReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	if err := h.authService.VerifyOTP(ctx, otpReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.VerifyOTPResponse{
		Message: "Email successfully verified",
	}, nil
}

func (h *AuthHandler) ResendOTP(ctx context.Context, req *pb.ResendOTPRequest) (*pb.ResendOTPResponse, error) {
	resendReq := domain.ResendOTPRequest{
		Email: req.GetEmail(),
	}

	if err := h.validate.StructCtx(ctx, &resendReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	if err := h.authService.ResendOTP(ctx, resendReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.ResendOTPResponse{
		Message: "OTP code has been successfully resent to your email",
	}, nil
}

func (h *AuthHandler) ForgotPassword(ctx context.Context, req *pb.ForgotPasswordRequest) (*pb.ForgotPasswordResponse, error) {
	fpReq := domain.ForgotPasswordRequest{
		Email: req.GetEmail(),
	}

	if err := h.validate.StructCtx(ctx, &fpReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	if err := h.authService.ForgotPassword(ctx, fpReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.ForgotPasswordResponse{
		Message: "If an account with that email exists, a password reset OTP code has been sent.",
	}, nil
}

func (h *AuthHandler) ResetPassword(ctx context.Context, req *pb.ResetPasswordRequest) (*pb.ResetPasswordResponse, error) {
	rpReq := domain.ResetPasswordRequest{
		Email:               req.GetEmail(),
		OTP:                 req.GetOtp(),
		NewPassword:         req.GetNewPassword(),
		EncryptedPrivateKey: req.GetEncryptedPrivateKey(),
		PublicKey:           req.GetPublicKey(),
	}

	if err := h.validate.StructCtx(ctx, &rpReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	if err := h.authService.ResetPassword(ctx, rpReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.ResetPasswordResponse{
		Message: "Your password has been successfully reset. Please login with your new password.",
	}, nil
}

func (h *AuthHandler) RefreshToken(ctx context.Context, req *pb.RefreshTokenRequest) (*pb.RefreshTokenResponse, error) {
	rfReq := domain.RefreshTokenRequest{
		RefreshToken: req.GetRefreshToken(),
	}

	if err := h.validate.StructCtx(ctx, &rfReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	res, err := h.authService.RefreshToken(ctx, rfReq)
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "%v", err)
	}

	return &pb.RefreshTokenResponse{
		Tokens: &pb.AuthTokens{
			AccessToken:  res.AccessToken,
			RefreshToken: res.RefreshToken,
		},
	}, nil
}

func (h *AuthHandler) Logout(ctx context.Context, req *pb.LogoutRequest) (*pb.LogoutResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if ok && payload != nil && payload.ID != "" {
		_ = h.authService.Logout(ctx, payload.ID)
	}
	return &pb.LogoutResponse{
		Message: "Logged out successfully",
	}, nil
}

func (h *AuthHandler) GetCurrentUser(ctx context.Context, req *pb.GetCurrentUserRequest) (*pb.GetCurrentUserResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	user, err := h.userService.GetUserByID(ctx, payload.UserID)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "%v", err)
	}

	return &pb.GetCurrentUserResponse{
		User: domainUserToPBForContext(ctx, user),
	}, nil
}

func (h *AuthHandler) UpdateProfile(ctx context.Context, req *pb.UpdateProfileRequest) (*pb.UpdateProfileResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	user, err := h.authService.UpdateProfile(ctx, payload.UserID, req.GetName(), req.GetTimezone(), req.GetLanguage(), req.GetTheme())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.UpdateProfileResponse{
		User: domainUserToPBForContext(ctx, user),
	}, nil
}

func (h *AuthHandler) RequestChangeEmail(ctx context.Context, req *pb.RequestChangeEmailRequest) (*pb.RequestChangeEmailResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	if err := h.authService.RequestChangeEmail(ctx, payload.UserID, req.GetNewEmail()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.RequestChangeEmailResponse{
		Message: "Verification code has been sent to your new email address.",
	}, nil
}

func (h *AuthHandler) VerifyChangeEmail(ctx context.Context, req *pb.VerifyChangeEmailRequest) (*pb.VerifyChangeEmailResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	user, err := h.authService.VerifyChangeEmail(ctx, payload.UserID, req.GetNewEmail(), req.GetOtp())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.VerifyChangeEmailResponse{
		User:    domainUserToPBForContext(ctx, user),
		Message: "Email address updated successfully.",
	}, nil
}

func (h *AuthHandler) ChangePassword(ctx context.Context, req *pb.ChangePasswordRequest) (*pb.ChangePasswordResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	if err := h.authService.ChangePassword(ctx, payload.UserID, req.GetOldPassword(), req.GetNewPassword()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.ChangePasswordResponse{
		Message: "Password updated successfully.",
	}, nil
}

func (h *AuthHandler) ListSessions(ctx context.Context, req *pb.ListSessionsRequest) (*pb.ListSessionsResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	sessions, err := h.authService.ListSessions(ctx, payload.UserID, payload.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}

	var pbSessions []*pb.UserSession
	for _, sess := range sessions {
		pbSessions = append(pbSessions, &pb.UserSession{
			Id:           sess.ID,
			DeviceName:   sess.DeviceName,
			IpAddress:    sess.IPAddress,
			UserAgent:    sess.UserAgent,
			IsCurrent:    sess.IsCurrent,
			CreatedAt:    sess.CreatedAt,
			LastActiveAt: sess.LastActiveAt,
		})
	}

	return &pb.ListSessionsResponse{
		Sessions: pbSessions,
	}, nil
}

func (h *AuthHandler) RevokeSession(ctx context.Context, req *pb.RevokeSessionRequest) (*pb.RevokeSessionResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	if err := h.authService.RevokeSession(ctx, payload.UserID, req.GetSessionId()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	return &pb.RevokeSessionResponse{
		Message: "Session revoked successfully",
	}, nil
}

func (h *AuthHandler) RevokeAllOtherSessions(ctx context.Context, req *pb.RevokeAllOtherSessionsRequest) (*pb.RevokeAllOtherSessionsResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	if err := h.authService.RevokeAllOtherSessions(ctx, payload.UserID, payload.ID); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}

	return &pb.RevokeAllOtherSessionsResponse{
		Message: "All other sessions revoked successfully",
	}, nil
}

func (h *AuthHandler) DowngradeToFree(ctx context.Context, req *pb.DowngradeToFreeRequest) (*pb.DowngradeToFreeResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	user, err := h.authService.DowngradeToFree(ctx, payload.UserID)
	if err != nil {
		return nil, toStatusError(err)
	}

	return &pb.DowngradeToFreeResponse{
		User: domainUserToPBForContext(ctx, user),
	}, nil
}

func productFromContext(ctx context.Context) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get(domain.ProductMetadataKey); len(vals) > 0 {
			return domain.NormalizeProduct(vals[0])
		}
	}
	return domain.ProductFromContext(ctx)
}

func domainUserToPBForContext(ctx context.Context, user *domain.UserResponse) *pb.User {
	if user == nil {
		return nil
	}
	product := productFromContext(ctx)

	var curStart, subEnd, dbCurStart, dbSubEnd string
	plan := user.Plan
	curStartTime := user.CurrentPeriodStart
	subEndTime := user.SubscriptionEndAt

	switch product {
	case domain.ProductAPI:
		// Use api fields directly (already populated in user).
	case domain.ProductDB:
		plan = user.DBPlan
		curStartTime = user.DBCurrentPeriodStart
		subEndTime = user.DBSubscriptionEndAt
	default:
		if sub := user.Subscriptions[product]; sub != nil {
			plan = sub.Plan
			curStartTime = sub.CurrentPeriodStart
			subEndTime = sub.SubscriptionEndAt
		} else {
			plan = domain.SubscriptionPlanFree
			curStartTime = nil
			subEndTime = nil
		}
	}

	if curStartTime != nil {
		curStart = curStartTime.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if subEndTime != nil {
		subEnd = subEndTime.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if user.DBCurrentPeriodStart != nil {
		dbCurStart = user.DBCurrentPeriodStart.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if user.DBSubscriptionEndAt != nil {
		dbSubEnd = user.DBSubscriptionEndAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	if plan == "" {
		plan = domain.SubscriptionPlanFree
	}
	dbPlan := user.DBPlan
	if dbPlan == "" {
		dbPlan = domain.SubscriptionPlanFree
	}
	return &pb.User{
		Id:                   user.ID,
		Email:                user.Email,
		Name:                 user.Name,
		PublicKey:            user.PublicKey,
		EncryptedPrivateKey:  user.EncryptedPrivateKey,
		EmailVerified:        user.EmailVerified,
		Timezone:             user.Timezone,
		Language:             user.Language,
		Theme:                user.Theme,
		Plan:                 plan,
		CurrentPeriodStart:   curStart,
		SubscriptionEndAt:    subEnd,
		DbPlan:               dbPlan,
		DbCurrentPeriodStart: dbCurStart,
		DbSubscriptionEndAt:  dbSubEnd,
		HasPassword:          user.HasPassword,
		CreatedAt:            user.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *AuthHandler) SetupEncryptionKeys(ctx context.Context, req *pb.SetupEncryptionKeysRequest) (*pb.SetupEncryptionKeysResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	user, err := h.authService.SetupEncryptionKeys(ctx, payload.UserID, req.GetPublicKey(), req.GetEncryptedPrivateKey())
	if err != nil {
		return nil, toStatusError(err)
	}
	return &pb.SetupEncryptionKeysResponse{User: domainUserToPBForContext(ctx, user)}, nil
}

func (h *AuthHandler) VerifyPassword(ctx context.Context, req *pb.VerifyPasswordRequest) (*pb.VerifyPasswordResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	valid, err := h.authService.VerifyPassword(ctx, payload.UserID, req.GetPassword())
	if err != nil {
		return nil, toStatusError(err)
	}
	return &pb.VerifyPasswordResponse{Valid: valid}, nil
}

func (h *AuthHandler) SetPassword(ctx context.Context, req *pb.SetPasswordRequest) (*pb.SetPasswordResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	if err := h.authService.SetPassword(ctx, payload.UserID, req.GetNewPassword()); err != nil {
		return nil, toStatusError(err)
	}
	return &pb.SetPasswordResponse{Message: "Password set successfully"}, nil
}

func (h *AuthHandler) GetOAuthConfig(ctx context.Context, req *pb.GetOAuthConfigRequest) (*pb.GetOAuthConfigResponse, error) {
	cfg, err := h.authService.GetOAuthConfig(ctx, req.GetProvider())
	if err != nil {
		return nil, toStatusError(err)
	}
	return &pb.GetOAuthConfigResponse{
		Provider: cfg.Provider,
		ClientId: cfg.ClientID,
		AuthUrl:  cfg.AuthURL,
		Scopes:   cfg.Scopes,
	}, nil
}

func (h *AuthHandler) OAuthLogin(ctx context.Context, req *pb.OAuthLoginRequest) (*pb.OAuthLoginResponse, error) {
	res, err := h.authService.OAuthLogin(ctx, domain.OAuthLoginRequest{
		Provider:     req.GetProvider(),
		Code:         req.GetCode(),
		CodeVerifier: req.GetCodeVerifier(),
		RedirectURI:  req.GetRedirectUri(),
		DeviceName:   req.GetDeviceName(),
		IDToken:      req.GetIdToken(),
		IPAddress:    clientIPFromContext(ctx),
	})
	if err != nil {
		return nil, toStatusError(err)
	}
	return &pb.OAuthLoginResponse{
		User: domainUserToPBForContext(ctx, res.User),
		Tokens: &pb.AuthTokens{
			AccessToken:  res.AccessToken,
			RefreshToken: res.RefreshToken,
		},
		IsNewUser: res.IsNewUser,
	}, nil
}

func (h *AuthHandler) ListLinkedIdentities(ctx context.Context, req *pb.ListLinkedIdentitiesRequest) (*pb.ListLinkedIdentitiesResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	list, hasPassword, err := h.authService.ListLinkedIdentities(ctx, payload.UserID)
	if err != nil {
		return nil, toStatusError(err)
	}
	out := make([]*pb.OAuthIdentity, 0, len(list))
	for _, id := range list {
		out = append(out, &pb.OAuthIdentity{
			Provider:         id.Provider,
			ProviderEmail:    id.ProviderEmail,
			ProviderUsername: id.ProviderUsername,
			CreatedAt:        id.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return &pb.ListLinkedIdentitiesResponse{
		Identities:  out,
		HasPassword: hasPassword,
	}, nil
}

func (h *AuthHandler) LinkOAuthIdentity(ctx context.Context, req *pb.LinkOAuthIdentityRequest) (*pb.LinkOAuthIdentityResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	id, err := h.authService.LinkOAuthIdentity(ctx, payload.UserID, domain.OAuthLoginRequest{
		Provider:     req.GetProvider(),
		Code:         req.GetCode(),
		CodeVerifier: req.GetCodeVerifier(),
		RedirectURI:  req.GetRedirectUri(),
	})
	if err != nil {
		return nil, toStatusError(err)
	}
	return &pb.LinkOAuthIdentityResponse{
		Identity: &pb.OAuthIdentity{
			Provider:         id.Provider,
			ProviderEmail:    id.ProviderEmail,
			ProviderUsername: id.ProviderUsername,
			CreatedAt:        id.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		},
	}, nil
}

func (h *AuthHandler) UnlinkOAuthIdentity(ctx context.Context, req *pb.UnlinkOAuthIdentityRequest) (*pb.UnlinkOAuthIdentityResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	if err := h.authService.UnlinkOAuthIdentity(ctx, payload.UserID, req.GetProvider()); err != nil {
		return nil, toStatusError(err)
	}
	return &pb.UnlinkOAuthIdentityResponse{Message: "Provider unlinked successfully"}, nil
}

func deviceApprovalToPB(r *domain.DeviceApprovalRequest) *pb.DeviceApprovalRequestInfo {
	if r == nil {
		return nil
	}
	return &pb.DeviceApprovalRequestInfo{
		Id:               r.ID,
		DeviceName:       r.DeviceName,
		TempPublicKey:    r.TempPublicKey,
		VerificationCode: r.VerificationCode,
		Status:           r.Status,
		EncryptedPayload: r.EncryptedPayload,
		CreatedAt:        r.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		ExpiresAt:        r.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *AuthHandler) CreateDeviceApproval(ctx context.Context, req *pb.CreateDeviceApprovalRequest) (*pb.CreateDeviceApprovalResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	res, err := h.authService.CreateDeviceApproval(ctx, payload.UserID, req.GetTempPublicKey(), req.GetDeviceName())
	if err != nil {
		return nil, toStatusError(err)
	}
	return &pb.CreateDeviceApprovalResponse{Request: deviceApprovalToPB(res)}, nil
}

func (h *AuthHandler) ListPendingDeviceApprovals(ctx context.Context, req *pb.ListPendingDeviceApprovalsRequest) (*pb.ListPendingDeviceApprovalsResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	list, err := h.authService.ListPendingDeviceApprovals(ctx, payload.UserID)
	if err != nil {
		return nil, toStatusError(err)
	}
	out := make([]*pb.DeviceApprovalRequestInfo, 0, len(list))
	for _, r := range list {
		out = append(out, deviceApprovalToPB(r))
	}
	return &pb.ListPendingDeviceApprovalsResponse{Requests: out}, nil
}

func (h *AuthHandler) ApproveDevice(ctx context.Context, req *pb.ApproveDeviceRequest) (*pb.ApproveDeviceResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	if err := h.authService.ApproveDevice(ctx, payload.UserID, req.GetRequestId(), req.GetEncryptedPayload()); err != nil {
		return nil, toStatusError(err)
	}
	return &pb.ApproveDeviceResponse{Message: "Device approved"}, nil
}

func (h *AuthHandler) RejectDeviceApproval(ctx context.Context, req *pb.RejectDeviceApprovalRequest) (*pb.RejectDeviceApprovalResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	if err := h.authService.RejectDeviceApproval(ctx, payload.UserID, req.GetRequestId()); err != nil {
		return nil, toStatusError(err)
	}
	return &pb.RejectDeviceApprovalResponse{Message: "Device approval rejected"}, nil
}

func (h *AuthHandler) GetDeviceApprovalStatus(ctx context.Context, req *pb.GetDeviceApprovalStatusRequest) (*pb.GetDeviceApprovalStatusResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	res, err := h.authService.GetDeviceApprovalStatus(ctx, payload.UserID, req.GetRequestId())
	if err != nil {
		return nil, toStatusError(err)
	}
	return &pb.GetDeviceApprovalStatusResponse{Request: deviceApprovalToPB(res)}, nil
}
