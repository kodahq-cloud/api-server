package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

// PaymentGateway abstracts a payment gateway provider (e.g. duitku, midtrans, xendit)
// so that PaymentService can switch or combine multiple providers with a single standard response.
type PaymentGateway interface {
	Provider() string
	IsConfigured() bool
	GetPaymentMethods(ctx context.Context, amount int64) ([]domain.PaymentFeeItem, error)
	CreateTransaction(ctx context.Context, req domain.PaymentTransactionRequest) (*domain.PaymentTransactionResponse, error)
	CheckTransactionStatus(ctx context.Context, merchantOrderID string) (*domain.PaymentStatusResponse, error)
}

type PaymentMethodConfigRepository interface {
	ListPaymentMethodConfigs(ctx context.Context) ([]domain.PaymentMethodConfig, error)
	UpsertPaymentMethodConfig(ctx context.Context, cfg *domain.PaymentMethodConfig) error
	DeletePaymentMethodConfig(ctx context.Context, code string) error

	ListPaymentGroups(ctx context.Context) ([]domain.PaymentGroup, error)
	GetPaymentGroupByID(ctx context.Context, id string) (*domain.PaymentGroup, error)
	CreatePaymentGroup(ctx context.Context, group *domain.PaymentGroup) error
	UpdatePaymentGroup(ctx context.Context, group *domain.PaymentGroup) error
	DeletePaymentGroup(ctx context.Context, id string) error
	ReorderPaymentGroups(ctx context.Context, groupIDs []string) error
	SetGroupMinAmount(ctx context.Context, groupID string, minAmount int64) error
}

type PaymentService interface {
	GetPaymentMethods(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error)
	CreateTransaction(ctx context.Context, req domain.PaymentTransactionRequest) (*domain.PaymentTransactionResponse, error)
	CheckPaymentStatus(ctx context.Context, merchantOrderID string, provider ...string) (*domain.PaymentStatusResponse, error)
	RequestTransaction(ctx context.Context, req domain.DuitkuInquiryRequest) (*domain.DuitkuInquiryResponse, error)
	CheckTransactionStatus(ctx context.Context, merchantOrderID string) (*domain.DuitkuTransactionStatusResponse, error)
	VerifyCallbackSignature(merchantCode, amountStr, merchantOrderID, receivedSignature string) bool
	ListPaymentMethodConfigs(ctx context.Context) ([]domain.PaymentMethodConfig, error)
	UpsertPaymentMethodConfig(ctx context.Context, cfg *domain.PaymentMethodConfig) error
	DeletePaymentMethodConfig(ctx context.Context, code string) error
	ListAdminPaymentMethods(ctx context.Context, amount int64) ([]domain.AdminPaymentMethodItem, error)
	SetActivePaymentMethods(ctx context.Context, codes []string) ([]domain.PaymentMethodConfig, error)
	SaveAdminPaymentMethodConfigs(ctx context.Context, items []domain.SavePaymentMethodConfigItem) ([]domain.AdminPaymentMethodItem, error)

	ListPaymentGroups(ctx context.Context) ([]domain.PaymentGroup, error)
	CreatePaymentGroup(ctx context.Context, req domain.CreatePaymentGroupRequest) (*domain.PaymentGroup, error)
	UpdatePaymentGroup(ctx context.Context, id string, req domain.UpdatePaymentGroupRequest) (*domain.PaymentGroup, error)
	DeletePaymentGroup(ctx context.Context, id string) error
	ReorderPaymentGroups(ctx context.Context, groupIDs []string) ([]domain.PaymentGroup, error)
	SetGroupMinAmount(ctx context.Context, groupID string, minAmount int64) error
}
