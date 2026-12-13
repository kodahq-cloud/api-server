package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type PaymentMethodConfigRepository interface {
	ListPaymentMethodConfigs(ctx context.Context) ([]domain.PaymentMethodConfig, error)
	UpsertPaymentMethodConfig(ctx context.Context, cfg *domain.PaymentMethodConfig) error
	DeletePaymentMethodConfig(ctx context.Context, code string) error
}

type PaymentService interface {
	GetPaymentMethods(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error)
	RequestTransaction(ctx context.Context, req domain.DuitkuInquiryRequest) (*domain.DuitkuInquiryResponse, error)
	CheckTransactionStatus(ctx context.Context, merchantOrderID string) (*domain.DuitkuTransactionStatusResponse, error)
	VerifyCallbackSignature(merchantCode, amountStr, merchantOrderID, receivedSignature string) bool
	ListPaymentMethodConfigs(ctx context.Context) ([]domain.PaymentMethodConfig, error)
	UpsertPaymentMethodConfig(ctx context.Context, cfg *domain.PaymentMethodConfig) error
	DeletePaymentMethodConfig(ctx context.Context, code string) error
	ListAdminPaymentMethods(ctx context.Context, amount int64) ([]domain.AdminPaymentMethodItem, error)
	SetActivePaymentMethods(ctx context.Context, codes []string) ([]domain.PaymentMethodConfig, error)
}
