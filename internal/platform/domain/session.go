package domain

import "time"

// UserSession entity represents an active login session
type UserSession struct {
	ID           string    `db:"id" json:"id"`
	UserID       string    `db:"user_id" json:"user_id"`
	ProductID    string    `db:"product_id" json:"product_id"`
	TokenID      string    `db:"token_id" json:"token_id"`
	DeviceName   string    `db:"device_name" json:"device_name"`
	IPAddress    string    `db:"ip_address" json:"ip_address"`
	UserAgent    string    `db:"user_agent" json:"user_agent"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	LastActiveAt time.Time `db:"last_active_at" json:"last_active_at"`
	ExpiresAt    time.Time `db:"expires_at" json:"expires_at"`
}

// UserSessionResponse DTO
type UserSessionResponse struct {
	ID           string `json:"id"`
	DeviceName   string `json:"device_name"`
	IPAddress    string `json:"ip_address"`
	UserAgent    string `json:"user_agent"`
	IsCurrent    bool   `json:"is_current"`
	CreatedAt    string `json:"created_at"`
	LastActiveAt string `json:"last_active_at"`
}
