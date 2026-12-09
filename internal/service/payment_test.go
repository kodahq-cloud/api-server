package service_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/service"
)

func TestGetPaymentMethods(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST method, got %s", r.Method)
		}
		if r.URL.Path != "/webapi/api/merchant/paymentmethod/getpaymentmethod" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		var reqBody map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}

		if reqBody["merchantcode"] != "TESTMERCHANT" {
			t.Errorf("expected merchantcode TESTMERCHANT, got %v", reqBody["merchantcode"])
		}
		if reqBody["amount"] != "10000" {
			t.Errorf("expected amount 10000, got %v", reqBody["amount"])
		}
		if reqBody["signature"] == "" {
			t.Errorf("expected non-empty signature")
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"responseCode": "00",
			"responseMessage": "SUCCESS",
			"paymentFee": [
				{
					"paymentMethod": "VC",
					"paymentName": "Credit Card",
					"paymentImage": "https://images.duitku.com/hotlink-ok/creditcard.png",
					"totalFee": "2000"
				},
				{
					"paymentMethod": "BC",
					"paymentName": "BCA Virtual Account",
					"paymentImage": "https://images.duitku.com/hotlink-ok/bca.png",
					"totalFee": "1000"
				}
			]
		}`))
	}))
	defer mockServer.Close()

	cfg := &config.Config{
		DuitkuMerchantCode: "TESTMERCHANT",
		DuitkuAPIKey:       "TESTAPIKEY",
		DuitkuSandbox:      true,
	}

	// We can test against custom client with Transport that routes to mockServer
	customTransport := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mockServer.Config.Handler.ServeHTTP(w, r)
	})
	testClient := &http.Client{
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			customTransport.ServeHTTP(rec, req)
			return rec.Result(), nil
		}),
	}

	svc := service.NewPaymentServiceWithClient(cfg, testClient)
	resp, err := svc.GetPaymentMethods(context.Background(), 10000)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if resp.ResponseCode != "00" {
		t.Errorf("expected response code '00', got '%s'", resp.ResponseCode)
	}
	if len(resp.PaymentFee) != 2 {
		t.Errorf("expected 2 payment methods, got %d", len(resp.PaymentFee))
	}
	if resp.PaymentFee[0].PaymentMethod != "VC" {
		t.Errorf("expected VC payment method, got %s", resp.PaymentFee[0].PaymentMethod)
	}
}

func TestGetPaymentMethods_GatewayError(t *testing.T) {
	testClient := &http.Client{
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusBadGateway)
			_, _ = rec.Write([]byte(`{"error":"gateway error"}`))
			return rec.Result(), nil
		}),
	}

	cfg := &config.Config{
		DuitkuMerchantCode: "TESTMERCHANT",
		DuitkuAPIKey:       "TESTAPIKEY",
		DuitkuSandbox:      true,
	}

	svc := service.NewPaymentServiceWithClient(cfg, testClient)
	_, err := svc.GetPaymentMethods(context.Background(), 10000)
	if err == nil {
		t.Fatalf("expected error on non-200 status code")
	}
}

func TestPaymentService_RequestTransactionAndStatus(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/webapi/api/merchant/v2/inquiry" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"merchantCode": "TESTMERCHANT",
				"reference": "REF9999",
				"paymentUrl": "https://sandbox.duitku.com/pay/9999",
				"vaNumber": "8888000123",
				"amount": "150000",
				"statusCode": "00",
				"statusMessage": "SUCCESS"
			}`))
			return
		}
		if r.URL.Path == "/webapi/api/merchant/transactionStatus" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"merchantOrderId": "INV-001",
				"reference": "REF9999",
				"amount": "150000",
				"statusCode": "00",
				"statusMessage": "SUCCESS"
			}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockServer.Close()

	cfg := &config.Config{
		DuitkuMerchantCode: "TESTMERCHANT",
		DuitkuAPIKey:       "TESTAPIKEY",
		DuitkuSandbox:      true,
	}

	customTransport := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mockServer.Config.Handler.ServeHTTP(w, r)
	})
	testClient := &http.Client{
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			customTransport.ServeHTTP(rec, req)
			return rec.Result(), nil
		}),
	}

	svc := service.NewPaymentServiceWithClient(cfg, testClient)

	// 1. Request Transaction
	inquiryResp, err := svc.RequestTransaction(context.Background(), domain.DuitkuInquiryRequest{
		PaymentAmount:   150000,
		PaymentMethod:   "BC",
		MerchantOrderID: "INV-001",
		ProductDetails:  "Subscription",
		Email:           "test@example.com",
	})
	if err != nil {
		t.Fatalf("expected no error from RequestTransaction, got: %v", err)
	}
	if inquiryResp.StatusCode != "00" || inquiryResp.VANumber != "8888000123" {
		t.Errorf("unexpected inquiry response: %+v", inquiryResp)
	}

	// 2. Check Transaction Status
	statusResp, err := svc.CheckTransactionStatus(context.Background(), "INV-001")
	if err != nil {
		t.Fatalf("expected no error from CheckTransactionStatus, got: %v", err)
	}
	if statusResp.StatusCode != "00" {
		t.Errorf("unexpected status response: %+v", statusResp)
	}

	// 3. Verify Signature
	h := hmac.New(sha256.New, []byte("TESTAPIKEY"))
	h.Write([]byte("TESTMERCHANT150000INV-001"))
	sig := hex.EncodeToString(h.Sum(nil))
	valid := svc.VerifyCallbackSignature("TESTMERCHANT", "150000", "INV-001", sig)
	if !valid {
		t.Errorf("expected signature to be valid")
	}
}

