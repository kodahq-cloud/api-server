package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
)

type dummyPaymentService struct {
	getPaymentMethodsFunc func(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error)
}

func (d *dummyPaymentService) GetPaymentMethods(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error) {
	if d.getPaymentMethodsFunc != nil {
		return d.getPaymentMethodsFunc(ctx, amount)
	}
	return &domain.PaymentMethodResponse{
		ResponseCode:    "00",
		ResponseMessage: "SUCCESS",
		PaymentFee: []domain.PaymentFeeItem{
			{
				PaymentMethod: "VC",
				PaymentName:   "Credit Card",
				PaymentImage:  "https://images.duitku.com/hotlink-ok/creditcard.png",
				TotalFee:      "2000",
			},
		},
	}, nil
}

func (d *dummyPaymentService) CreateTransaction(ctx context.Context, req domain.PaymentTransactionRequest) (*domain.PaymentTransactionResponse, error) {
	return &domain.PaymentTransactionResponse{Provider: "duitku", Reference: "REF123", Status: "pending", StatusCode: "00"}, nil
}

func (d *dummyPaymentService) CheckPaymentStatus(ctx context.Context, merchantOrderID string, provider ...string) (*domain.PaymentStatusResponse, error) {
	return &domain.PaymentStatusResponse{Provider: "duitku", Status: "paid", IsPaid: true, StatusCode: "00"}, nil
}

func (d *dummyPaymentService) RequestTransaction(ctx context.Context, req domain.DuitkuInquiryRequest) (*domain.DuitkuInquiryResponse, error) {
	return &domain.DuitkuInquiryResponse{Reference: "REF123", StatusCode: "00"}, nil
}

func (d *dummyPaymentService) CheckTransactionStatus(ctx context.Context, merchantOrderID string) (*domain.DuitkuTransactionStatusResponse, error) {
	return &domain.DuitkuTransactionStatusResponse{StatusCode: "00"}, nil
}

func (d *dummyPaymentService) VerifyCallbackSignature(merchantCode, amountStr, merchantOrderID, receivedSignature string) bool {
	return receivedSignature == "valid_sig"
}

func (d *dummyPaymentService) ListPaymentMethodConfigs(ctx context.Context) ([]domain.PaymentMethodConfig, error) {
	return []domain.PaymentMethodConfig{
		{Code: "NQ", Name: "Nobu QRIS", IsEnabled: true, MinAmount: 10000, SortOrder: 1},
	}, nil
}

func (d *dummyPaymentService) UpsertPaymentMethodConfig(ctx context.Context, cfg *domain.PaymentMethodConfig) error {
	return nil
}

func (d *dummyPaymentService) DeletePaymentMethodConfig(ctx context.Context, code string) error {
	return nil
}

func (d *dummyPaymentService) ListAdminPaymentMethods(ctx context.Context, amount int64) ([]domain.AdminPaymentMethodItem, error) {
	return []domain.AdminPaymentMethodItem{
		{PaymentMethod: "VC", PaymentName: "Credit Card", TotalFee: "2000", IsActive: true},
	}, nil
}

func (d *dummyPaymentService) SetActivePaymentMethods(ctx context.Context, codes []string) ([]domain.PaymentMethodConfig, error) {
	return []domain.PaymentMethodConfig{
		{Code: "NQ", Name: "Nobu QRIS", IsEnabled: true, SortOrder: 1},
	}, nil
}

func (d *dummyPaymentService) SaveAdminPaymentMethodConfigs(ctx context.Context, items []domain.SavePaymentMethodConfigItem) ([]domain.AdminPaymentMethodItem, error) {
	return []domain.AdminPaymentMethodItem{}, nil
}

func (d *dummyPaymentService) ListPaymentGroups(ctx context.Context) ([]domain.PaymentGroup, error) {
	return []domain.PaymentGroup{}, nil
}

func (d *dummyPaymentService) CreatePaymentGroup(ctx context.Context, req domain.CreatePaymentGroupRequest) (*domain.PaymentGroup, error) {
	return &domain.PaymentGroup{ID: "g1", Name: req.Name, SortOrder: req.SortOrder}, nil
}

func (d *dummyPaymentService) UpdatePaymentGroup(ctx context.Context, id string, req domain.UpdatePaymentGroupRequest) (*domain.PaymentGroup, error) {
	return &domain.PaymentGroup{ID: id, Name: req.Name, SortOrder: req.SortOrder}, nil
}

func (d *dummyPaymentService) DeletePaymentGroup(ctx context.Context, id string) error {
	return nil
}

func (d *dummyPaymentService) ReorderPaymentGroups(ctx context.Context, groupIDs []string) ([]domain.PaymentGroup, error) {
	return []domain.PaymentGroup{}, nil
}

func (d *dummyPaymentService) SetGroupMinAmount(ctx context.Context, groupID string, minAmount int64) error {
	return nil
}

