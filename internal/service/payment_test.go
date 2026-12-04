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

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
