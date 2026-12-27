package utils

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

var (
	outboundTransportOnce sync.Once
	outboundTransport     *http.Transport
)

// NewOutboundTransport returns a shared HTTP transport tuned for outbound HTTPS
// calls from containerized environments:
//   - Prefers IPv4 to avoid hanging on unreachable IPv6 routes, with fallback to
//     the default network for IPv6-only hosts.
//   - Uses classic TLS curves (X25519, P-256) so the TLS 1.3 ClientHello stays
//     compact and avoids MTU fragmentation/drops triggered by post-quantum
//     key shares (e.g. X25519MLKEM768) on some Docker/VPS networks.
//   - Raises TLSHandshakeTimeout to 15s and keeps idle connections pooled.
func NewOutboundTransport() *http.Transport {
	outboundTransportOnce.Do(func() {
		dialer := &net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		outboundTransport = &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				conn, err := dialer.DialContext(ctx, "tcp4", addr)
				if err == nil {
					return conn, nil
				}
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return nil, err
				}
				var netErr net.Error
				if errors.As(err, &netErr) && netErr.Timeout() {
					return nil, err
				}
				return dialer.DialContext(ctx, network, addr)
			},
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   10,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   15 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
				CurvePreferences: []tls.CurveID{
					tls.X25519,
					tls.CurveP256,
				},
			},
		}
	})
	return outboundTransport
}

// NewOutboundHTTPClient creates an *http.Client using the shared outbound
// transport with the given timeout.
func NewOutboundHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: NewOutboundTransport(),
	}
}