func TestGetPaymentMethods_FilteredAndRequestValidation(t *testing.T) {
	testClient := &http.Client{
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", "application/json")
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.Write([]byte(`{
				"responseCode": "00",
				"responseMessage": "SUCCESS",
				"paymentFee": [
					{"paymentMethod": "VC", "paymentName": "Credit Card", "totalFee": "2000"},
					{"paymentMethod": "BC", "paymentName": "BCA Virtual Account", "totalFee": "4000"},
					{"paymentMethod": "NQ", "paymentName": "Nobu QRIS", "totalFee": "0"},
					{"paymentMethod": "SP", "paymentName": "ShopeePay QRIS", "totalFee": "0"}
				]
			}`))
			return rec.Result(), nil
		}),
	}

	cfg := &config.Config{
		DuitkuMerchantCode:          "TESTMERCHANT",
		DuitkuAPIKey:                "TESTAPIKEY",
		DuitkuSandbox:               true,
		DuitkuEnabledPaymentMethods: "nq, sp",
	}

	svc := service.NewPaymentServiceWithClient(cfg, testClient)
	resp, err := svc.GetPaymentMethods(context.Background(), 30000)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(resp.PaymentFee) != 2 {
		t.Fatalf("expected 2 filtered payment methods, got %d", len(resp.PaymentFee))
	}
	if resp.PaymentFee[0].PaymentMethod != "NQ" || resp.PaymentFee[1].PaymentMethod != "SP" {
		t.Errorf("unexpected filtered payment methods: %+v", resp.PaymentFee)
	}

	_, err = svc.RequestTransaction(context.Background(), domain.DuitkuInquiryRequest{
		PaymentAmount:   30000,
		PaymentMethod:   "BC",
		MerchantOrderID: "INV-DISABLED",
		ProductDetails:  "Subscription",
		Email:           "test@example.com",
	})
	if err == nil {
		t.Fatalf("expected error for disabled payment method BC, got nil")
	}
}

type mockPaymentMethodConfigRepo struct {
	configs []domain.PaymentMethodConfig
}

func (m *mockPaymentMethodConfigRepo) ListPaymentMethodConfigs(ctx context.Context) ([]domain.PaymentMethodConfig, error) {
	return m.configs, nil
}

func (m *mockPaymentMethodConfigRepo) UpsertPaymentMethodConfig(ctx context.Context, cfg *domain.PaymentMethodConfig) error {
	m.configs = append(m.configs, *cfg)
	return nil
}

func (m *mockPaymentMethodConfigRepo) DeletePaymentMethodConfig(ctx context.Context, code string) error {
	return nil
}

