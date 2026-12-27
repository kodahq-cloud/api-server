package service

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/rs/zerolog/log"
)

type paymentService struct {
	cfg           *config.Config
	httpClient    *http.Client
	configRepo    ports.PaymentMethodConfigRepository
	gateways      []ports.PaymentGateway
	gatewayByName map[string]ports.PaymentGateway
}

func NewPaymentService(cfg *config.Config, configRepo ports.PaymentMethodConfigRepository) ports.PaymentService {
	httpClient := utils.NewOutboundHTTPClient(15 * time.Second)
	return NewPaymentServiceWithGateways(cfg, configRepo, NewDuitkuGateway(cfg, httpClient))
}

func NewPaymentServiceWithClient(cfg *config.Config, httpClient *http.Client, configRepo ...ports.PaymentMethodConfigRepository) ports.PaymentService {
	if httpClient == nil {
		httpClient = utils.NewOutboundHTTPClient(15 * time.Second)
	}
	var repo ports.PaymentMethodConfigRepository
	if len(configRepo) > 0 {
		repo = configRepo[0]
	}
	return NewPaymentServiceWithGateways(cfg, repo, NewDuitkuGateway(cfg, httpClient))
}

// NewPaymentServiceWithGateways creates a PaymentService with one or more payment gateways (e.g. Duitku + Midtrans).
func NewPaymentServiceWithGateways(cfg *config.Config, configRepo ports.PaymentMethodConfigRepository, gateways ...ports.PaymentGateway) ports.PaymentService {
	gwMap := make(map[string]ports.PaymentGateway, len(gateways))
	gwList := make([]ports.PaymentGateway, 0, len(gateways))
	for _, gw := range gateways {
		if gw == nil {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(gw.Provider()))
		if name == "" {
			continue
		}
		if _, exists := gwMap[name]; !exists {
			gwMap[name] = gw
			gwList = append(gwList, gw)
		}
	}
	return &paymentService{
		cfg:           cfg,
		httpClient:    utils.NewOutboundHTTPClient(15 * time.Second),
		configRepo:    configRepo,
		gateways:      gwList,
		gatewayByName: gwMap,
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

type duitkuInquiryPayload struct {
	MerchantCode    string                      `json:"merchantCode"`
	PaymentAmount   int64                       `json:"paymentAmount"`
	PaymentMethod   string                      `json:"paymentMethod"`
	MerchantOrderID string                      `json:"merchantOrderId"`
	ProductDetails  string                      `json:"productDetails"`
	Email           string                      `json:"email"`
	PhoneNumber     string                      `json:"phoneNumber,omitempty"`
	CustomerVaName  string                      `json:"customerVaName"`
	CallbackURL     string                      `json:"callbackUrl"`
	ReturnURL       string                      `json:"returnUrl"`
	Signature       string                      `json:"signature"`
	ExpiryPeriod    int                         `json:"expiryPeriod,omitempty"`
	ItemDetails     []domain.DuitkuItemDetail   `json:"itemDetails,omitempty"`
	CustomerDetail  domain.DuitkuCustomerDetail `json:"customerDetail"`
}

type duitkuStatusReq struct {
	MerchantCode    string `json:"merchantCode"`
	MerchantOrderID string `json:"merchantOrderId"`
	Signature       string `json:"signature"`
}

func (s *paymentService) fetchAllGatewayMethods(ctx context.Context, amount int64) ([]domain.PaymentFeeItem, error) {
	if len(s.gateways) == 0 {
		return nil, utils.NewAppError(http.StatusServiceUnavailable, "no payment gateway configured", nil)
	}

	var allItems []domain.PaymentFeeItem
	var lastErr error
	succeeded := 0

	for _, gw := range s.gateways {
		items, err := gw.GetPaymentMethods(ctx, amount)
		if err != nil {
			log.Warn().Err(err).Str("provider", gw.Provider()).Msg("Payment gateway GetPaymentMethods failed")
			lastErr = err
			continue
		}
		succeeded++
		for _, item := range items {
			if strings.TrimSpace(item.Provider) == "" {
				item.Provider = gw.Provider()
			}
			allItems = append(allItems, item)
		}
	}

	if succeeded == 0 && lastErr != nil {
		return nil, lastErr
	}
	return allItems, nil
}

func buildPaymentMethodGroups(items []domain.PaymentFeeItem) []domain.PaymentMethodGroupView {
	if len(items) == 0 {
		return []domain.PaymentMethodGroupView{}
	}

	byGroup := make(map[string]*domain.PaymentMethodGroupView)
	order := make([]string, 0)
	var ungrouped []domain.PaymentFeeItem

	for _, item := range items {
		gid := strings.TrimSpace(item.GroupID)
		if gid == "" {
			ungrouped = append(ungrouped, item)
			continue
		}
		grp, exists := byGroup[gid]
		if !exists {
			name := strings.TrimSpace(item.GroupName)
			if name == "" {
				name = "Other"
			}
			grp = &domain.PaymentMethodGroupView{
				ID:        gid,
				Name:      name,
				SortOrder: item.GroupSortOrder,
				Methods:   make([]domain.PaymentFeeItem, 0),
			}
			byGroup[gid] = grp
			order = append(order, gid)
		}
		grp.Methods = append(grp.Methods, item)
	}

	groups := make([]domain.PaymentMethodGroupView, 0, len(order)+1)
	for _, gid := range order {
		groups = append(groups, *byGroup[gid])
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].SortOrder != groups[j].SortOrder {
			return groups[i].SortOrder < groups[j].SortOrder
		}
		return groups[i].Name < groups[j].Name
	})

	if len(ungrouped) > 0 {
		groups = append(groups, domain.PaymentMethodGroupView{
			ID:        "other",
			Name:      "Other",
			SortOrder: 999999,
			Methods:   ungrouped,
		})
	}
	return groups
}

