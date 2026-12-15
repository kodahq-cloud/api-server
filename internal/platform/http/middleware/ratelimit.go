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

			ip := r.RemoteAddr
			if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
				ip = host
			}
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
