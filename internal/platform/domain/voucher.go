package domain

import (
	"fmt"
	"time"
)

type VoucherError struct {
	Message string
}

func (e *VoucherError) Error() string {
	return fmt.Sprintf("voucher invalid: %s", e.Message)
}

type VoucherDiscountType string

const (
	VoucherDiscountTypePercentage VoucherDiscountType = "percentage"
	VoucherDiscountTypeFixed      VoucherDiscountType = "fixed"
	VoucherDiscountTypeFreeTrial  VoucherDiscountType = "free_trial"
)

type VoucherPlanSummary struct {
	ID      string `db:"id" json:"id"`
	Product string `db:"product" json:"product"`
	Name    string `db:"name" json:"name"`
	Type    string `db:"type" json:"type"`
}

type VoucherProductSummary struct {
	Code string `db:"code" json:"code"`
	Name string `db:"name" json:"name"`
}

type VoucherPricingSummary struct {
	ID                     string  `db:"id" json:"id"`
	PlanID                 string  `db:"plan_id" json:"plan_id"`
	PlanName               string  `db:"plan_name" json:"plan_name"`
	Product                string  `db:"product" json:"product"`
	BillingPeriod          string  `db:"billing_period" json:"billing_period"`
	DurationDays           int     `db:"duration_days" json:"duration_days"`
	DiscountedPricePerSeat float64 `db:"discounted_price_per_seat" json:"discounted_price_per_seat"`
	Currency               string  `db:"currency" json:"currency"`
}

type VoucherUserSummary struct {
	ID    string `db:"id" json:"id"`
	Name  string `db:"name" json:"name"`
	Email string `db:"email" json:"email"`
}

type VoucherRedemptionSummary struct {
	ID             string    `db:"id" json:"id"`
	UserID         string    `db:"user_id" json:"user_id"`
	UserName       string    `db:"user_name" json:"user_name"`
	UserEmail      string    `db:"user_email" json:"user_email"`
	InvoiceID      string    `db:"invoice_id" json:"invoice_id"`
	Product        string    `db:"product" json:"product"`
	PlanID         string    `db:"plan_id" json:"plan_id"`
	PlanName       string    `db:"plan_name" json:"plan_name"`
	DiscountAmount float64   `db:"discount_amount" json:"discount_amount"`
	TotalAmount    float64   `db:"total_amount" json:"total_amount"`
	InvoiceStatus  string    `db:"invoice_status" json:"invoice_status"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
}

type Voucher struct {
	ID             string               `db:"id" json:"id"`
	Code           string               `db:"code" json:"code"`
	Description    string               `db:"description" json:"description"`
	DiscountType   VoucherDiscountType  `db:"discount_type" json:"discount_type"`
	DiscountValue  float64              `db:"discount_value" json:"discount_value"`
	TrialDays      int                  `db:"trial_days" json:"trial_days"`
	MaxUsedPerUser int                  `db:"max_used_per_user" json:"max_used_per_user"`
	Quota          int                  `db:"quota" json:"quota"`
	UsedCount      int                  `db:"used_count" json:"used_count"`
	StartDate      time.Time            `db:"start_date" json:"start_date"`
	EndDate        time.Time            `db:"end_date" json:"end_date"`
	IsActive       bool                 `db:"is_active" json:"is_active"`
	PlanIDs        []string                   `json:"plan_ids"`
	Plans          []VoucherPlanSummary       `json:"plans,omitempty"`
	ProductCodes   []string                   `json:"product_codes"`
	Products       []VoucherProductSummary    `json:"products,omitempty"`
	PricingIDs     []string                   `json:"pricing_ids"`
	Pricings       []VoucherPricingSummary    `json:"pricings,omitempty"`
	UserIDs        []string                   `json:"user_ids"`
	Users          []VoucherUserSummary       `json:"users,omitempty"`
	Redemptions    []VoucherRedemptionSummary `json:"redemptions,omitempty"`
	CreatedAt      time.Time                  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time            `db:"updated_at" json:"updated_at"`
}

type CreateVoucherRequest struct {
	Code           string              `json:"code" validate:"required,min=2,max=50"`
	Description    string              `json:"description"`
	DiscountType   VoucherDiscountType `json:"discount_type" validate:"required,oneof=percentage fixed free_trial"`
	DiscountValue  float64             `json:"discount_value" validate:"gte=0"`
	TrialDays      int                 `json:"trial_days" validate:"gte=0"`
	MaxUsedPerUser int                 `json:"max_used_per_user" validate:"gte=0"`
	Quota          int                 `json:"quota" validate:"gte=0"`
	StartDate      time.Time           `json:"start_date" validate:"required"`
	EndDate        time.Time           `json:"end_date" validate:"required"`
	IsActive       *bool               `json:"is_active"`
	PlanIDs        []string            `json:"plan_ids"`
	ProductCodes   []string            `json:"product_codes"`
	PricingIDs     []string            `json:"pricing_ids"`
	UserIDs        []string            `json:"user_ids"`
}

type UpdateVoucherRequest struct {
	Code           string              `json:"code" validate:"required,min=2,max=50"`
	Description    string              `json:"description"`
	DiscountType   VoucherDiscountType `json:"discount_type" validate:"required,oneof=percentage fixed free_trial"`
	DiscountValue  float64             `json:"discount_value" validate:"gte=0"`
	TrialDays      int                 `json:"trial_days" validate:"gte=0"`
	MaxUsedPerUser int                 `json:"max_used_per_user" validate:"gte=0"`
	Quota          int                 `json:"quota" validate:"gte=0"`
	StartDate      time.Time           `json:"start_date" validate:"required"`
	EndDate        time.Time           `json:"end_date" validate:"required"`
	IsActive       bool                `json:"is_active"`
	PlanIDs        []string            `json:"plan_ids"`
	ProductCodes   []string            `json:"product_codes"`
	PricingIDs     []string            `json:"pricing_ids"`
	UserIDs        []string            `json:"user_ids"`
}

type VoucherListFilter struct {
	Page       int
	Limit      int
	Search     string
	IsActive   *bool
	ProductIDs []string
}

type VoucherListResponse struct {
	Vouchers []Voucher `json:"vouchers"`
	Total    int64     `json:"total"`
	Page     int       `json:"page"`
	Limit    int       `json:"limit"`
}

type ValidateVoucherResult struct {
	Valid          bool                `json:"valid"`
	Message        string              `json:"message"`
	VoucherID      string              `json:"voucher_id,omitempty"`
	Code           string              `json:"code,omitempty"`
	Description    string              `json:"description,omitempty"`
	DiscountType   VoucherDiscountType `json:"discount_type,omitempty"`
	DiscountValue  float64             `json:"discount_value,omitempty"`
	TrialDays      int                 `json:"trial_days,omitempty"`
	OriginalAmount float64             `json:"original_amount"`
	DiscountAmount float64             `json:"discount_amount"`
	FinalAmount    float64             `json:"final_amount"`
}
