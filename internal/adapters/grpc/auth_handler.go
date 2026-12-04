package grpc

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/ports"

	"github.com/go-playground/validator/v10"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"google.golang.org/grpc/codes"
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

func (h *AuthHandler) Login(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
	loginReq := domain.LoginRequest{
		Email:      req.GetEmail(),
		Password:   req.GetPassword(),
		PublicKey:  req.GetPublicKey(),
		DeviceName: req.GetDeviceName(),
	}

	if err := h.validate.StructCtx(ctx, &loginReq); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	res, err := h.authService.Login(ctx, loginReq)
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "%v", err)
	}

	return &pb.LoginResponse{
		User: &pb.User{
			Id:                  res.User.ID,
			Email:               res.User.Email,
			Name:                res.User.Name,
			PublicKey:           res.User.PublicKey,
			EncryptedPrivateKey: res.User.EncryptedPrivateKey,
			EmailVerified:       res.User.EmailVerified,
			Timezone:            res.User.Timezone,
			Language:            res.User.Language,
			Theme:               res.User.Theme,
			CreatedAt:           res.User.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		},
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
		User: &pb.User{
			Id:                  user.ID,
			Email:               user.Email,
			Name:                user.Name,
			PublicKey:           user.PublicKey,
			EncryptedPrivateKey: user.EncryptedPrivateKey,
			EmailVerified:       user.EmailVerified,
			Timezone:            user.Timezone,
			Language:            user.Language,
			Theme:               user.Theme,
			CreatedAt:           user.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		},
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
		Message: "Password reset OTP code has been sent to your email",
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
		User: &pb.User{
			Id:                  user.ID,
			Email:               user.Email,
			Name:                user.Name,
			PublicKey:           user.PublicKey,
			EncryptedPrivateKey: user.EncryptedPrivateKey,
			EmailVerified:       user.EmailVerified,
			Timezone:            user.Timezone,
			Language:            user.Language,
			Theme:               user.Theme,
			CreatedAt:           user.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		},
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
		User: &pb.User{
			Id:                  user.ID,
			Email:               user.Email,
			Name:                user.Name,
			PublicKey:           user.PublicKey,
			EncryptedPrivateKey: user.EncryptedPrivateKey,
			EmailVerified:       user.EmailVerified,
			Timezone:            user.Timezone,
			Language:            user.Language,
			Theme:               user.Theme,
			CreatedAt:           user.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		},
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
		User: &pb.User{
			Id:                  user.ID,
			Email:               user.Email,
			Name:                user.Name,
			PublicKey:           user.PublicKey,
			EncryptedPrivateKey: user.EncryptedPrivateKey,
			EmailVerified:       user.EmailVerified,
			Timezone:            user.Timezone,
			Language:            user.Language,
			Theme:               user.Theme,
			CreatedAt:           user.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		},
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
