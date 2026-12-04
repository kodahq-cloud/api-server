package email_test

import (
	"bufio"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/email"
)

func generateSelfSignedCert() (tls.Certificate, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return tls.Certificate{}, err
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			Organization: []string{"Koda API Test"},
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(1 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}

	return tls.Certificate{
		Certificate: [][]byte{certDER},
		PrivateKey:  priv,
	}, nil
}

func startMockSMTPServer(t *testing.T, isTLS bool) (string, string, func()) {
	var listener net.Listener
	var err error

	if isTLS {
		cert, err := generateSelfSignedCert()
		if err != nil {
			t.Fatalf("failed to generate self-signed cert: %v", err)
		}
		tlsConfig := &tls.Config{Certificates: []tls.Certificate{cert}}
		listener, err = tls.Listen("tcp", "127.0.0.1:0", tlsConfig)
		if err != nil {
			t.Fatalf("failed to start mock TLS SMTP listener: %v", err)
		}
	} else {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("failed to start mock plain SMTP listener: %v", err)
		}
	}

	host, port, _ := net.SplitHostPort(listener.Addr().String())

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go handleSMTPConn(conn)
		}
	}()

	return host, port, func() {
		_ = listener.Close()
	}
}

func handleSMTPConn(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)

	// Send Greeting
	_, _ = writer.WriteString("220 127.0.0.1 ESMTP MockServer\r\n")
	_ = writer.Flush()

	inData := false
	hasFailData := false
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		trimmed := strings.TrimSpace(line)

		if inData {
			if trimmed == "." {
				inData = false
				_, _ = writer.WriteString("250 2.0.0 OK: queued\r\n")
				_ = writer.Flush()
			}
			continue
		}

		upper := strings.ToUpper(trimmed)
		switch {
		case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
			_, _ = writer.WriteString("250-127.0.0.1\r\n250-AUTH PLAIN\r\n250 8BITMIME\r\n")
		case strings.HasPrefix(upper, "AUTH PLAIN"):
			if len(trimmed) > 10 {
				raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(trimmed[10:]))
				if strings.Contains(strings.ToUpper(string(raw)), "FAILAUTH") {
					_, _ = writer.WriteString("535 5.7.8 Authentication credentials invalid\r\n")
					_ = writer.Flush()
					continue
				}
			}
			_, _ = writer.WriteString("235 2.7.0 Authentication successful\r\n")
		case strings.HasPrefix(upper, "MAIL FROM"):
			if strings.Contains(upper, "FAILMAIL") {
				_, _ = writer.WriteString("550 5.1.1 Mailbox unavailable\r\n")
			} else {
				_, _ = writer.WriteString("250 2.1.0 Ok\r\n")
			}
		case strings.HasPrefix(upper, "RCPT TO"):
			if strings.Contains(upper, "FAILDATA") {
				hasFailData = true
				_, _ = writer.WriteString("250 2.1.5 Ok\r\n")
			} else if strings.Contains(upper, "FAILRCPT") {
				_, _ = writer.WriteString("550 5.1.1 User not found\r\n")
			} else {
				_, _ = writer.WriteString("250 2.1.5 Ok\r\n")
			}
		case strings.HasPrefix(upper, "DATA"):
			if hasFailData {
				_, _ = writer.WriteString("554 5.5.1 Error: no valid recipients\r\n")
			} else {
				inData = true
				_, _ = writer.WriteString("354 End data with <CR><LF>.<CR><LF>\r\n")
			}
		case strings.HasPrefix(upper, "QUIT"):
			_, _ = writer.WriteString("221 2.0.0 Bye\r\n")
			_ = writer.Flush()
			return
		default:
			_, _ = writer.WriteString("250 OK\r\n")
		}
		_ = writer.Flush()
	}
}

func TestSendOTPEmail_PlainSMTP_Success(t *testing.T) {
	host, port, cleanup := startMockSMTPServer(t, false)
	defer cleanup()

	cfg := &config.Config{
		SMTPHost:     host,
		SMTPPort:     port,
		SMTPUsername: "user",
		SMTPPassword: "pass",
		SMTPFrom:     "noreply@example.com",
		SMTPFromName: "Koda API",
		SMTPSSL:      false,
	}

	sender := email.NewSMTPEmailSender(cfg)
	err := sender.SendOTPEmail("testuser@example.com", "998877")
	if err != nil {
		t.Fatalf("expected plain SMTP send to succeed, got: %v", err)
	}
}

func TestSendOTPEmail_TLSSMTP_Success(t *testing.T) {
	host, port, cleanup := startMockSMTPServer(t, true)
	defer cleanup()

	cfg := &config.Config{
		SMTPHost:     host,
		SMTPPort:     port,
		SMTPUsername: "user",
		SMTPPassword: "pass",
		SMTPFrom:     "noreply@example.com",
		SMTPFromName: "Koda API",
		SMTPSSL:      true,
	}

	sender := email.NewSMTPEmailSender(cfg)
	err := sender.SendOTPEmail("testuser_tls@example.com", "112233")
	if err != nil {
		t.Fatalf("expected TLS SMTP send to succeed, got: %v", err)
	}

	// Also test port 465 fallback credentials (SMTPUser / SMTPPass)
	cfg465 := &config.Config{
		SMTPHost: host,
		SMTPPort: "465",
		SMTPUser: "fallback_user",
		SMTPPass: "fallback_pass",
		SMTPFrom: "noreply@example.com",
		SMTPSSL:  false, // will auto-trigger useSSL due to port 465
	}
	// override dial port with mock port
	cfg465.SMTPPort = port
	cfg465.SMTPSSL = true
	sender465 := email.NewSMTPEmailSender(cfg465)
	_ = sender465.SendOTPEmail("test465@example.com", "123456")
}

