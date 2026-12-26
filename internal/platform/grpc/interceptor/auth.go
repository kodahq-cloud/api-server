package interceptor

import (
	"context"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var publicMethods = map[string]bool{
	"/platform.v1.AuthService/Login":                 true,
	"/platform.v1.AuthService/Register":              true,
	"/platform.v1.AuthService/VerifyOTP":             true,
	"/platform.v1.AuthService/ResendOTP":             true,
	"/platform.v1.AuthService/ForgotPassword":        true,
	"/platform.v1.AuthService/ResetPassword":         true,
	"/platform.v1.AuthService/RefreshToken":          true,
	"/platform.v1.AuthService/GetOAuthConfig":        true,
	"/platform.v1.AuthService/OAuthLogin":            true,
	"/platform.v1.InvoiceService/GetPlans":           true,
	"/platform.v1.InvoiceService/GetPaymentMethods":  true,
	"/platform.v1.ReleaseService/CheckUpdate":            true,
	"/platform.v1.ReleaseService/GetLatestRelease":       true,
	"/platform.v1.ReleaseService/TrackReleaseDownload":   true,
	"/platform.v1.ReleaseService/RecordDesktopHeartbeat": true,
}

// AuthInterceptor handles token verification for gRPC calls
type AuthInterceptor struct {
	tokenMaker ports.TokenMaker
	validators []ports.SessionValidator
}

// NewAuthInterceptor creates a new AuthInterceptor instance
func NewAuthInterceptor(tokenMaker ports.TokenMaker, validators ...ports.SessionValidator) *AuthInterceptor {
	return &AuthInterceptor{
		tokenMaker: tokenMaker,
		validators: validators,
	}
}

func extractProduct(ctx context.Context) context.Context {
	product := domain.ProductAPI
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get(domain.ProductMetadataKey); len(vals) > 0 {
			product = domain.NormalizeProduct(vals[0])
		}
	}
	return domain.WithProduct(ctx, product)
}

// Unary returns a server interceptor for unary gRPC calls
func (i *AuthInterceptor) Unary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		ctx = extractProduct(ctx)
		if publicMethods[info.FullMethod] {
			return handler(ctx, req)
		}

		newCtx, err := i.authorize(ctx)
		if err != nil {
			return nil, err
		}

		return handler(newCtx, req)
	}
}

// Stream returns a server interceptor for streaming gRPC calls
func (i *AuthInterceptor) Stream() grpc.StreamServerInterceptor {
	return func(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx := extractProduct(ss.Context())
		if publicMethods[info.FullMethod] {
			wrapped := &wrappedStream{ServerStream: ss, ctx: ctx}
			return handler(srv, wrapped)
		}

		newCtx, err := i.authorize(ctx)
		if err != nil {
			return err
		}

		wrapped := &wrappedStream{ServerStream: ss, ctx: newCtx}
		return handler(srv, wrapped)
	}
}

func (i *AuthInterceptor) authorize(ctx context.Context) (context.Context, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "metadata is not provided")
	}

	values := md["authorization"]
	if len(values) == 0 {
		return nil, status.Errorf(codes.Unauthenticated, "authorization token is not provided")
	}

	authHeader := values[0]
	fields := strings.Fields(authHeader)
	var accessToken string
	if len(fields) >= 2 && strings.EqualFold(fields[0], "bearer") {
		accessToken = fields[1]
	} else {
		accessToken = authHeader
	}

	payload, err := i.tokenMaker.VerifyToken(accessToken)
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "invalid or expired token: %v", err)
	}

	expectedProduct := domain.ProductFromContext(ctx)
	if payload.Role != "admin" && payload.EffectiveProduct() != expectedProduct {
		return nil, status.Errorf(codes.Unauthenticated, "invalid token product: expected %s", expectedProduct)
	}

	for _, validate := range i.validators {
		if validate != nil {
			if valErr := validate(ctx, payload); valErr != nil {
				return nil, status.Errorf(codes.Unauthenticated, "session has been revoked: %v", valErr)
			}
		}
	}

	return context.WithValue(ctx, domain.AuthorizationPayloadKey, payload), nil
}

type wrappedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (w *wrappedStream) Context() context.Context {
	return w.ctx
}
