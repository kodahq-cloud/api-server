package ports

import "time"

// EmailSender defines port for sending email notifications
type EmailSender interface {
	SendOTPEmail(toEmail, otpCode string) error
	SendBanNotificationEmail(toEmail, userName, reason string, bannedUntil *time.Time) error
}