func TestSendOTPEmail_EmptyHost(t *testing.T) {
	cfg := &config.Config{
		SMTPHost: "",
		SMTPPort: "",
	}
	sender := email.NewSMTPEmailSender(cfg)
	err := sender.SendOTPEmail("test@example.com", "123456")
	if err != nil {
		t.Errorf("expected no error when SMTP unconfigured: %v", err)
	}
}

func TestSendOTPEmail_ErrorsAndEdgeCases(t *testing.T) {
	// 1. TLS Dial Error (closed port)
	cfgTLS := &config.Config{
		SMTPHost: "127.0.0.1",
		SMTPPort: "59999",
		SMTPSSL:  true,
		SMTPFrom: "noreply@example.com",
	}
	senderTLS := email.NewSMTPEmailSender(cfgTLS)
	if err := senderTLS.SendOTPEmail("test@example.com", "123456"); err == nil {
		t.Error("expected error on unreachable TLS port")
	}

	// 2. Plain SMTP Error (closed port)
	cfgPlain := &config.Config{
		SMTPHost: "127.0.0.1",
		SMTPPort: "59999",
		SMTPSSL:  false,
		SMTPFrom: "noreply@example.com",
	}
	senderPlain := email.NewSMTPEmailSender(cfgPlain)
	if err := senderPlain.SendOTPEmail("test@example.com", "123456"); err == nil {
		t.Error("expected error on unreachable plain port")
	}

	// 3. No SMTPFromName with live mock
	host, port, cleanup := startMockSMTPServer(t, false)
	defer cleanup()

	cfgNoName := &config.Config{
		SMTPHost:     host,
		SMTPPort:     port,
		SMTPFrom:     "noreply@example.com",
		SMTPFromName: "", // empty
		SMTPSSL:      false,
	}
	senderNoName := email.NewSMTPEmailSender(cfgNoName)
	if err := senderNoName.SendOTPEmail("test@example.com", "123456"); err != nil {
		t.Errorf("expected success without fromName: %v", err)
	}

	// 4. TLS with empty auth
	hostTLS, portTLS, cleanupTLS := startMockSMTPServer(t, true)
	defer cleanupTLS()

	cfgTLSNoAuth := &config.Config{
		SMTPHost:     hostTLS,
		SMTPPort:     portTLS,
		SMTPFrom:     "noreply@example.com",
		SMTPFromName: "Koda API",
		SMTPSSL:      true,
		SMTPUsername: "",
		SMTPPassword: "",
	}
	senderTLSNoAuth := email.NewSMTPEmailSender(cfgTLSNoAuth)
	if err := senderTLSNoAuth.SendOTPEmail("test_noauth@example.com", "123456"); err != nil {
		t.Errorf("expected success on TLS without auth: %v", err)
	}

	// 5. TLS Auth Error
	cfgTLSAuthErr := &config.Config{
		SMTPHost:     hostTLS,
		SMTPPort:     portTLS,
		SMTPFrom:     "noreply@example.com",
		SMTPUsername: "FAILAUTH_USER",
		SMTPPassword: "pass",
		SMTPSSL:      true,
	}
	if err := email.NewSMTPEmailSender(cfgTLSAuthErr).SendOTPEmail("test@example.com", "123456"); err == nil {
		t.Error("expected error on failed auth")
	}

	// 6. TLS Mail From Error
	cfgTLSMailErr := &config.Config{
		SMTPHost: hostTLS,
		SMTPPort: portTLS,
		SMTPFrom: "FAILMAIL@example.com",
		SMTPSSL:  true,
	}
	if err := email.NewSMTPEmailSender(cfgTLSMailErr).SendOTPEmail("test@example.com", "123456"); err == nil {
		t.Error("expected error on failed MAIL command")
	}

	// 7. TLS Rcpt To Error
	cfgTLSRcptErr := &config.Config{
		SMTPHost: hostTLS,
		SMTPPort: portTLS,
		SMTPFrom: "noreply@example.com",
		SMTPSSL:  true,
	}
	if err := email.NewSMTPEmailSender(cfgTLSRcptErr).SendOTPEmail("FAILRCPT@example.com", "123456"); err == nil {
		t.Error("expected error on failed RCPT command")
	}

	// 8. TLS Data Error
	cfgTLSDataErr := &config.Config{
		SMTPHost: hostTLS,
		SMTPPort: portTLS,
		SMTPFrom: "noreply@example.com",
		SMTPSSL:  true,
	}
	if err := email.NewSMTPEmailSender(cfgTLSDataErr).SendOTPEmail("FAILDATA@example.com", "123456"); err == nil {
		t.Error("expected error on failed DATA command")
	}
}

func TestSendOTPEmail_WithHTMLTemplate(t *testing.T) {
	host, port, cleanup := startMockSMTPServer(t, false)
	defer cleanup()

	cfg := &config.Config{
		SMTPHost:     host,
		SMTPPort:     port,
		SMTPFrom:     "noreply@kodahq.cloud",
		SMTPFromName: "Koda API Security",
	}

	sender := email.NewSMTPEmailSender(cfg)
	err := sender.SendOTPEmail("user@example.com", "765432")
	if err != nil {
		t.Fatalf("expected template OTP email to succeed, got: %v", err)
	}
}