type dummyInvoiceServiceForPayment struct {
	payCallbackCalled bool
}

func (d *dummyInvoiceServiceForPayment) CreateInvoice(ctx context.Context, workspaceID, userID string, req ports.CreateInvoiceRequest) (*domain.Invoice, error) {
	return nil, nil
}
func (d *dummyInvoiceServiceForPayment) GetInvoiceByID(ctx context.Context, invoiceID, userID string) (*domain.Invoice, error) {
	return nil, nil
}
func (d *dummyInvoiceServiceForPayment) CancelInvoice(ctx context.Context, invoiceID, userID string) (*domain.Invoice, error) {
	return nil, nil
}
func (d *dummyInvoiceServiceForPayment) ListWorkspaceInvoices(ctx context.Context, workspaceID, userID string, filter ports.ListInvoicesFilter) (*ports.ListInvoicesResult, error) {
	return nil, nil
}
func (d *dummyInvoiceServiceForPayment) PayInvoice(ctx context.Context, invoiceID, userID, paymentMethod string) (*domain.Invoice, error) {
	return nil, nil
}
func (d *dummyInvoiceServiceForPayment) PayInvoiceByCallback(ctx context.Context, invoiceID, paymentMethod string) (*domain.Invoice, error) {
	d.payCallbackCalled = true
	return &domain.Invoice{ID: invoiceID, Status: domain.InvoiceStatusPaid}, nil
}
func (d *dummyInvoiceServiceForPayment) GetPlans(ctx context.Context) ([]*domain.Plan, error) {
	return nil, nil
}

func TestPaymentHandler_GetPaymentMethods(t *testing.T) {
	invSvc := &dummyInvoiceServiceForPayment{}
	t.Run("success default amount", func(t *testing.T) {
		h := handler.NewPaymentHandler(&dummyPaymentService{}, invSvc)
		req := httptest.NewRequest(http.MethodGet, "/payment", nil)
		rec := httptest.NewRecorder()

		h.GetPaymentMethods(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rec.Code)
		}
	})

	t.Run("success with query amount", func(t *testing.T) {
		calledWithAmount := int64(0)
		svc := &dummyPaymentService{
			getPaymentMethodsFunc: func(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error) {
				calledWithAmount = amount
				return &domain.PaymentMethodResponse{
					ResponseCode: "00",
				}, nil
			},
		}
		h := handler.NewPaymentHandler(svc, invSvc)
		req := httptest.NewRequest(http.MethodGet, "/payment?amount=50000", nil)
		rec := httptest.NewRecorder()

		h.GetPaymentMethods(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rec.Code)
		}
		if calledWithAmount != 50000 {
			t.Errorf("expected called amount 50000, got %d", calledWithAmount)
		}
	})

	t.Run("service failure", func(t *testing.T) {
		svc := &dummyPaymentService{
			getPaymentMethodsFunc: func(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error) {
				return nil, errors.New("upstream gateway timeout")
			},
		}
		h := handler.NewPaymentHandler(svc, invSvc)
		req := httptest.NewRequest(http.MethodGet, "/payment", nil)
		rec := httptest.NewRecorder()

		h.GetPaymentMethods(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Errorf("expected status 500, got %d", rec.Code)
		}
	})
}

func TestPaymentHandler_HandleDuitkuCallback(t *testing.T) {
	t.Run("valid signature success", func(t *testing.T) {
		invSvc := &dummyInvoiceServiceForPayment{}
		h := handler.NewPaymentHandler(&dummyPaymentService{}, invSvc)

		form := url.Values{}
		form.Set("merchantCode", "D1234")
		form.Set("amount", "150000")
		form.Set("merchantOrderId", "inv-test-123")
		form.Set("resultCode", "00")
		form.Set("signature", "valid_sig")
		form.Set("reference", "REF12345")
		form.Set("paymentCode", "BC")

		req := httptest.NewRequest(http.MethodPost, "/api/billing/duitku/callback", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		h.HandleDuitkuCallback(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rec.Code)
		}
		if !invSvc.payCallbackCalled {
			t.Errorf("expected PayInvoiceByCallback to be called")
		}
	})

	t.Run("invalid signature unauthorized", func(t *testing.T) {
		invSvc := &dummyInvoiceServiceForPayment{}
		h := handler.NewPaymentHandler(&dummyPaymentService{}, invSvc)

		form := url.Values{}
		form.Set("merchantCode", "D1234")
		form.Set("amount", "150000")
		form.Set("merchantOrderId", "inv-test-123")
		form.Set("resultCode", "00")
		form.Set("signature", "bad_signature")

		req := httptest.NewRequest(http.MethodPost, "/api/billing/duitku/callback", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		h.HandleDuitkuCallback(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401 Unauthorized, got %d", rec.Code)
		}
	})
}
