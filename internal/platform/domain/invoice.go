package domain

import (
	"strings"
	"time"
)

const (
	ProductAPI = "api"
	ProductDB  = "db"
)

// NormalizeProduct canonicalizes product identifiers to "api" or "db".
func NormalizeProduct(product string) string {
	switch strings.ToLower(strings.TrimSpace(product)) {
	case "db", "koda-db", "koda_db":
		return ProductDB
	default:
		return ProductAPI
	}
}

type InvoiceStatus string

const (
	InvoiceStatusPending   InvoiceStatus = "pending"
	InvoiceStatusPaid      InvoiceStatus = "paid"
	InvoiceStatusFailed    InvoiceStatus = "failed"
	InvoiceStatusCancelled InvoiceStatus = "cancelled"
)

type InvoiceType string

const (
	InvoiceTypeSubscription InvoiceType = "subscription"
	InvoiceTypeAddon        InvoiceType = "addon"
	InvoiceTypeRenewal      InvoiceType = "renewal"
)

type Invoice struct {
	ID            string        `db:"id" json:"id"`
	UserID        string        `db:"user_id" json:"user_id"`
	WorkspaceID   *string       `db:"workspace_id" json:"workspace_id,omitempty"`
	PlanID        string        `db:"plan_id" json:"plan_id,omitempty"`
	PlanPricingID string        `db:"plan_pricing_id" json:"plan_pricing_id,omitempty"`
	BillingPeriod string        `db:"billing_period" json:"billing_period,omitempty"`
	Product       string        `db:"product" json:"product,omitempty"`
	Type          InvoiceType   `db:"type" json:"type"`
	Seats         int           `db:"seats" json:"seats"`
	Price         float64       `db:"price" json:"price"`
	TotalAmount   float64       `db:"total_amount" json:"total_amount"`
	PeriodStart   *time.Time    `db:"period_start" json:"period_start,omitempty"`
	PeriodEnd     *time.Time    `db:"period_end" json:"period_end,omitempty"`
	Status         InvoiceStatus `db:"status" json:"status"`
	PaymentMethod  string        `db:"payment_method" json:"payment_method,omitempty"`
	VoucherID      *string       `db:"voucher_id" json:"voucher_id,omitempty"`
	VoucherCode    string        `db:"voucher_code" json:"voucher_code,omitempty"`
	DiscountAmount float64       `db:"discount_amount" json:"discount_amount"`
	Note           string        `db:"note" json:"note,omitempty"`
	PaidAt        *time.Time    `db:"paid_at" json:"paid_at,omitempty"`
	CreatedAt     time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time     `db:"updated_at" json:"updated_at"`
}

type PlanPricing struct {
	ID                     string  `json:"id"`
	PlanID                 string  `json:"plan_id"`
	BillingPeriod          string  `json:"billing_period"`
	DurationDays           int     `json:"duration_days"`
	OriginalPricePerSeat   float64 `json:"original_price_per_seat"`
	DiscountedPricePerSeat float64 `json:"discounted_price_per_seat"`
	DiscountPercentage     float64 `json:"discount_percentage"`
	Currency               string  `json:"currency"`
}

type Plan struct {
	ID            string        `json:"id"`
	Product       string        `json:"product,omitempty"`
	Name          string        `json:"name"`
	Type          string        `json:"type"`
	MinSeats      int           `json:"min_seats"`
	MaxSeats      int           `json:"max_seats"`
	IncludedSeats int           `json:"included_seats"`
	Features      []string      `json:"features"`
	Pricings      []PlanPricing `json:"pricings"`
}
