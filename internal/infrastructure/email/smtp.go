package email

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"html/template"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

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

func buildEmailMessage(fromHeader, toEmail, subject, htmlBody string) []byte {
	headers := "From: " + fromHeader + "\r\n" +
		"To: " + toEmail + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n"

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

	subject := "Kode Verifikasi OTP Koda API"
	if err := s.sendHTMLEmail(toEmail, subject, body); err != nil {
		return err
	}
	log.Info().Str("to", toEmail).Msg("OTP email sent successfully via SMTP")
	return nil
}

func (s *smtpEmailSender) SendBanNotificationEmail(toEmail, userName, reason string, bannedUntil *time.Time) error {
	appEnv := strings.ToLower(strings.TrimSpace(s.cfg.AppEnv))
	if appEnv == "development" || appEnv == "local" || appEnv == "dev" {
		log.Info().
			Str("to", toEmail).
			Str("reason", reason).
			Msg("🚫 [DEV MODE] Account suspension email dispatched")
	}

	if s.cfg.SMTPHost == "" || s.cfg.SMTPPort == "" {
		log.Warn().Str("to", toEmail).Msg("SMTP host/port not configured, skipping ban notification email")
		return nil
	}

	displayName := strings.TrimSpace(userName)
	if displayName == "" {
		displayName = toEmail
	}
	durationText := "permanently"
	statusLabel := "Permanent Suspension"
	if bannedUntil != nil {
		untilStr := bannedUntil.UTC().Format("02 Jan 2006 15:04 UTC")
		durationText = fmt.Sprintf("temporarily until <strong>%s</strong>", template.HTMLEscapeString(untilStr))
		statusLabel = "Temporary Suspension"
	}

	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; color: #1e293b; line-height: 1.6; max-width: 600px; margin: 0 auto; padding: 24px;">
  <div style="border: 1px solid #e2e8f0; border-radius: 12px; padding: 24px; background: #ffffff;">
    <h2 style="margin: 0 0 12px; color: #be123c;">Account Suspended (%s)</h2>
    <p>Hello %s,</p>
    <p>Your Koda API account has been suspended %s.</p>
    <div style="background: #fff1f2; border: 1px solid #fecdd3; border-radius: 8px; padding: 12px 16px; margin: 16px 0;">
      <strong style="color: #9f1239;">Reason:</strong>
      <p style="margin: 6px 0 0; color: #881337;">%s</p>
    </div>
    <p style="font-size: 13px; color: #64748b;">If you believe this was a mistake, please contact support.</p>
  </div>
</body>
</html>`, template.HTMLEscapeString(statusLabel), template.HTMLEscapeString(displayName), durationText, template.HTMLEscapeString(reason))

	subject := fmt.Sprintf("Koda API Account Notice: %s", statusLabel)
	if err := s.sendHTMLEmail(toEmail, subject, htmlBody); err != nil {
		return err
	}
	log.Info().Str("to", toEmail).Msg("Ban notification email sent successfully via SMTP")
	return nil
}

func (s *smtpEmailSender) sendHTMLEmail(toEmail, subject, body string) error {
	fromAddr := s.cfg.SMTPFrom
	fromHeader := fromAddr
	if s.cfg.SMTPFromName != "" {
		fromHeader = fmt.Sprintf("%s <%s>", s.cfg.SMTPFromName, fromAddr)
	}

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
		env := strings.ToLower(strings.TrimSpace(s.cfg.AppEnv))
		isNonProdEnv := env == "" || env == "development" || env == "dev" || env == "test"
		tlsConfig := &tls.Config{
			ServerName:         s.cfg.SMTPHost,
			InsecureSkipVerify: isNonProdEnv && (s.cfg.SMTPHost == "127.0.0.1" || s.cfg.SMTPHost == "localhost"),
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
			log.Error().Err(err).Str("to", toEmail).Msg("Failed to send email via SMTP")
			return fmt.Errorf("failed to send email via smtp: %w", err)
		}
	}

	return nil
}
