package domain

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	ProductAPI  = "api"
	ProductDB   = "db"
	ProductTerm = "term"
)

// NormalizeProduct canonicalizes product identifiers using the dynamic product registry
// (loaded from the products table), with built-in fallbacks for "api", "db", and "term".
func NormalizeProduct(product string) string {
	raw := strings.ToLower(strings.TrimSpace(product))
	if code, ok := ResolveRegisteredProduct(raw); ok {
		return code
	}
	switch raw {
	case "db", "koda-db", "koda_db":
		return ProductDB
	case "term", "koda-term", "koda_term":
		return ProductTerm
	default:
		return ProductAPI
	}
}

// NormalizeProducts canonicalizes a slice of product identifiers into a deduplicated,
// canonically ordered list of supported products.
func NormalizeProducts(products []string, fallbackProduct string) []string {
	seen := make(map[string]bool)
	for _, p := range products {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		seen[NormalizeProduct(trimmed)] = true
	}
	if len(seen) == 0 {
		seen[NormalizeProduct(fallbackProduct)] = true
	}
	out := make([]string, 0, len(seen))
	added := make(map[string]bool, len(seen))
	for _, code := range RegisteredProductOrder() {
		if seen[code] && !added[code] {
			out = append(out, code)
			added[code] = true
		}
	}
	for _, fallback := range []string{ProductAPI, ProductDB, ProductTerm} {
		if seen[fallback] && !added[fallback] {
			out = append(out, fallback)
			added[fallback] = true
		}
	}
	for code := range seen {
		if !added[code] {
			out = append(out, code)
		}
	}
	return out
}

// HasProduct reports whether targetProduct is included in products (or fallbackProduct).
func HasProduct(products []string, fallbackProduct, targetProduct string) bool {
	target := NormalizeProduct(targetProduct)
	for _, p := range NormalizeProducts(products, fallbackProduct) {
		if p == target {
			return true
		}
	}
	return false
}

// ProductList is a JSONB-backed []string for SQL scanning.
type ProductList []string

func (p *ProductList) Scan(src any) error {
	if src == nil {
		*p = nil
		return nil
	}
	var data []byte
	switch v := src.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("unsupported type for ProductList: %T", src)
	}
	if len(data) == 0 {
		*p = nil
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*p = list
	return nil
}

func (p ProductList) Value() (driver.Value, error) {
	if len(p) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal([]string(p))
	if err != nil {
		return nil, err
	}
	return string(b), nil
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
	Products      ProductList   `db:"products" json:"products,omitempty"`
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
	ProductID     *string       `json:"product_id,omitempty"`
	Name          string        `json:"name"`
	Type          string        `json:"type"`
	MinSeats      int           `json:"min_seats"`
	MaxSeats      int           `json:"max_seats"`
	IncludedSeats int           `json:"included_seats"`
	Features      []string      `json:"features"`
	Pricings      []PlanPricing `json:"pricings"`
}

func (p *Plan) MatchesProduct(targetProduct string) bool {
	if p == nil {
		return false
	}
	if strings.EqualFold(p.Type, "all") || p.ProductID == nil || strings.TrimSpace(*p.ProductID) == "" {
		return true
	}
	pid := strings.TrimSpace(*p.ProductID)
	if code := ReleaseProductCodeFromIDIfKnown(pid); code != "" {
		pid = code
	}
	return NormalizeProduct(pid) == NormalizeProduct(targetProduct)
}

func (p *Plan) EffectiveProducts() []string {
	if p == nil {
		return nil
	}
	if strings.EqualFold(p.Type, "all") || p.ProductID == nil || strings.TrimSpace(*p.ProductID) == "" {
		order := RegisteredProductOrder()
		if len(order) > 0 {
			return order
		}
		return []string{ProductAPI, ProductDB, ProductTerm}
	}
	pid := strings.TrimSpace(*p.ProductID)
	if code := ReleaseProductCodeFromIDIfKnown(pid); code != "" {
		pid = code
	}
	return []string{NormalizeProduct(pid)}
}
