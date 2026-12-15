package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/rs/zerolog/log"
)

type paymentService struct {
	cfg        *config.Config
	httpClient *http.Client
	configRepo ports.PaymentMethodConfigRepository
}

func NewPaymentService(cfg *config.Config, configRepo ports.PaymentMethodConfigRepository) ports.PaymentService {
	return &paymentService{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
		configRepo: configRepo,
	}
}

func NewPaymentServiceWithClient(cfg *config.Config, httpClient *http.Client, configRepo ...ports.PaymentMethodConfigRepository) ports.PaymentService {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	var repo ports.PaymentMethodConfigRepository
	if len(configRepo) > 0 {
		repo = configRepo[0]
	}
	return &paymentService{
		cfg:        cfg,
		httpClient: httpClient,
		configRepo: repo,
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

func (s *paymentService) fetchDuitkuPaymentMethods(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error) {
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

func (s *paymentService) GetPaymentMethods(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error) {
	if amount <= 0 {
		amount = 10000
	}

	paymentResp, err := s.fetchDuitkuPaymentMethods(ctx, amount)
	if err != nil {
		return nil, err
	}

	if filtered, applied, err := s.filterPaymentMethodsByDB(ctx, paymentResp.PaymentFee, amount); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load payment method configs", err)
	} else if applied {
		paymentResp.PaymentFee = filtered
		return paymentResp, nil
	}

	return paymentResp, nil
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
	CustomerDetail  domain.DuitkuCustomerDetail `json:"customerDetail"`
}

func (s *paymentService) RequestTransaction(ctx context.Context, req domain.DuitkuInquiryRequest) (*domain.DuitkuInquiryResponse, error) {
	if req.PaymentAmount <= 0 || req.MerchantOrderID == "" || req.PaymentMethod == "" {
		return nil, domain.ErrInvalidInput
	}

	if err := s.validatePaymentMethodAllowed(ctx, req.PaymentMethod, req.PaymentAmount); err != nil {
		return nil, err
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

	firstName, lastName := req.FirstName, req.LastName
	if firstName == "" {
		parts := strings.Fields(customerVaName)
		if len(parts) > 0 {
			firstName = parts[0]
			if lastName == "" && len(parts) > 1 {
				lastName = strings.Join(parts[1:], " ")
			}
		}
	}
	if lastName == "" {
		lastName = firstName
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
		CustomerDetail: domain.DuitkuCustomerDetail{
			FirstName:   firstName,
			LastName:    lastName,
			Email:       req.Email,
			PhoneNumber: req.PhoneNumber,
		},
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
	apiKey := strings.TrimSpace(s.cfg.DuitkuAPIKey)
	if apiKey == "" {
		return false
	}
	if expectedMC := strings.TrimSpace(s.cfg.DuitkuMerchantCode); expectedMC != "" && strings.TrimSpace(merchantCode) != expectedMC {
		return false
	}

	received := strings.ToLower(strings.TrimSpace(receivedSignature))
	if received == "" {
		return false
	}

	// Duitku's documented callback signature: MD5(merchantCode + amount + merchantOrderId + apiKey)
	sum := md5.Sum([]byte(merchantCode + amountStr + merchantOrderID + apiKey))
	if hmac.Equal([]byte(hex.EncodeToString(sum[:])), []byte(received)) {
		return true
	}

	// Fallback: HMAC-SHA256 variant
	stringToSign := fmt.Sprintf("%s%s%s", merchantCode, amountStr, merchantOrderID)
	expectedSignature := generateHmacSha256(stringToSign, apiKey)
	return hmac.Equal([]byte(expectedSignature), []byte(received))
}

func (s *paymentService) ListPaymentMethodConfigs(ctx context.Context) ([]domain.PaymentMethodConfig, error) {
	if s.configRepo == nil {
		return []domain.PaymentMethodConfig{}, nil
	}
	configs, err := s.configRepo.ListPaymentMethodConfigs(ctx)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list payment method configs", err)
	}
	return configs, nil
}

func (s *paymentService) UpsertPaymentMethodConfig(ctx context.Context, cfg *domain.PaymentMethodConfig) error {
	if s.configRepo == nil {
		return utils.NewAppError(http.StatusServiceUnavailable, "payment method config repository unavailable", nil)
	}
	if cfg == nil || strings.TrimSpace(cfg.Code) == "" || cfg.MinAmount < 0 {
		return utils.NewAppError(http.StatusBadRequest, "invalid payment method config", domain.ErrInvalidInput)
	}
	if err := s.configRepo.UpsertPaymentMethodConfig(ctx, cfg); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to save payment method config", err)
	}
	return nil
}

func (s *paymentService) DeletePaymentMethodConfig(ctx context.Context, code string) error {
	if s.configRepo == nil {
		return utils.NewAppError(http.StatusServiceUnavailable, "payment method config repository unavailable", nil)
	}
	if strings.TrimSpace(code) == "" {
		return utils.NewAppError(http.StatusBadRequest, "payment method code is required", domain.ErrInvalidInput)
	}
	if err := s.configRepo.DeletePaymentMethodConfig(ctx, code); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete payment method config", err)
	}
	return nil
}

func (s *paymentService) ListAdminPaymentMethods(ctx context.Context, amount int64) ([]domain.AdminPaymentMethodItem, error) {
	paymentResp, err := s.fetchDuitkuPaymentMethods(ctx, amount)
	if err != nil {
		return nil, err
	}

	var configs []domain.PaymentMethodConfig
	if s.configRepo != nil {
		configs, err = s.configRepo.ListPaymentMethodConfigs(ctx)
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load payment method configs", err)
		}
	}

	byCode := make(map[string]domain.PaymentMethodConfig, len(configs))
	for _, c := range configs {
		byCode[strings.ToUpper(strings.TrimSpace(c.Code))] = c
	}

	items := make([]domain.AdminPaymentMethodItem, 0, len(paymentResp.PaymentFee))
	for _, fee := range paymentResp.PaymentFee {
		code := strings.ToUpper(strings.TrimSpace(fee.PaymentMethod))
		isActive := true
		if len(configs) > 0 {
			cfg, ok := byCode[code]
			isActive = ok && cfg.IsEnabled
		}
		items = append(items, domain.AdminPaymentMethodItem{
			PaymentMethod: fee.PaymentMethod,
			PaymentName:   fee.PaymentName,
			PaymentImage:  fee.PaymentImage,
			TotalFee:      fee.TotalFee,
			IsActive:      isActive,
		})
	}
	return items, nil
}