func (s *paymentService) GetPaymentMethods(ctx context.Context, amount int64) (*domain.PaymentMethodResponse, error) {
	if amount <= 0 {
		amount = 10000
	}

	rawItems, err := s.fetchAllGatewayMethods(ctx, amount)
	if err != nil {
		return nil, err
	}

	items := rawItems
	if filtered, applied, err := s.filterPaymentMethodsByDB(ctx, rawItems, amount); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load payment method configs", err)
	} else if applied {
		items = filtered
	}

	return &domain.PaymentMethodResponse{
		Status:          "ok",
		ResponseCode:    "00",
		ResponseMessage: "SUCCESS",
		Groups:          buildPaymentMethodGroups(items),
		PaymentFee:      items,
	}, nil
}

func (s *paymentService) resolveGatewayForMethod(ctx context.Context, paymentMethod, explicitProvider string) (ports.PaymentGateway, error) {
	provider := strings.ToLower(strings.TrimSpace(explicitProvider))
	if provider == "" && s.configRepo != nil {
		if configs, err := s.configRepo.ListPaymentMethodConfigs(ctx); err == nil {
			code := strings.ToUpper(strings.TrimSpace(paymentMethod))
			for _, c := range configs {
				if strings.ToUpper(strings.TrimSpace(c.Code)) == code && strings.TrimSpace(c.Provider) != "" {
					provider = strings.ToLower(strings.TrimSpace(c.Provider))
					break
				}
			}
		}
	}
	if provider != "" {
		if gw, ok := s.gatewayByName[provider]; ok {
			return gw, nil
		}
		return nil, utils.NewAppError(http.StatusBadRequest, fmt.Sprintf("payment gateway %q is not registered", provider), domain.ErrInvalidInput)
	}
	if len(s.gateways) > 0 {
		return s.gateways[0], nil
	}
	return nil, utils.NewAppError(http.StatusServiceUnavailable, "no payment gateway configured", nil)
}

