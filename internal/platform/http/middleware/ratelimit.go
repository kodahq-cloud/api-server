package middleware

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type rateBucket struct {
	count   int
	resetAt time.Time
}

// TrustedRealIP sets r.RemoteAddr from X-Forwarded-For or X-Real-IP ONLY when
// the direct TCP peer is a local or private reverse proxy, preventing clients from
// spoofing IP headers to bypass rate limiting.
func TrustedRealIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := extractTrustedClientIP(r); ip != "" {
			r.RemoteAddr = ip
		}
		next.ServeHTTP(w, r)
	})
}

func extractTrustedClientIP(r *http.Request) string {
	peerIP := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
		peerIP = host
	}

	parsedPeer := net.ParseIP(peerIP)
	if parsedPeer != nil && (parsedPeer.IsLoopback() || parsedPeer.IsPrivate()) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			for idx := len(parts) - 1; idx >= 0; idx-- {
				candidate := strings.TrimSpace(parts[idx])
				if ip := net.ParseIP(candidate); ip != nil && !ip.IsLoopback() && !ip.IsPrivate() {
					return candidate
				}
			}
		}
		if xrip := strings.TrimSpace(r.Header.Get("X-Real-IP")); xrip != "" {
			if ip := net.ParseIP(xrip); ip != nil {
				return xrip
			}
		}
	}

	return peerIP
}

// RateLimitByPath enforces a per-IP fixed-window rate limit on sensitive auth/login endpoints.
func RateLimitByPath(maxRequests int, window time.Duration, prefixes ...string) func(http.Handler) http.Handler {
	if maxRequests <= 0 || window <= 0 {
		return func(next http.Handler) http.Handler { return next }
	}

	var mu sync.Mutex
	buckets := make(map[string]*rateBucket)
	lastCleanup := time.Now()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path
			matched := len(prefixes) == 0
			for _, prefix := range prefixes {
				if strings.HasPrefix(path, prefix) {
					matched = true
					break
				}
			}
			if !matched {
				next.ServeHTTP(w, r)
				return
			}

			ip := extractTrustedClientIP(r)
			key := ip + ":" + path
			now := time.Now()

			mu.Lock()
			if now.Sub(lastCleanup) > window {
				for k, b := range buckets {
					if now.After(b.resetAt) {
						delete(buckets, k)
					}
				}
				lastCleanup = now
			}

			b, exists := buckets[key]
			if !exists || now.After(b.resetAt) {
				b = &rateBucket{count: 0, resetAt: now.Add(window)}
				buckets[key] = b
			}
			b.count++
			allowed := b.count <= maxRequests
			mu.Unlock()

			if !allowed {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"msg":"Too many requests. Please try again later."}`))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
