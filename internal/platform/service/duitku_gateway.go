package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/rs/zerolog/log"
)

const ProviderDuitku = "duitku"

type duitkuGateway struct {
	cfg        *config.Config
	httpClient *http.Client
}

func NewDuitkuGateway(cfg *config.Config, httpClient *http.Client) ports.PaymentGateway {
	if httpClient == nil {
		httpClient = utils.NewOutboundHTTPClient(15 * time.Second)
	}
	return &duitkuGateway{
		cfg:        cfg,
		httpClient: httpClient,
	}
}

func (g *duitkuGateway) Provider() string {
	return ProviderDuitku
}

func (g *duitkuGateway) IsConfigured() bool {
	return g.cfg != nil && strings.TrimSpace(g.cfg.DuitkuMerchantCode) != "" && strings.TrimSpace(g.cfg.DuitkuAPIKey) != ""
}

func (g *duitkuGateway) GetPaymentMethods(ctx context.Context, amount int64) ([]domain.PaymentFeeItem, error) {
	if amount <= 0 {
		amount = 10000
	}

	amountStr := fmt.Sprintf("%d", amount)
	datetime := time.Now().Format("2006-01-02 15:04:05")

	stringToSign := fmt.Sprintf("%s%s%s", g.cfg.DuitkuMerchantCode, amountStr, datetime)
	signature := generateHmacSha256(stringToSign, g.cfg.DuitkuAPIKey)

	reqBody := duitkuGetPaymentMethodReq{
		MerchantCode: g.cfg.DuitkuMerchantCode,
		Amount:       amountStr,
		Datetime:     datetime,
		Signature:    signature,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		log.Error().Err(err).Msg("Failed to serialize Duitku get payment method request")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to prepare payment request", err)
	}

	url := fmt.Sprintf("%s/webapi/api/merchant/paymentmethod/getpaymentmethod", g.cfg.DuitkuBaseURL())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("Failed to create HTTP request for Duitku")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create payment request", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.httpClient.Do(req)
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

	items := make([]domain.PaymentFeeItem, 0, len(paymentResp.PaymentFee))
	for _, item := range paymentResp.PaymentFee {
		item.Provider = ProviderDuitku
		items = append(items, item)
	}
	return items, nil
}

func (g *duitkuGateway) CreateTransaction(ctx context.Context, req domain.PaymentTransactionRequest) (*domain.PaymentTransactionResponse, error) {
	if req.PaymentAmount <= 0 || req.MerchantOrderID == "" || req.PaymentMethod == "" {
		return nil, domain.ErrInvalidInput
	}

	stringToSign := fmt.Sprintf("%s%s%d", g.cfg.DuitkuMerchantCode, req.MerchantOrderID, req.PaymentAmount)
	signature := generateHmacSha256(stringToSign, g.cfg.DuitkuAPIKey)

	callbackURL := g.cfg.DuitkuCallbackURL
	if callbackURL == "" {
		callbackURL = "https://api.kodahq.cloud/billing/duitku/callback"
	}

	returnURL := g.cfg.DuitkuReturnURL
	if returnURL == "" {
		returnURL = "https://kodahq.cloud/payment/return"
	}

	customerVaName := req.CustomerName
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

	itemDetails := make([]domain.DuitkuItemDetail, 0, len(req.ItemDetails))
	for _, item := range req.ItemDetails {
		itemDetails = append(itemDetails, domain.DuitkuItemDetail{
			Name:     item.Name,
			Price:    item.Price,
			Quantity: item.Quantity,
		})
	}

	payload := duitkuInquiryPayload{
		MerchantCode:    g.cfg.DuitkuMerchantCode,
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
		ExpiryPeriod:    1440,
		ItemDetails:     itemDetails,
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

	url := fmt.Sprintf("%s/webapi/api/merchant/v2/inquiry", g.cfg.DuitkuBaseURL())
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("Failed to create HTTP inquiry request for Duitku")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create inquiry request", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := g.httpClient.Do(httpReq)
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

	normalizedStatus := "pending"
	if inquiryResp.StatusCode != "" && inquiryResp.StatusCode != "00" && inquiryResp.StatusCode != "01" {
		normalizedStatus = "failed"
	}

	return &domain.PaymentTransactionResponse{
		Provider:      ProviderDuitku,
		Reference:     inquiryResp.Reference,
		PaymentURL:    inquiryResp.PaymentURL,
		VANumber:      inquiryResp.VANumber,
		QRString:      inquiryResp.QRString,
		Amount:        inquiryResp.Amount,
		Status:        normalizedStatus,
		StatusCode:    inquiryResp.StatusCode,
		StatusMessage: inquiryResp.StatusMessage,
	}, nil
}

func (g *duitkuGateway) CheckTransactionStatus(ctx context.Context, merchantOrderID string) (*domain.PaymentStatusResponse, error) {
	if merchantOrderID == "" {
		return nil, domain.ErrInvalidInput
	}

	stringToSign := fmt.Sprintf("%s%s", g.cfg.DuitkuMerchantCode, merchantOrderID)
	signature := generateHmacSha256(stringToSign, g.cfg.DuitkuAPIKey)

	payload := duitkuStatusReq{
		MerchantCode:    g.cfg.DuitkuMerchantCode,
		MerchantOrderID: merchantOrderID,
		Signature:       signature,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		log.Error().Err(err).Msg("Failed to serialize Duitku check transaction status request")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to prepare status request", err)
	}

	url := fmt.Sprintf("%s/webapi/api/merchant/transactionStatus", g.cfg.DuitkuBaseURL())
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("Failed to create HTTP status request for Duitku")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create status request", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := g.httpClient.Do(httpReq)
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

	isPaid := statusResp.StatusCode == "00"
	normalizedStatus := "pending"
	if isPaid {
		normalizedStatus = "paid"
	} else if statusResp.StatusCode == "02" {
		normalizedStatus = "failed"
	}

	return &domain.PaymentStatusResponse{
		Provider:        ProviderDuitku,
		MerchantOrderID: statusResp.MerchantOrderID,
		Reference:       statusResp.Reference,
		Amount:          statusResp.Amount,
		Fee:             statusResp.Fee,
		Status:          normalizedStatus,
		IsPaid:          isPaid,
		StatusCode:      statusResp.StatusCode,
		StatusMessage:   statusResp.StatusMessage,
	}, nil
}