func (s *paymentService) CreateTransaction(ctx context.Context, req domain.PaymentTransactionRequest) (*domain.PaymentTransactionResponse, error) {
	if req.PaymentAmount <= 0 || req.MerchantOrderID == "" || req.PaymentMethod == "" {
		return nil, domain.ErrInvalidInput
	}

	if err := s.validatePaymentMethodAllowed(ctx, req.PaymentMethod, req.PaymentAmount); err != nil {
		return nil, err
	}

	gw, err := s.resolveGatewayForMethod(ctx, req.PaymentMethod, req.Provider)
	if err != nil {
		return nil, err
	}

	resp, err := gw.CreateTransaction(ctx, req)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(resp.Provider) == "" {
		resp.Provider = gw.Provider()
	}
	return resp, nil
}

func (s *paymentService) RequestTransaction(ctx context.Context, req domain.DuitkuInquiryRequest) (*domain.DuitkuInquiryResponse, error) {
	items := make([]domain.PaymentItemDetail, 0, len(req.ItemDetails))
	for _, it := range req.ItemDetails {
		items = append(items, domain.PaymentItemDetail{
			Name:     it.Name,
			Price:    it.Price,
			Quantity: it.Quantity,
		})
	}
	resp, err := s.CreateTransaction(ctx, domain.PaymentTransactionRequest{
		PaymentAmount:   req.PaymentAmount,
		PaymentMethod:   req.PaymentMethod,
		MerchantOrderID: req.MerchantOrderID,
		ProductDetails:  req.ProductDetails,
		Email:           req.Email,
		PhoneNumber:     req.PhoneNumber,
		CustomerName:    req.CustomerVaName,
		FirstName:       req.FirstName,
		LastName:        req.LastName,
		ItemDetails:     items,
	})
	if err != nil {
		return nil, err
	}
	return &domain.DuitkuInquiryResponse{
		MerchantCode:  s.cfg.DuitkuMerchantCode,
		Reference:     resp.Reference,
		PaymentURL:    resp.PaymentURL,
		VANumber:      resp.VANumber,
		QRString:      resp.QRString,
		Amount:        resp.Amount,
		StatusCode:    resp.StatusCode,
		StatusMessage: resp.StatusMessage,
	}, nil
}

