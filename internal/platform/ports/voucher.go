package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type VoucherRepository interface {
	Create(ctx context.Context, voucher *domain.Voucher) error
	Update(ctx context.Context, voucher *domain.Voucher) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*domain.Voucher, error)
	GetByCode(ctx context.Context, code string) (*domain.Voucher, error)
	List(ctx context.Context, filter domain.VoucherListFilter) ([]domain.Voucher, int64, error)
	CountUserRedemptions(ctx context.Context, voucherID, userID string) (int, error)
	ReserveVoucher(ctx context.Context, code, planID, planPricingID, productCode, userID, invoiceID string) (*domain.Voucher, error)
	ReleaseVoucherReservation(ctx context.Context, invoiceID string) error
}

type VoucherService interface {
	CreateVoucher(ctx context.Context, req domain.CreateVoucherRequest) (*domain.Voucher, error)
	UpdateVoucher(ctx context.Context, id string, req domain.UpdateVoucherRequest) (*domain.Voucher, error)
	DeleteVoucher(ctx context.Context, id string) error
	GetVoucher(ctx context.Context, id string) (*domain.Voucher, error)
	ListVouchers(ctx context.Context, filter domain.VoucherListFilter) (*domain.VoucherListResponse, error)
	ValidateVoucher(ctx context.Context, code, planID, planPricingID, userID string) (*domain.ValidateVoucherResult, error)
	ReserveVoucher(ctx context.Context, code, planID, planPricingID, userID, invoiceID string) (*domain.ValidateVoucherResult, error)
	ReleaseVoucherReservation(ctx context.Context, invoiceID string) error
}
