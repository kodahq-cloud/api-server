package interceptor

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

var rateLimitedMethods = map[string]bool{
	"/platform.v1.AuthService/Login":          true,
	"/platform.v1.AuthService/Register":       true,
	"/platform.v1.AuthService/VerifyOTP":      true,
	"/platform.v1.AuthService/ResendOTP":      true,
	"/platform.v1.AuthService/ForgotPassword": true,
	"/platform.v1.AuthService/ResetPassword":  true,
	"/platform.v1.AuthService/RefreshToken":   true,
	"/platform.v1.AuthService/OAuthLogin":     true,
}

type grpcRateBucket struct {
	count   int
	resetAt time.Time
}

// RateLimitInterceptor enforces per-IP fixed-window rate limiting on sensitive gRPC auth RPCs.
type RateLimitInterceptor struct {
	maxRequests int
	window      time.Duration
	mu          sync.Mutex
	buckets     map[string]*grpcRateBucket
	lastCleanup time.Time
}

// NewRateLimitInterceptor creates a new RateLimitInterceptor.
func NewRateLimitInterceptor(maxRequests int, window time.Duration) *RateLimitInterceptor {
	return &RateLimitInterceptor{
		maxRequests: maxRequests,
		window:      window,
		buckets:     make(map[string]*grpcRateBucket),
		lastCleanup: time.Now(),
	}
}

// Unary returns a server interceptor for unary gRPC calls.
func (i *RateLimitInterceptor) Unary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		if i.maxRequests <= 0 || i.window <= 0 || !rateLimitedMethods[info.FullMethod] {
			return handler(ctx, req)
		}

		clientIP := ExtractGRPCPeerIP(ctx)
		key := clientIP + ":" + info.FullMethod
		now := time.Now()

		i.mu.Lock()
		if now.Sub(i.lastCleanup) > i.window {
			for k, b := range i.buckets {
				if now.After(b.resetAt) {
					delete(i.buckets, k)
				}
			}
			i.lastCleanup = now
		}

		b, exists := i.buckets[key]
		if !exists || now.After(b.resetAt) {
			b = &grpcRateBucket{count: 0, resetAt: now.Add(i.window)}
			i.buckets[key] = b
		}
		b.count++
		allowed := b.count <= i.maxRequests
		i.mu.Unlock()

		if !allowed {
			return nil, status.Errorf(codes.ResourceExhausted, "too many requests, please try again later")
		}

		return handler(ctx, req)
	}
}

// ExtractGRPCPeerIP resolves the client IP from the gRPC peer and trusted reverse-proxy headers.
func ExtractGRPCPeerIP(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok || p.Addr == nil {
		return "unknown"
	}

	peerIP := p.Addr.String()
	if host, _, err := net.SplitHostPort(peerIP); err == nil && host != "" {
		peerIP = host
	}

	// Only trust forwarded headers when the direct TCP peer is a local/private reverse proxy.
	parsedPeer := net.ParseIP(peerIP)
	if parsedPeer != nil && (parsedPeer.IsLoopback() || parsedPeer.IsPrivate()) {
		if md, mdOK := metadata.FromIncomingContext(ctx); mdOK {
			if vals := md.Get("x-forwarded-for"); len(vals) > 0 {
				parts := strings.Split(vals[0], ",")
				for idx := len(parts) - 1; idx >= 0; idx-- {
					candidate := strings.TrimSpace(parts[idx])
					if ip := net.ParseIP(candidate); ip != nil && !ip.IsLoopback() && !ip.IsPrivate() {
						return candidate
					}
				}
			}
			if vals := md.Get("x-real-ip"); len(vals) > 0 {
				candidate := strings.TrimSpace(vals[0])
				if ip := net.ParseIP(candidate); ip != nil {
					return candidate
				}
			}
		}
	}

	return peerIP
}