func (s *paymentService) CheckPaymentStatus(ctx context.Context, merchantOrderID string, provider ...string) (*domain.PaymentStatusResponse, error) {
	if merchantOrderID == "" {
		return nil, domain.ErrInvalidInput
	}

	var explicitProvider string
	if len(provider) > 0 {
		explicitProvider = strings.ToLower(strings.TrimSpace(provider[0]))
	}
	gw, err := s.resolveGatewayForMethod(ctx, "", explicitProvider)
	if err != nil {
		return nil, err
	}
	resp, err := gw.CheckTransactionStatus(ctx, merchantOrderID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(resp.Provider) == "" {
		resp.Provider = gw.Provider()
	}
	return resp, nil
}

func (s *paymentService) CheckTransactionStatus(ctx context.Context, merchantOrderID string) (*domain.DuitkuTransactionStatusResponse, error) {
	resp, err := s.CheckPaymentStatus(ctx, merchantOrderID, ProviderDuitku)
	if err != nil {
		return nil, err
	}
	return &domain.DuitkuTransactionStatusResponse{
		MerchantOrderID: resp.MerchantOrderID,
		Reference:       resp.Reference,
		Amount:          resp.Amount,
		Fee:             resp.Fee,
		StatusCode:      resp.StatusCode,
		StatusMessage:   resp.StatusMessage,
	}, nil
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
	gatewayItems, err := s.fetchAllGatewayMethods(ctx, amount)
	if err != nil {
		return nil, err
	}

	var configs []domain.PaymentMethodConfig
	var groups []domain.PaymentGroup
	if s.configRepo != nil {
		configs, err = s.configRepo.ListPaymentMethodConfigs(ctx)
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load payment method configs", err)
		}
		groups, err = s.configRepo.ListPaymentGroups(ctx)
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load payment groups", err)
		}
	}

	groupByID := make(map[string]domain.PaymentGroup, len(groups))
	for _, g := range groups {
		groupByID[g.ID] = g
	}

	byCode := make(map[string]domain.PaymentMethodConfig, len(configs))
	for _, c := range configs {
		byCode[strings.ToUpper(strings.TrimSpace(c.Code))] = c
	}

	items := make([]domain.AdminPaymentMethodItem, 0, len(gatewayItems))
	for _, fee := range gatewayItems {
		code := strings.ToUpper(strings.TrimSpace(fee.PaymentMethod))
		provider := strings.ToLower(strings.TrimSpace(fee.Provider))
		if provider == "" {
			provider = ProviderDuitku
		}
		isActive := true
		var minAmount int64
		var sortOrder int
		var groupID *string
		var groupName string

		if len(configs) > 0 {
			cfg, ok := byCode[code]
			isActive = ok && cfg.IsEnabled
			if ok {
				if strings.TrimSpace(cfg.Provider) != "" {
					provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
				}
				minAmount = cfg.MinAmount
				sortOrder = cfg.SortOrder
				if cfg.GroupID != nil && *cfg.GroupID != "" {
					if g, gOk := groupByID[*cfg.GroupID]; gOk {
						gid := g.ID
						groupID = &gid
						groupName = g.Name
					}
				}
			}
		}

		items = append(items, domain.AdminPaymentMethodItem{
			Provider:      provider,
			PaymentMethod: fee.PaymentMethod,
			PaymentName:   fee.PaymentName,
			PaymentImage:  fee.PaymentImage,
			TotalFee:      fee.TotalFee,
			IsActive:      isActive,
			MinAmount:     minAmount,
			SortOrder:     sortOrder,
			GroupID:       groupID,
			GroupName:     groupName,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		gi, gOkI := getGroupSortRank(items[i].GroupID, groupByID)
		gj, gOkJ := getGroupSortRank(items[j].GroupID, groupByID)
		if gOkI != gOkJ {
			return gOkI
		}
		if gi != gj {
			return gi < gj
		}
		if items[i].GroupName != items[j].GroupName {
			return items[i].GroupName < items[j].GroupName
		}
		if items[i].SortOrder != items[j].SortOrder {
			return items[i].SortOrder < items[j].SortOrder
		}
		return items[i].PaymentName < items[j].PaymentName
	})

	return items, nil
}

func getGroupSortRank(groupID *string, groupByID map[string]domain.PaymentGroup) (int, bool) {
	if groupID == nil || *groupID == "" {
		return 0, false
	}
	if g, ok := groupByID[*groupID]; ok {
		return g.SortOrder, true
	}
	return 0, false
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

	gatewayNames := make(map[string]string)
	gatewayProviders := make(map[string]string)
	if items, err := s.fetchAllGatewayMethods(ctx, 10000); err == nil {
		for _, item := range items {
			code := strings.ToUpper(strings.TrimSpace(item.PaymentMethod))
			gatewayNames[code] = item.PaymentName
			gatewayProviders[code] = item.Provider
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
			Provider:  ProviderDuitku,
			Name:      code,
			IsEnabled: true,
			SortOrder: i + 1,
		}
		if prev, ok := existingByCode[code]; ok {
			if prev.Name != "" {
				cfg.Name = prev.Name
			}
			if prev.Provider != "" {
				cfg.Provider = prev.Provider
			}
			cfg.MinAmount = prev.MinAmount
			cfg.GroupID = prev.GroupID
		}
		if name, ok := gatewayNames[code]; ok && name != "" {
			cfg.Name = name
		}
		if prov, ok := gatewayProviders[code]; ok && prov != "" {
			cfg.Provider = prov
		}
		if err := s.configRepo.UpsertPaymentMethodConfig(ctx, &cfg); err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to save active payment method", err)
		}
		result = append(result, cfg)
	}

	return result, nil
}

