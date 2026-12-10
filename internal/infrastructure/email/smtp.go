package email

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html/template"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/ports"

	"github.com/rs/zerolog/log"
)

type smtpEmailSender struct {
	cfg *config.Config
}

// NewSMTPEmailSender creates a new SMTP email sender instance
func NewSMTPEmailSender(cfg *config.Config) ports.EmailSender {
	return &smtpEmailSender{cfg: cfg}
}

func findTemplateFile(category, templateName string) (string, error) {
	relPath := filepath.Join("email", category, templateName)
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	for i := 0; i < 6; i++ {
		candidate := filepath.Join(dir, relPath)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", os.ErrNotExist
}

func renderOTPTemplate(category, templateName, otpCode, toEmail string) (string, error) {
	tmplPath, err := findTemplateFile(category, templateName)
	if err != nil {
		return "", fmt.Errorf("email template %s/%s not found: %w", category, templateName, err)
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return "", fmt.Errorf("failed to parse email template %s: %w", tmplPath, err)
	}

	var buf bytes.Buffer
	data := map[string]interface{}{
		"OTPCode":      otpCode,
		"Email":        toEmail,
		"ValidMinutes": 10,
		"Year":         time.Now().Year(),
	}
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to execute email template %s: %w", tmplPath, err)
	}

	return buf.String(), nil
}

func wrapBase64(data []byte) string {
	encoded := base64.StdEncoding.EncodeToString(data)
	var b strings.Builder
	for i := 0; i < len(encoded); i += 76 {
		end := i + 76
		if end > len(encoded) {
			end = len(encoded)
		}
		b.WriteString(encoded[i:end])
		b.WriteString("\r\n")
	}
	return b.String()
}

func buildEmailMessage(fromHeader, toEmail, subject, htmlBody string) []byte {
	headers := "From: " + fromHeader + "\r\n" +
		"To: " + toEmail + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n"

	logoPath, err := findTemplateFile("assets", "logo.png")
	if err == nil {
		if logoBytes, readErr := os.ReadFile(logoPath); readErr == nil && len(logoBytes) > 0 {
			var rnd [12]byte
			_, _ = rand.Read(rnd[:])
			boundary := "koda_" + hex.EncodeToString(rnd[:])

			var msg bytes.Buffer
			msg.WriteString(headers)
			msg.WriteString(fmt.Sprintf("Content-Type: multipart/related; boundary=\"%s\"\r\n\r\n", boundary))

			// HTML part
			msg.WriteString(fmt.Sprintf("--%s\r\n", boundary))
			msg.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n")
			msg.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
			msg.WriteString(htmlBody)
			msg.WriteString("\r\n")

			// Inline logo part
			msg.WriteString(fmt.Sprintf("--%s\r\n", boundary))
			msg.WriteString("Content-Type: image/png; name=\"logo.png\"\r\n")
			msg.WriteString("Content-Transfer-Encoding: base64\r\n")
			msg.WriteString("Content-ID: <koda-logo>\r\n")
			msg.WriteString("Content-Disposition: inline; filename=\"logo.png\"\r\n\r\n")
			msg.WriteString(wrapBase64(logoBytes))

			msg.WriteString(fmt.Sprintf("--%s--\r\n", boundary))
			return msg.Bytes()
		}
	}

	return []byte(headers + "Content-Type: text/html; charset=UTF-8\r\n\r\n" + htmlBody)
}