func (s *paymentService) SetActivePaymentMethods(ctx context.Context, codes []string) ([]domain.PaymentMethodConfig, error) {
	if s.configRepo == nil {
		return nil, utils.NewAppError(http.StatusServiceUnavailable, "payment method config repository unavailable", nil)
	}

	seen := make(map[string]struct{}, len(codes))
	normalizedCodes := make([]string, 0, len(codes))
	for _, raw := range codes {
		c := strings.ToUpper(strings.TrimSpace(raw))
		if c == "" {
			continue
		}
		if _, exists := seen[c]; exists {
			continue
		}
		seen[c] = struct{}{}
		normalizedCodes = append(normalizedCodes, c)
	}

	if len(normalizedCodes) == 0 {
		return nil, utils.NewAppError(http.StatusBadRequest, "codes must contain at least one payment method code", domain.ErrInvalidInput)
	}

	existingConfigs, err := s.configRepo.ListPaymentMethodConfigs(ctx)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load existing payment method configs", err)
	}
	existingByCode := make(map[string]domain.PaymentMethodConfig, len(existingConfigs))
	for _, c := range existingConfigs {
		existingByCode[strings.ToUpper(strings.TrimSpace(c.Code))] = c
	}

	// Best-effort lookup of display names from Duitku for newly activated codes
	duitkuNames := make(map[string]string)
	if s.cfg != nil && s.cfg.DuitkuMerchantCode != "" && s.cfg.DuitkuAPIKey != "" {
		if resp, err := s.fetchDuitkuPaymentMethods(ctx, 10000); err == nil && resp != nil {
			for _, item := range resp.PaymentFee {
				duitkuNames[strings.ToUpper(strings.TrimSpace(item.PaymentMethod))] = item.PaymentName
			}
		}
	}

	// Disable existing methods not in the new active list
	for _, c := range existingConfigs {
		code := strings.ToUpper(strings.TrimSpace(c.Code))
		if _, keep := seen[code]; !keep && c.IsEnabled {
			c.IsEnabled = false
			if err := s.configRepo.UpsertPaymentMethodConfig(ctx, &c); err != nil {
				return nil, utils.NewAppError(http.StatusInternalServerError, "failed to disable payment method config", err)
			}
		}
	}

	result := make([]domain.PaymentMethodConfig, 0, len(normalizedCodes))
	for i, code := range normalizedCodes {
		cfg := domain.PaymentMethodConfig{
			Code:      code,
			Name:      code,
			IsEnabled: true,
			SortOrder: i + 1,
		}
		if prev, ok := existingByCode[code]; ok {
			if prev.Name != "" {
				cfg.Name = prev.Name
			}
			cfg.MinAmount = prev.MinAmount
		}
		if name, ok := duitkuNames[code]; ok && name != "" {
			cfg.Name = name
		}
		if err := s.configRepo.UpsertPaymentMethodConfig(ctx, &cfg); err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to save active payment method", err)
		}
		result = append(result, cfg)
	}

	return result, nil
}

