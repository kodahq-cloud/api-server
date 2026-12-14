package domain

import "time"

// PaymentMethodConfig stores server-side visibility and minimum amount rules per Duitku method code.
type PaymentMethodConfig struct {
	Code      string    `db:"code" json:"code"`
	Name      string    `db:"name" json:"name"`
	IsEnabled bool      `db:"is_enabled" json:"is_enabled"`
	MinAmount int64     `db:"min_amount" json:"min_amount"`
	SortOrder int       `db:"sort_order" json:"sort_order"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// AdminPaymentMethodItem represents a Duitku payment method enriched with active status for admin listing.
type AdminPaymentMethodItem struct {
	PaymentMethod string `json:"payment_method"`
	PaymentName   string `json:"payment_name"`
	PaymentImage  string `json:"payment_image"`
	TotalFee      string `json:"total_fee"`
	IsActive      bool   `json:"is_active"`
}

// SetActivePaymentsRequest updates which payment method codes are active.
type SetActivePaymentsRequest struct {
	Codes []string `json:"codes"`
}

// PaymentFeeItem represents a payment method channel returned by Duitku
type PaymentFeeItem struct {
	PaymentMethod string `json:"paymentMethod"`
	PaymentName   string `json:"paymentName"`
	PaymentImage  string `json:"paymentImage"`
	TotalFee      string `json:"totalFee"`
}

// PaymentMethodResponse represents the response received from Duitku's getPaymentMethod API
type PaymentMethodResponse struct {
	ResponseCode    string           `json:"responseCode"`
	ResponseMessage string           `json:"responseMessage"`
	PaymentFee      []PaymentFeeItem `json:"paymentFee"`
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