func (s *smtpEmailSender) SendOTPEmail(toEmail, otpCode string) error {
	appEnv := strings.ToLower(strings.TrimSpace(s.cfg.AppEnv))
	if appEnv == "development" || appEnv == "local" || appEnv == "dev" {
		log.Info().
			Str("to", toEmail).
			Str("otp", otpCode).
			Msg("🔑 [DEV MODE] OTP Code dispatched via email sender")
	}

	if s.cfg.SMTPHost == "" || s.cfg.SMTPPort == "" {
		log.Warn().Str("to", toEmail).Str("otp", otpCode).Msg("SMTP host/port not configured, skipping email dispatch")
		return nil
	}

	body, err := renderOTPTemplate("otp_register", "kirim_otp_register.html", otpCode, toEmail)
	if err != nil {
		log.Error().Err(err).Str("to", toEmail).Msg("Failed to render email template")
		return err
	}

	fromAddr := s.cfg.SMTPFrom
	fromHeader := fromAddr
	if s.cfg.SMTPFromName != "" {
		fromHeader = fmt.Sprintf("%s <%s>", s.cfg.SMTPFromName, fromAddr)
	}

	subject := "Kode Verifikasi OTP Koda API"

	msg := buildEmailMessage(fromHeader, toEmail, subject, body)

	addr := fmt.Sprintf("%s:%s", s.cfg.SMTPHost, s.cfg.SMTPPort)

	// Auth credentials
	var auth smtp.Auth
	username := s.cfg.SMTPUsername
	if username == "" {
		username = s.cfg.SMTPUser
	}
	password := s.cfg.SMTPPassword
	if password == "" {
		password = s.cfg.SMTPPass
	}

	if username != "" && password != "" {
		auth = smtp.PlainAuth("", username, password, s.cfg.SMTPHost)
	}

	useSSL := s.cfg.SMTPSSL || s.cfg.SMTPPort == "465"

	if useSSL {
		// SSL/TLS connection (e.g. port 465)
		tlsConfig := &tls.Config{
			ServerName:         s.cfg.SMTPHost,
			InsecureSkipVerify: s.cfg.SMTPHost == "127.0.0.1" || s.cfg.SMTPHost == "localhost",
		}

		conn, err := tls.Dial("tcp", addr, tlsConfig)
		if err != nil {
			log.Error().Err(err).Str("addr", addr).Msg("Failed to establish TLS connection to SMTP server")
			return fmt.Errorf("tls dial error: %w", err)
		}
		defer conn.Close()

		client, err := smtp.NewClient(conn, s.cfg.SMTPHost)
		if err != nil {
			log.Error().Err(err).Msg("Failed to create SMTP client over TLS")
			return fmt.Errorf("smtp client error: %w", err)
		}
		defer client.Quit()

		if auth != nil {
			if ok, _ := client.Extension("AUTH"); ok {
				if err := client.Auth(auth); err != nil {
					log.Error().Err(err).Msg("SMTP Auth failed over TLS")
					return fmt.Errorf("smtp auth error: %w", err)
				}
			}
		}

		if err := client.Mail(fromAddr); err != nil {
			log.Error().Err(err).Msg("SMTP Mail command failed")
			return fmt.Errorf("smtp mail command error: %w", err)
		}

		if err := client.Rcpt(toEmail); err != nil {
			log.Error().Err(err).Str("to", toEmail).Msg("SMTP Rcpt command failed")
			return fmt.Errorf("smtp rcpt command error: %w", err)
		}

		w, err := client.Data()
		if err != nil {
			log.Error().Err(err).Msg("SMTP Data command failed")
			return fmt.Errorf("smtp data command error: %w", err)
		}

		if _, err := w.Write(msg); err != nil {
			_ = w.Close()
			return fmt.Errorf("smtp write error: %w", err)
		}

		if err := w.Close(); err != nil {
			return fmt.Errorf("smtp close error: %w", err)
		}
	} else {
		// Standard STARTTLS (e.g. port 587) or Plain (port 25)
		err := smtp.SendMail(addr, auth, fromAddr, []string{toEmail}, msg)
		if err != nil {
			log.Error().Err(err).Str("to", toEmail).Msg("Failed to send OTP email via SMTP")
			return fmt.Errorf("failed to send email via smtp: %w", err)
		}
	}

	log.Info().Str("to", toEmail).Msg("OTP email sent successfully via SMTP")
	return nil
}