func (s *paymentService) filterPaymentMethodsByDB(ctx context.Context, items []domain.PaymentFeeItem, amount int64) ([]domain.PaymentFeeItem, bool, error) {
	if s.configRepo == nil {
		return nil, false, nil
	}
	configs, err := s.configRepo.ListPaymentMethodConfigs(ctx)
	if err != nil {
		return nil, false, err
	}
	if len(configs) == 0 {
		return nil, false, nil
	}

	byCode := make(map[string]domain.PaymentMethodConfig, len(configs))
	orderIdx := make(map[string]int, len(configs))
	for i, c := range configs {
		code := strings.ToUpper(strings.TrimSpace(c.Code))
		byCode[code] = c
		orderIdx[code] = i
	}

	filtered := make([]domain.PaymentFeeItem, 0, len(items))
	for _, item := range items {
		code := strings.ToUpper(strings.TrimSpace(item.PaymentMethod))
		cfg, ok := byCode[code]
		if !ok || !cfg.IsEnabled || amount < cfg.MinAmount {
			continue
		}
		filtered = append(filtered, item)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		ci := strings.ToUpper(strings.TrimSpace(filtered[i].PaymentMethod))
		cj := strings.ToUpper(strings.TrimSpace(filtered[j].PaymentMethod))
		return orderIdx[ci] < orderIdx[cj]
	})

	return filtered, true, nil
}

func (s *paymentService) validatePaymentMethodAllowed(ctx context.Context, paymentMethod string, amount int64) error {
	code := strings.ToUpper(strings.TrimSpace(paymentMethod))

	if s.configRepo != nil {
		configs, err := s.configRepo.ListPaymentMethodConfigs(ctx)
		if err != nil {
			return utils.NewAppError(http.StatusInternalServerError, "failed to load payment method configs", err)
		}
		if len(configs) > 0 {
			for _, c := range configs {
				if strings.ToUpper(strings.TrimSpace(c.Code)) == code {
					if !c.IsEnabled {
						return utils.NewAppError(http.StatusBadRequest, fmt.Sprintf("payment method %s is not enabled", paymentMethod), domain.ErrInvalidInput)
					}
					if amount < c.MinAmount {
						return utils.NewAppError(http.StatusBadRequest, fmt.Sprintf("payment method %s requires minimum amount %d", paymentMethod, c.MinAmount), domain.ErrInvalidInput)
					}
					return nil
				}
			}
			return utils.NewAppError(http.StatusBadRequest, fmt.Sprintf("payment method %s is not enabled", paymentMethod), domain.ErrInvalidInput)
		}
	}

	return nil
}