func TestGetPaymentMethods_DBConfigAndMinAmount(t *testing.T) {
	testClient := &http.Client{
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", "application/json")
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.Write([]byte(`{
				"responseCode": "00",
				"responseMessage": "SUCCESS",
				"paymentFee": [
					{"paymentMethod": "VC", "paymentName": "Credit Card", "totalFee": "2000"},
					{"paymentMethod": "BC", "paymentName": "BCA Virtual Account", "totalFee": "4000"},
					{"paymentMethod": "NQ", "paymentName": "Nobu QRIS", "totalFee": "0"}
				]
			}`))
			return rec.Result(), nil
		}),
	}

	repo := &mockPaymentMethodConfigRepo{
		configs: []domain.PaymentMethodConfig{
			{Code: "NQ", Name: "Nobu QRIS", IsEnabled: true, MinAmount: 10000, SortOrder: 1},
			{Code: "BC", Name: "BCA VA", IsEnabled: true, MinAmount: 50000, SortOrder: 2},
			{Code: "VC", Name: "Credit Card", IsEnabled: false, MinAmount: 0, SortOrder: 3},
		},
	}

	cfg := &config.Config{
		DuitkuMerchantCode: "TESTMERCHANT",
		DuitkuAPIKey:       "TESTAPIKEY",
		DuitkuSandbox:      true,
	}

	svc := service.NewPaymentServiceWithClient(cfg, testClient, repo)

	// Amount 30000: NQ (>= 10000) appears, BC (< 50000) hidden, VC (disabled) hidden
	resp30k, err := svc.GetPaymentMethods(context.Background(), 30000)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(resp30k.PaymentFee) != 1 || resp30k.PaymentFee[0].PaymentMethod != "NQ" {
		t.Fatalf("expected only NQ for amount 30000, got %+v", resp30k.PaymentFee)
	}

	// Amount 50000: NQ and BC both appear
	resp50k, err := svc.GetPaymentMethods(context.Background(), 50000)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(resp50k.PaymentFee) != 2 || resp50k.PaymentFee[0].PaymentMethod != "NQ" || resp50k.PaymentFee[1].PaymentMethod != "BC" {
		t.Fatalf("expected [NQ, BC] for amount 50000, got %+v", resp50k.PaymentFee)
	}

	// RequestTransaction below min_amount for BC should fail
	_, err = svc.RequestTransaction(context.Background(), domain.DuitkuInquiryRequest{
		PaymentAmount:   30000,
		PaymentMethod:   "BC",
		MerchantOrderID: "INV-BELOW-MIN",
		ProductDetails:  "Subscription",
		Email:           "test@example.com",
	})
	if err == nil {
		t.Fatalf("expected error for BC below min_amount 50000, got nil")
	}
}

func TestAdminPaymentMethods_ListAndSetActive(t *testing.T) {
	httpClient := &http.Client{
		Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", "application/json")
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.Write([]byte(`{
				"responseCode": "00",
				"responseMessage": "SUCCESS",
				"paymentFee": [
					{"paymentMethod": "VC", "paymentName": "Credit Card", "totalFee": "2000"},
					{"paymentMethod": "BC", "paymentName": "BCA Virtual Account", "totalFee": "4000"},
					{"paymentMethod": "NQ", "paymentName": "Nobu QRIS", "totalFee": "0"}
				]
			}`))
			return rec.Result(), nil
		}),
	}

	repo := &mockPaymentMethodConfigRepo{
		configs: []domain.PaymentMethodConfig{
			{Code: "VC", Name: "Credit Card", IsEnabled: true, SortOrder: 1},
		},
	}

	cfg := &config.Config{
		DuitkuMerchantCode: "D12345",
		DuitkuAPIKey:       "test-secret-key",
		DuitkuSandbox:      true,
	}

	svc := service.NewPaymentServiceWithClient(cfg, httpClient, repo)

	// 1. ListAdminPaymentMethods returns all Duitku methods with is_active flag
	items, err := svc.ListAdminPaymentMethods(context.Background(), 30000)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	if !items[0].IsActive || items[1].IsActive || items[2].IsActive {
		t.Fatalf("expected only VC active initially, got %+v", items)
	}

	// 2. SetActivePaymentMethods with ["nq", "bc"] disables VC and enables NQ, BC
	updated, err := svc.SetActivePaymentMethods(context.Background(), []string{"nq", "bc", "NQ"})
	if err != nil {
		t.Fatalf("expected no error updating active methods, got %v", err)
	}
	if len(updated) != 2 || updated[0].Code != "NQ" || updated[1].Code != "BC" {
		t.Fatalf("expected [NQ, BC], got %+v", updated)
	}
	if updated[0].Name != "Nobu QRIS" {
		t.Errorf("expected Duitku name 'Nobu QRIS', got %q", updated[0].Name)
	}

	// 3. Re-listing shows only NQ and BC active, VC inactive
	itemsAfter, err := svc.ListAdminPaymentMethods(context.Background(), 30000)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if itemsAfter[0].IsActive || !itemsAfter[1].IsActive || !itemsAfter[2].IsActive {
		t.Fatalf("expected BC and NQ active and VC inactive, got %+v", itemsAfter)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
