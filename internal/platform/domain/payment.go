package domain

import "time"

// PaymentGroup represents an admin-configured payment method group for sorting and batch minimum amounts.
type PaymentGroup struct {
	ID        string    `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	SortOrder int       `db:"sort_order" json:"sort_order"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// PaymentMethodConfig stores server-side visibility, provider, group, and minimum amount rules per method code.
type PaymentMethodConfig struct {
	Code      string    `db:"code" json:"code"`
	Provider  string    `db:"provider" json:"provider"`
	Name      string    `db:"name" json:"name"`
	IsEnabled bool      `db:"is_enabled" json:"is_enabled"`
	MinAmount int64     `db:"min_amount" json:"min_amount"`
	SortOrder int       `db:"sort_order" json:"sort_order"`
	GroupID   *string   `db:"group_id" json:"group_id,omitempty"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// AdminPaymentMethodItem represents a payment method enriched with provider, active status, group, sort order, and min amount for admin listing.
type AdminPaymentMethodItem struct {
	Provider      string  `json:"provider"`
	PaymentMethod string  `json:"payment_method"`
	PaymentName   string  `json:"payment_name"`
	PaymentImage  string  `json:"payment_image"`
	TotalFee      string  `json:"total_fee"`
	IsActive      bool    `json:"is_active"`
	MinAmount     int64   `json:"min_amount"`
	SortOrder     int     `json:"sort_order"`
	GroupID       *string `json:"group_id,omitempty"`
	GroupName     string  `json:"group_name,omitempty"`
}

// SetActivePaymentsRequest updates which payment method codes are active.
type SetActivePaymentsRequest struct {
	Codes []string `json:"codes"`
}

// SavePaymentMethodConfigItem represents a single payment method config update in a batch save.
type SavePaymentMethodConfigItem struct {
	Code      string  `json:"code"`
	Provider  string  `json:"provider"`
	Name      string  `json:"name"`
	IsEnabled bool    `json:"is_enabled"`
	MinAmount int64   `json:"min_amount"`
	SortOrder int     `json:"sort_order"`
	GroupID   *string `json:"group_id"`
}

// SavePaymentMethodConfigsRequest updates payment method configs in batch.
type SavePaymentMethodConfigsRequest struct {
	Methods []SavePaymentMethodConfigItem `json:"methods"`
}

// CreatePaymentGroupRequest creates a new payment group.
type CreatePaymentGroupRequest struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

// UpdatePaymentGroupRequest updates an existing payment group.
type UpdatePaymentGroupRequest struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

// ReorderPaymentGroupsRequest updates sort order of payment groups.
type ReorderPaymentGroupsRequest struct {
	GroupIDs []string `json:"group_ids"`
}

// SetGroupMinAmountRequest updates min_amount for all payment methods in a group.
type SetGroupMinAmountRequest struct {
	MinAmount int64 `json:"min_amount"`
}

// PaymentFeeItem represents a normalized payment method channel across any payment gateway.
type PaymentFeeItem struct {
	Provider       string `json:"provider"`
	PaymentMethod  string `json:"paymentMethod"`
	PaymentName    string `json:"paymentName"`
	PaymentImage   string `json:"paymentImage"`
	TotalFee       string `json:"totalFee"`
	GroupID        string `json:"groupId,omitempty"`
	GroupName      string `json:"groupName,omitempty"`
	GroupSortOrder int    `json:"groupSortOrder,omitempty"`
	SortOrder      int    `json:"sortOrder,omitempty"`
	MinAmount      int64  `json:"minAmount,omitempty"`
}

// PaymentMethodGroupView represents a pre-grouped set of payment methods in the standard response.
type PaymentMethodGroupView struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	SortOrder int              `json:"sortOrder"`
	Methods   []PaymentFeeItem `json:"methods"`
}

// PaymentMethodResponse represents the standardized gateway-agnostic response for available payment methods.
type PaymentMethodResponse struct {
	Status          string                   `json:"status"`
	ResponseCode    string                   `json:"responseCode"`
	ResponseMessage string                   `json:"responseMessage"`
	Groups          []PaymentMethodGroupView `json:"groups"`
	PaymentFee      []PaymentFeeItem         `json:"paymentFee"`
}

// PaymentItemDetail represents a line item in a gateway-agnostic payment transaction request.
type PaymentItemDetail struct {
	Name     string `json:"name"`
	Price    int64  `json:"price"`
	Quantity int    `json:"quantity"`
}

// PaymentTransactionRequest represents a gateway-agnostic transaction creation request.
type PaymentTransactionRequest struct {
	Provider        string              `json:"provider,omitempty"`
	PaymentAmount   int64               `json:"paymentAmount"`
	PaymentMethod   string              `json:"paymentMethod"`
	MerchantOrderID string              `json:"merchantOrderId"`
	ProductDetails  string              `json:"productDetails"`
	Email           string              `json:"email"`
	PhoneNumber     string              `json:"phoneNumber,omitempty"`
	CustomerName    string              `json:"customerName"`
	FirstName       string              `json:"firstName,omitempty"`
	LastName        string              `json:"lastName,omitempty"`
	ItemDetails     []PaymentItemDetail `json:"itemDetails,omitempty"`
}

// PaymentTransactionResponse represents a gateway-agnostic transaction creation response.
type PaymentTransactionResponse struct {
	Provider      string `json:"provider"`
	Reference     string `json:"reference"`
	PaymentURL    string `json:"paymentUrl"`
	VANumber      string `json:"vaNumber"`
	QRString      string `json:"qrString"`
	Amount        string `json:"amount"`
	Status        string `json:"status"` // "pending" | "paid" | "failed"
	StatusCode    string `json:"statusCode"`
	StatusMessage string `json:"statusMessage"`
}

// PaymentStatusResponse represents a gateway-agnostic transaction status response.
type PaymentStatusResponse struct {
	Provider        string `json:"provider"`
	MerchantOrderID string `json:"merchantOrderId"`
	Reference       string `json:"reference"`
	Amount          string `json:"amount"`
	Fee             string `json:"fee"`
	Status          string `json:"status"` // "pending" | "paid" | "failed" | "expired"
	IsPaid          bool   `json:"isPaid"`
	StatusCode      string `json:"statusCode"`
	StatusMessage   string `json:"statusMessage"`
}

// DuitkuItemDetail represents line item detail in Duitku inquiry
type DuitkuItemDetail struct {
	Name     string `json:"name"`
	Price    int64  `json:"price"`
	Quantity int    `json:"quantity"`
}

// DuitkuInquiryRequest represents the payload sent to Duitku v2 inquiry
type DuitkuInquiryRequest struct {
	PaymentAmount   int64              `json:"paymentAmount"`
	PaymentMethod   string             `json:"paymentMethod"`
	MerchantOrderID string             `json:"merchantOrderId"`
	ProductDetails  string             `json:"productDetails"`
	Email           string             `json:"email"`
	PhoneNumber     string             `json:"phoneNumber,omitempty"`
	CustomerVaName  string             `json:"customerVaName"`
	FirstName       string             `json:"firstName,omitempty"`
	LastName        string             `json:"lastName,omitempty"`
	ItemDetails     []DuitkuItemDetail `json:"itemDetails,omitempty"`
}

// DuitkuCustomerDetail is the customer block sent in Duitku v2 inquiry.
type DuitkuCustomerDetail struct {
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	Email       string `json:"email"`
	PhoneNumber string `json:"phoneNumber,omitempty"`
}

// DuitkuInquiryResponse represents the response from Duitku v2 inquiry
type DuitkuInquiryResponse struct {
	MerchantCode  string `json:"merchantCode"`
	Reference     string `json:"reference"`
	PaymentURL    string `json:"paymentUrl"`
	VANumber      string `json:"vaNumber"`
	QRString      string `json:"qrString"`
	Amount        string `json:"amount"`
	StatusCode    string `json:"statusCode"`
	StatusMessage string `json:"statusMessage"`
}

// DuitkuTransactionStatusResponse represents the response from Duitku transactionStatus API
type DuitkuTransactionStatusResponse struct {
	MerchantOrderID string `json:"merchantOrderId"`
	Reference       string `json:"reference"`
	Amount          string `json:"amount"`
	Fee             string `json:"fee"`
	StatusCode      string `json:"statusCode"`
	StatusMessage   string `json:"statusMessage"`
}

// DuitkuCallbackPayload represents the payload received via POST webhook from Duitku
type DuitkuCallbackPayload struct {
	MerchantCode    string `json:"merchantCode"`
	Amount          string `json:"amount"`
	MerchantOrderID string `json:"merchantOrderId"`
	Signature       string `json:"signature"`
	Reference       string `json:"reference"`
	ResultCode      string `json:"resultCode"`
	PaymentCode     string `json:"paymentCode"`
	AdditionalParam string `json:"additionalParam"`
}