func (s *paymentService) SaveAdminPaymentMethodConfigs(ctx context.Context, items []domain.SavePaymentMethodConfigItem) ([]domain.AdminPaymentMethodItem, error) {
	if s.configRepo == nil {
		return nil, utils.NewAppError(http.StatusServiceUnavailable, "payment method config repository unavailable", nil)
	}
	if len(items) == 0 {
		return nil, utils.NewAppError(http.StatusBadRequest, "methods list cannot be empty", domain.ErrInvalidInput)
	}

	existingConfigs, err := s.configRepo.ListPaymentMethodConfigs(ctx)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load existing payment method configs", err)
	}
	existingByCode := make(map[string]domain.PaymentMethodConfig, len(existingConfigs))
	for _, c := range existingConfigs {
		existingByCode[strings.ToUpper(strings.TrimSpace(c.Code))] = c
	}

	for _, item := range items {
		code := strings.ToUpper(strings.TrimSpace(item.Code))
		if code == "" || item.MinAmount < 0 {
			return nil, utils.NewAppError(http.StatusBadRequest, "invalid payment method config", domain.ErrInvalidInput)
		}
		name := strings.TrimSpace(item.Name)
		provider := strings.ToLower(strings.TrimSpace(item.Provider))
		if prev, ok := existingByCode[code]; ok {
			if name == "" && prev.Name != "" {
				name = prev.Name
			}
			if provider == "" && prev.Provider != "" {
				provider = prev.Provider
			}
		}
		if name == "" {
			name = code
		}
		if provider == "" {
			provider = ProviderDuitku
		}
		var groupID *string
		if item.GroupID != nil && strings.TrimSpace(*item.GroupID) != "" {
			gid := strings.TrimSpace(*item.GroupID)
			groupID = &gid
		}

		cfg := domain.PaymentMethodConfig{
			Code:      code,
			Provider:  provider,
			Name:      name,
			IsEnabled: item.IsEnabled,
			MinAmount: item.MinAmount,
			SortOrder: item.SortOrder,
			GroupID:   groupID,
		}
		if err := s.configRepo.UpsertPaymentMethodConfig(ctx, &cfg); err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to save payment method config", err)
		}
	}

	return s.ListAdminPaymentMethods(ctx, 10000)
}

func (s *paymentService) ListPaymentGroups(ctx context.Context) ([]domain.PaymentGroup, error) {
	if s.configRepo == nil {
		return []domain.PaymentGroup{}, nil
	}
	groups, err := s.configRepo.ListPaymentGroups(ctx)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list payment groups", err)
	}
	return groups, nil
}

func (s *paymentService) CreatePaymentGroup(ctx context.Context, req domain.CreatePaymentGroupRequest) (*domain.PaymentGroup, error) {
	if s.configRepo == nil {
		return nil, utils.NewAppError(http.StatusServiceUnavailable, "payment method config repository unavailable", nil)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "group name is required", domain.ErrInvalidInput)
	}

	sortOrder := req.SortOrder
	if sortOrder <= 0 {
		existing, err := s.configRepo.ListPaymentGroups(ctx)
		if err == nil {
			sortOrder = len(existing) + 1
		} else {
			sortOrder = 1
		}
	}

	group := &domain.PaymentGroup{
		Name:      name,
		SortOrder: sortOrder,
	}
	if err := s.configRepo.CreatePaymentGroup(ctx, group); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create payment group", err)
	}
	return group, nil
}

func (s *paymentService) UpdatePaymentGroup(ctx context.Context, id string, req domain.UpdatePaymentGroupRequest) (*domain.PaymentGroup, error) {
	if s.configRepo == nil {
		return nil, utils.NewAppError(http.StatusServiceUnavailable, "payment method config repository unavailable", nil)
	}
	name := strings.TrimSpace(req.Name)
	if strings.TrimSpace(id) == "" || name == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "group id and name are required", domain.ErrInvalidInput)
	}

	existing, err := s.configRepo.GetPaymentGroupByID(ctx, id)
	if err != nil {
		if err == domain.ErrNotFound {
			return nil, utils.NewAppError(http.StatusNotFound, "payment group not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load payment group", err)
	}

	existing.Name = name
	if req.SortOrder > 0 {
		existing.SortOrder = req.SortOrder
	}
	if err := s.configRepo.UpdatePaymentGroup(ctx, existing); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update payment group", err)
	}
	return existing, nil
}

