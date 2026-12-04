package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/domain"
)

type PaymentService interface {
	GetPaymentMethods(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error)
	RequestTransaction(ctx context.Context, req domain.DuitkuInquiryRequest) (*domain.DuitkuInquiryResponse, error)
	CheckTransactionStatus(ctx context.Context, merchantOrderID string) (*domain.DuitkuTransactionStatusResponse, error)
	VerifyCallbackSignature(merchantCode, amountStr, merchantOrderID, receivedSignature string) bool
}
