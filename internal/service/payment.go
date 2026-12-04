package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/rs/zerolog/log"
)

type paymentService struct {
	cfg        *config.Config
	httpClient *http.Client
}

func NewPaymentService(cfg *config.Config) ports.PaymentService {
	return &paymentService{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func NewPaymentServiceWithClient(cfg *config.Config, httpClient *http.Client) ports.PaymentService {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &paymentService{
		cfg:        cfg,
		httpClient: httpClient,
	}
}

func generateHmacSha256(data, key string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

type duitkuGetPaymentMethodReq struct {
	MerchantCode string `json:"merchantcode"`
	Amount       string `json:"amount"`
	Datetime     string `json:"datetime"`
	Signature    string `json:"signature"`
}

func (s *paymentService) GetPaymentMethods(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error) {
	if amount <= 0 {
		amount = 10000
	}

	amountStr := fmt.Sprintf("%d", amount)
	datetime := time.Now().Format("2006-01-02 15:04:05")

	// Duitku v2.0 Get Payment Method Signature: HMAC_SHA256(merchantcode + amount + datetime, apiKey)
	stringToSign := fmt.Sprintf("%s%s%s", s.cfg.DuitkuMerchantCode, amountStr, datetime)
	signature := generateHmacSha256(stringToSign, s.cfg.DuitkuAPIKey)

	reqBody := duitkuGetPaymentMethodReq{
		MerchantCode: s.cfg.DuitkuMerchantCode,
		Amount:       amountStr,
		Datetime:     datetime,
		Signature:    signature,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		log.Error().Err(err).Msg("Failed to serialize Duitku get payment method request")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to prepare payment request", err)
	}

	url := fmt.Sprintf("%s/webapi/api/merchant/paymentmethod/getpaymentmethod", s.cfg.DuitkuBaseURL())

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("Failed to create HTTP request for Duitku")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create payment request", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("Failed to call Duitku get payment method API")
		return nil, utils.NewAppError(http.StatusBadGateway, "failed to communicate with payment gateway", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Error().Err(err).Msg("Failed to read response body from Duitku")
		return nil, utils.NewAppError(http.StatusBadGateway, "failed to read payment gateway response", err)
	}

	if resp.StatusCode != http.StatusOK {
		log.Error().Int("status_code", resp.StatusCode).Str("response_body", string(bodyBytes)).Msg("Duitku returned non-200 status code")
		return nil, utils.NewAppError(http.StatusBadGateway, fmt.Sprintf("payment gateway returned status %d", resp.StatusCode), nil)
	}

	var paymentResp domain.PaymentMethodResponse
	if err := json.Unmarshal(bodyBytes, &paymentResp); err != nil {
		log.Error().Err(err).Str("response_body", string(bodyBytes)).Msg("Failed to parse Duitku payment response JSON")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to parse payment gateway response", err)
	}

	return &paymentResp, nil
}

type duitkuInquiryPayload struct {
	MerchantCode    string                    `json:"merchantCode"`
	PaymentAmount   int64                     `json:"paymentAmount"`
	PaymentMethod   string                    `json:"paymentMethod"`
	MerchantOrderID string                    `json:"merchantOrderId"`
	ProductDetails  string                    `json:"productDetails"`
	Email           string                    `json:"email"`
	PhoneNumber     string                    `json:"phoneNumber,omitempty"`
	CustomerVaName  string                    `json:"customerVaName"`
	CallbackURL     string                    `json:"callbackUrl"`
	ReturnURL       string                    `json:"returnUrl"`
	Signature       string                    `json:"signature"`
	ExpiryPeriod    int                       `json:"expiryPeriod,omitempty"`
	ItemDetails     []domain.DuitkuItemDetail `json:"itemDetails,omitempty"`
}

func (s *paymentService) RequestTransaction(ctx context.Context, req domain.DuitkuInquiryRequest) (*domain.DuitkuInquiryResponse, error) {
	if req.PaymentAmount <= 0 || req.MerchantOrderID == "" || req.PaymentMethod == "" {
		return nil, domain.ErrInvalidInput
	}

	// Signature formula: HMAC_SHA256(merchantCode + merchantOrderId + paymentAmount, apiKey)
	stringToSign := fmt.Sprintf("%s%s%d", s.cfg.DuitkuMerchantCode, req.MerchantOrderID, req.PaymentAmount)
	signature := generateHmacSha256(stringToSign, s.cfg.DuitkuAPIKey)

	callbackURL := s.cfg.DuitkuCallbackURL
	if callbackURL == "" {
		callbackURL = "https://api.kodahq.cloud/billing/duitku/callback"
	}

	returnURL := s.cfg.DuitkuReturnURL
	if returnURL == "" {
		returnURL = "https://kodahq.cloud/payment/return"
	}

	customerVaName := req.CustomerVaName
	if customerVaName == "" {
		customerVaName = "Koda API User"
	}

	payload := duitkuInquiryPayload{
		MerchantCode:    s.cfg.DuitkuMerchantCode,
		PaymentAmount:   req.PaymentAmount,
		PaymentMethod:   req.PaymentMethod,
		MerchantOrderID: req.MerchantOrderID,
		ProductDetails:  req.ProductDetails,
		Email:           req.Email,
		PhoneNumber:     req.PhoneNumber,
		CustomerVaName:  customerVaName,
		CallbackURL:     callbackURL,
		ReturnURL:       returnURL,
		Signature:       signature,
		ExpiryPeriod:    1440, // 24 hours expiry in minutes
		ItemDetails:     req.ItemDetails,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		log.Error().Err(err).Msg("Failed to serialize Duitku inquiry request")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to prepare inquiry request", err)
	}

	url := fmt.Sprintf("%s/webapi/api/merchant/v2/inquiry", s.cfg.DuitkuBaseURL())

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("Failed to create HTTP inquiry request for Duitku")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create inquiry request", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("Failed to call Duitku inquiry API")
		return nil, utils.NewAppError(http.StatusBadGateway, "failed to communicate with payment gateway", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Error().Err(err).Msg("Failed to read response body from Duitku inquiry")
		return nil, utils.NewAppError(http.StatusBadGateway, "failed to read payment gateway response", err)
	}

	if resp.StatusCode != http.StatusOK {
		log.Error().Int("status_code", resp.StatusCode).Str("response_body", string(bodyBytes)).Msg("Duitku inquiry returned non-200 status code")
		return nil, utils.NewAppError(http.StatusBadGateway, fmt.Sprintf("payment gateway returned status %d: %s", resp.StatusCode, string(bodyBytes)), nil)
	}

	var inquiryResp domain.DuitkuInquiryResponse
	if err := json.Unmarshal(bodyBytes, &inquiryResp); err != nil {
		log.Error().Err(err).Str("response_body", string(bodyBytes)).Msg("Failed to parse Duitku inquiry response JSON")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to parse payment gateway response", err)
	}

	return &inquiryResp, nil
}

type duitkuStatusReq struct {
	MerchantCode    string `json:"merchantCode"`
	MerchantOrderID string `json:"merchantOrderId"`
	Signature       string `json:"signature"`
}

func (s *paymentService) CheckTransactionStatus(ctx context.Context, merchantOrderID string) (*domain.DuitkuTransactionStatusResponse, error) {
	if merchantOrderID == "" {
		return nil, domain.ErrInvalidInput
	}

	// Signature formula: HMAC_SHA256(merchantCode + merchantOrderId, apiKey)
	stringToSign := fmt.Sprintf("%s%s", s.cfg.DuitkuMerchantCode, merchantOrderID)
	signature := generateHmacSha256(stringToSign, s.cfg.DuitkuAPIKey)

	payload := duitkuStatusReq{
		MerchantCode:    s.cfg.DuitkuMerchantCode,
		MerchantOrderID: merchantOrderID,
		Signature:       signature,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		log.Error().Err(err).Msg("Failed to serialize Duitku check transaction status request")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to prepare status request", err)
	}

	url := fmt.Sprintf("%s/webapi/api/merchant/transactionStatus", s.cfg.DuitkuBaseURL())

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("Failed to create HTTP status request for Duitku")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create status request", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("Failed to call Duitku transactionStatus API")
		return nil, utils.NewAppError(http.StatusBadGateway, "failed to communicate with payment gateway", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Error().Err(err).Msg("Failed to read response body from Duitku status check")
		return nil, utils.NewAppError(http.StatusBadGateway, "failed to read payment gateway response", err)
	}

	if resp.StatusCode != http.StatusOK {
		log.Error().Int("status_code", resp.StatusCode).Str("response_body", string(bodyBytes)).Msg("Duitku status check returned non-200 status code")
		return nil, utils.NewAppError(http.StatusBadGateway, fmt.Sprintf("payment gateway returned status %d", resp.StatusCode), nil)
	}

	var statusResp domain.DuitkuTransactionStatusResponse
	if err := json.Unmarshal(bodyBytes, &statusResp); err != nil {
		log.Error().Err(err).Str("response_body", string(bodyBytes)).Msg("Failed to parse Duitku transaction status JSON")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to parse payment gateway response", err)
	}

	return &statusResp, nil
}

func (s *paymentService) VerifyCallbackSignature(merchantCode, amountStr, merchantOrderID, receivedSignature string) bool {
	stringToSign := fmt.Sprintf("%s%s%s", merchantCode, amountStr, merchantOrderID)
	expectedSignature := generateHmacSha256(stringToSign, s.cfg.DuitkuAPIKey)
	return hmac.Equal([]byte(expectedSignature), []byte(receivedSignature))
}
