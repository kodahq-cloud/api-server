package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type ListInvoicesFilter struct {
	UserID      string   `json:"user_id"`
	WorkspaceID string   `json:"workspace_id"`
	Status      string   `json:"status"`
	Statuses    []string `json:"statuses"`
	Search      string   `json:"search"`
	Product     string   `json:"product"`
	Page        int      `json:"page"`
	Limit       int      `json:"limit"`
}

type ListInvoicesResult struct {
	Invoices   []*domain.Invoice `json:"invoices"`
	Total      int               `json:"total"`
	Page       int               `json:"page"`
	Limit      int               `json:"limit"`
	TotalPages int               `json:"total_pages"`
}

type InvoiceRepository interface {
	CreateInvoice(ctx context.Context, invoice *domain.Invoice) error
	GetInvoiceByID(ctx context.Context, id string) (*domain.Invoice, error)
	ListWorkspaceInvoices(ctx context.Context, filter ListInvoicesFilter) (*ListInvoicesResult, error)
	UpdateInvoice(ctx context.Context, invoice *domain.Invoice) error
	// ClaimInvoicePaid atomically marks the invoice as paid only if it is not already paid.
	// It returns false (without error) when another caller already claimed it.
	ClaimInvoicePaid(ctx context.Context, invoice *domain.Invoice) (bool, error)
	GetPlans(ctx context.Context) ([]*domain.Plan, error)
	GetPlanByType(ctx context.Context, planType string) (*domain.Plan, error)
}

type CreateInvoiceRequest struct {
	Type          domain.InvoiceType `json:"type" validate:"required"`
	PlanID        string             `json:"plan_id"`
	PlanPricingID string             `json:"plan_pricing_id"`
	Product       string             `json:"product"`
	Products      []string           `json:"products"`
	Seats         int                `json:"seats"`
	Price         float64            `json:"price"`
	PaymentMethod string             `json:"payment_method"`
	VoucherCode   string             `json:"voucher_code"`
}

type InvoiceService interface {
	CreateInvoice(ctx context.Context, workspaceID, userID string, req CreateInvoiceRequest) (*domain.Invoice, error)
	GetInvoiceByID(ctx context.Context, invoiceID, userID string) (*domain.Invoice, error)
	ListWorkspaceInvoices(ctx context.Context, workspaceID, userID string, filter ListInvoicesFilter) (*ListInvoicesResult, error)
	CancelInvoice(ctx context.Context, invoiceID, userID string) (*domain.Invoice, error)
	PayInvoice(ctx context.Context, invoiceID, userID, paymentMethod string) (*domain.Invoice, error)
	PayInvoiceByCallback(ctx context.Context, invoiceID, paymentMethod string) (*domain.Invoice, error)
	GetPlans(ctx context.Context) ([]*domain.Plan, error)
}