func (s *paymentService) DeletePaymentGroup(ctx context.Context, id string) error {
	if s.configRepo == nil {
		return utils.NewAppError(http.StatusServiceUnavailable, "payment method config repository unavailable", nil)
	}
	if strings.TrimSpace(id) == "" {
		return utils.NewAppError(http.StatusBadRequest, "group id is required", domain.ErrInvalidInput)
	}
	if err := s.configRepo.DeletePaymentGroup(ctx, id); err != nil {
		if err == domain.ErrNotFound {
			return utils.NewAppError(http.StatusNotFound, "payment group not found", err)
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete payment group", err)
	}
	return nil
}

func (s *paymentService) ReorderPaymentGroups(ctx context.Context, groupIDs []string) ([]domain.PaymentGroup, error) {
	if s.configRepo == nil {
		return nil, utils.NewAppError(http.StatusServiceUnavailable, "payment method config repository unavailable", nil)
	}
	if len(groupIDs) == 0 {
		return nil, utils.NewAppError(http.StatusBadRequest, "group_ids is required", domain.ErrInvalidInput)
	}
	if err := s.configRepo.ReorderPaymentGroups(ctx, groupIDs); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to reorder payment groups", err)
	}
	return s.ListPaymentGroups(ctx)
}

func (s *paymentService) SetGroupMinAmount(ctx context.Context, groupID string, minAmount int64) error {
	if s.configRepo == nil {
		return utils.NewAppError(http.StatusServiceUnavailable, "payment method config repository unavailable", nil)
	}
	if strings.TrimSpace(groupID) == "" || minAmount < 0 {
		return utils.NewAppError(http.StatusBadRequest, "invalid group id or min_amount", domain.ErrInvalidInput)
	}
	if _, err := s.configRepo.GetPaymentGroupByID(ctx, groupID); err != nil {
		if err == domain.ErrNotFound {
			return utils.NewAppError(http.StatusNotFound, "payment group not found", err)
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to verify payment group", err)
	}
	if err := s.configRepo.SetGroupMinAmount(ctx, groupID, minAmount); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to update group min amount", err)
	}
	return nil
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

	groups, err := s.configRepo.ListPaymentGroups(ctx)
	if err != nil {
		return nil, false, err
	}
	groupByID := make(map[string]domain.PaymentGroup, len(groups))
	for _, g := range groups {
		groupByID[g.ID] = g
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
		if strings.TrimSpace(cfg.Provider) != "" && strings.TrimSpace(item.Provider) != "" &&
			!strings.EqualFold(strings.TrimSpace(cfg.Provider), strings.TrimSpace(item.Provider)) {
			continue
		}
		item.MinAmount = cfg.MinAmount
		item.SortOrder = cfg.SortOrder
		if cfg.GroupID != nil && *cfg.GroupID != "" {
			if g, gOk := groupByID[*cfg.GroupID]; gOk {
				item.GroupID = g.ID
				item.GroupName = g.Name
				item.GroupSortOrder = g.SortOrder
			}
		}
		filtered = append(filtered, item)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		hasGroupI := filtered[i].GroupID != ""
		hasGroupJ := filtered[j].GroupID != ""
		if hasGroupI != hasGroupJ {
			return hasGroupI
		}
		if hasGroupI && hasGroupJ {
			if filtered[i].GroupSortOrder != filtered[j].GroupSortOrder {
				return filtered[i].GroupSortOrder < filtered[j].GroupSortOrder
			}
			if filtered[i].GroupName != filtered[j].GroupName {
				return filtered[i].GroupName < filtered[j].GroupName
			}
		}
		if filtered[i].SortOrder != filtered[j].SortOrder {
			return filtered[i].SortOrder < filtered[j].SortOrder
		}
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
