package utils

import (
	"crypto/tls"
	"testing"
	"time"
)

func TestNewOutboundHTTPClient(t *testing.T) {
	c1 := NewOutboundHTTPClient(0)
	if c1.Timeout != 20*time.Second {
		t.Fatalf("expected default timeout 20s, got %v", c1.Timeout)
	}

	c2 := NewOutboundHTTPClient(15 * time.Second)
	if c2.Timeout != 15*time.Second {
		t.Fatalf("expected timeout 15s, got %v", c2.Timeout)
	}

	transport := NewOutboundTransport()
	if transport != c1.Transport || transport != c2.Transport {
		t.Fatalf("expected shared transport instance across clients")
	}
	if transport.TLSHandshakeTimeout != 15*time.Second {
		t.Fatalf("expected TLSHandshakeTimeout 15s, got %v", transport.TLSHandshakeTimeout)
	}
	if transport.TLSClientConfig == nil {
		t.Fatalf("expected TLSClientConfig to be set")
	}
	if transport.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("expected MinVersion TLS 1.2, got %v", transport.TLSClientConfig.MinVersion)
	}
	if len(transport.TLSClientConfig.CurvePreferences) != 2 ||
		transport.TLSClientConfig.CurvePreferences[0] != tls.X25519 ||
		transport.TLSClientConfig.CurvePreferences[1] != tls.CurveP256 {
		t.Fatalf("unexpected CurvePreferences: %v", transport.TLSClientConfig.CurvePreferences)
	}
}
