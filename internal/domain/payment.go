package domain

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
	ItemDetails     []DuitkuItemDetail `json:"itemDetails,omitempty"`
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
