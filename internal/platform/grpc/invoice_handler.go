package grpc

import (
	"context"
	"fmt"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	pb "github.com/kodahq-cloud/proto/gen/go/platform/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type InvoiceHandler struct {
	pb.UnimplementedInvoiceServiceServer
	invoiceService ports.InvoiceService
	paymentService ports.PaymentService
	voucherService ports.VoucherService
	userRepo       ports.UserRepository
}

func NewInvoiceHandler(
	invoiceService ports.InvoiceService,
	paymentService ports.PaymentService,
	voucherService ports.VoucherService,
	userRepo ports.UserRepository,
) *InvoiceHandler {
	return &InvoiceHandler{
		invoiceService: invoiceService,
		paymentService: paymentService,
		voucherService: voucherService,
		userRepo:       userRepo,
	}
}

func (h *InvoiceHandler) CreateInvoice(ctx context.Context, req *pb.CreateInvoiceRequest) (*pb.CreateInvoiceResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var invType domain.InvoiceType
	switch req.GetType() {
	case pb.InvoiceType_INVOICE_TYPE_SUBSCRIPTION:
		invType = domain.InvoiceTypeSubscription
	case pb.InvoiceType_INVOICE_TYPE_RENEWAL:
		invType = domain.InvoiceTypeRenewal
	case pb.InvoiceType_INVOICE_TYPE_ADDON:
		invType = domain.InvoiceTypeAddon
	default:
		invType = domain.InvoiceTypeSubscription
	}

	inv, err := h.invoiceService.CreateInvoice(ctx, req.GetWorkspaceId(), payload.UserID, ports.CreateInvoiceRequest{
		Type:          invType,
		PlanID:        req.GetPlanId(),
		PlanPricingID: req.GetPlanPricingId(),
		Product:       req.GetProduct(),
		Products:      req.GetProducts(),
		Seats:         int(req.GetSeats()),
		Price:         req.GetPrice(),
		PaymentMethod: req.GetPaymentMethod(),
		VoucherCode:   req.GetVoucherCode(),
	})
	if err != nil {
		return nil, toStatusError(err)
	}

	return &pb.CreateInvoiceResponse{
		Invoice: domainInvoiceToPB(inv),
	}, nil
}

func (h *InvoiceHandler) GetInvoice(ctx context.Context, req *pb.GetInvoiceRequest) (*pb.GetInvoiceResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	inv, err := h.invoiceService.GetInvoiceByID(ctx, req.GetInvoiceId(), payload.UserID)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "%v", err)
	}

	return &pb.GetInvoiceResponse{
		Invoice: domainInvoiceToPB(inv),
	}, nil
}

func (h *InvoiceHandler) ListInvoices(ctx context.Context, req *pb.ListInvoicesRequest) (*pb.ListInvoicesResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	filter := ports.ListInvoicesFilter{
		WorkspaceID: req.GetWorkspaceId(),
		Status:      req.GetStatus(),
		Statuses:    req.GetStatuses(),
		Search:      req.GetSearch(),
		Product:     req.GetProduct(),
		Page:        int(req.GetPage()),
		Limit:       int(req.GetLimit()),
	}

	result, err := h.invoiceService.ListWorkspaceInvoices(ctx, req.GetWorkspaceId(), payload.UserID, filter)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}

	var pbInvoices []*pb.Invoice
	for _, inv := range result.Invoices {
		pbInvoices = append(pbInvoices, domainInvoiceToPB(inv))
	}

	return &pb.ListInvoicesResponse{
		Invoices:   pbInvoices,
		Total:      int32(result.Total),
		Page:       int32(result.Page),
		Limit:      int32(result.Limit),
		TotalPages: int32(result.TotalPages),
	}, nil
}

func (h *InvoiceHandler) CancelInvoice(ctx context.Context, req *pb.CancelInvoiceRequest) (*pb.CancelInvoiceResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	inv, err := h.invoiceService.CancelInvoice(ctx, req.GetInvoiceId(), payload.UserID)
	if err != nil {
		return nil, toStatusError(err)
	}

	return &pb.CancelInvoiceResponse{
		Invoice: domainInvoiceToPB(inv),
	}, nil
}

func (h *InvoiceHandler) GetPlans(ctx context.Context, req *pb.GetPlansRequest) (*pb.GetPlansResponse, error) {
	plans, err := h.invoiceService.GetPlans(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}

	reqProduct := strings.TrimSpace(req.GetProduct())
	filterProduct := ""
	if reqProduct != "" && !strings.EqualFold(reqProduct, "all") {
		filterProduct = domain.NormalizeProduct(reqProduct)
	} else if reqProduct == "" {
		filterProduct = domain.ProductAPI
	}

	var pbPlans []*pb.Plan
	for _, p := range plans {
		if p == nil {
			continue
		}
		if filterProduct != "" && !domain.HasProduct(p.Products, p.Product, filterProduct) {
			continue
		}
		planProducts := domain.NormalizeProducts(p.Products, p.Product)
		pbPricings := make([]*pb.PlanPricing, 0, len(p.Pricings))
		for _, pr := range p.Pricings {
			pbPricings = append(pbPricings, &pb.PlanPricing{
				Id:                     pr.ID,
				PlanId:                 pr.PlanID,
				BillingPeriod:          pr.BillingPeriod,
				DurationDays:           int32(pr.DurationDays),
				OriginalPricePerSeat:   pr.OriginalPricePerSeat,
				DiscountedPricePerSeat: pr.DiscountedPricePerSeat,
				DiscountPercentage:     pr.DiscountPercentage,
				Currency:               pr.Currency,
			})
		}
		pbPlans = append(pbPlans, &pb.Plan{
			Id:            p.ID,
			Name:          p.Name,
			Type:          p.Type,
			MinSeats:      int32(p.MinSeats),
			MaxSeats:      int32(p.MaxSeats),
			IncludedSeats: int32(p.IncludedSeats),
			Features:      p.Features,
			Pricings:      pbPricings,
			Product:       planProducts[0],
			Products:      planProducts,
		})
	}

	return &pb.GetPlansResponse{
		Plans: pbPlans,
	}, nil
}

func (h *InvoiceHandler) GetPaymentMethods(ctx context.Context, req *pb.GetPaymentMethodsRequest) (*pb.GetPaymentMethodsResponse, error) {
	if h.paymentService == nil {
		return nil, status.Errorf(codes.Unavailable, "payment service unavailable")
	}

	resp, err := h.paymentService.GetPaymentMethods(ctx, req.GetAmount())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get payment methods: %v", err)
	}

	var pbFees []*pb.PaymentFeeItem
	for _, fee := range resp.PaymentFee {
		pbFees = append(pbFees, &pb.PaymentFeeItem{
			PaymentMethod:  fee.PaymentMethod,
			PaymentName:    fee.PaymentName,
			PaymentImage:   fee.PaymentImage,
			TotalFee:       fee.TotalFee,
			GroupId:        fee.GroupID,
			GroupName:      fee.GroupName,
			GroupSortOrder: int32(fee.GroupSortOrder),
			SortOrder:      int32(fee.SortOrder),
			MinAmount:      fee.MinAmount,
			Provider:       fee.Provider,
		})
	}

	var pbGroups []*pb.PaymentMethodGroupItem
	for _, grp := range resp.Groups {
		grpMethods := make([]*pb.PaymentFeeItem, 0, len(grp.Methods))
		for _, fee := range grp.Methods {
			grpMethods = append(grpMethods, &pb.PaymentFeeItem{
				PaymentMethod:  fee.PaymentMethod,
				PaymentName:    fee.PaymentName,
				PaymentImage:   fee.PaymentImage,
				TotalFee:       fee.TotalFee,
				GroupId:        fee.GroupID,
				GroupName:      fee.GroupName,
				GroupSortOrder: int32(fee.GroupSortOrder),
				SortOrder:      int32(fee.SortOrder),
				MinAmount:      fee.MinAmount,
				Provider:       fee.Provider,
			})
		}
		pbGroups = append(pbGroups, &pb.PaymentMethodGroupItem{
			Id:        grp.ID,
			Name:      grp.Name,
			SortOrder: int32(grp.SortOrder),
			Methods:   grpMethods,
		})
	}

	return &pb.GetPaymentMethodsResponse{
		PaymentFee:      pbFees,
		ResponseCode:    resp.ResponseCode,
		ResponseMessage: resp.ResponseMessage,
		Groups:          pbGroups,
		Status:          resp.Status,
	}, nil
}

func (h *InvoiceHandler) CreatePaymentTransaction(ctx context.Context, req *pb.CreatePaymentTransactionRequest) (*pb.CreatePaymentTransactionResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	if h.paymentService == nil {
		return nil, status.Errorf(codes.Unavailable, "payment service unavailable")
	}

	// 1. Get Invoice
	inv, err := h.invoiceService.GetInvoiceByID(ctx, req.GetInvoiceId(), payload.UserID)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "invoice not found: %v", err)
	}

	if inv.Status == domain.InvoiceStatusPaid {
		return nil, status.Errorf(codes.AlreadyExists, "invoice already paid")
	}

	// 2. Get User info for customer details
	user, err := h.userRepo.FindByID(ctx, payload.UserID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get user: %v", err)
	}

	customerName := user.Name
	if customerName == "" {
		customerName = "Koda API Customer"
	}

	productDetails := fmt.Sprintf("Koda API %s Subscription (%d Seats)", string(inv.Type), inv.Seats)
	paymentAmount := int64(inv.TotalAmount)
	if paymentAmount <= 0 {
		paymentAmount = 10000
	}

	firstName, lastName := customerName, ""
	if parts := strings.Fields(customerName); len(parts) > 1 {
		firstName, lastName = parts[0], strings.Join(parts[1:], " ")
	}

	txReq := domain.PaymentTransactionRequest{
		FirstName:       firstName,
		LastName:        lastName,
		PaymentAmount:   paymentAmount,
		PaymentMethod:   req.GetPaymentMethod(),
		MerchantOrderID: inv.ID,
		ProductDetails:  productDetails,
		Email:           user.Email,
		CustomerName:    customerName,
		ItemDetails: []domain.PaymentItemDetail{
			{
				Name:     productDetails,
				Price:    paymentAmount,
				Quantity: 1,
			},
		},
	}

	txResp, err := h.paymentService.CreateTransaction(ctx, txReq)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create payment transaction: %v", err)
	}

	return &pb.CreatePaymentTransactionResponse{
		Reference:     txResp.Reference,
		PaymentUrl:    txResp.PaymentURL,
		VaNumber:      txResp.VANumber,
		QrString:      txResp.QRString,
		Amount:        txResp.Amount,
		StatusCode:    txResp.StatusCode,
		StatusMessage: txResp.StatusMessage,
		Provider:      txResp.Provider,
		Status:        txResp.Status,
	}, nil
}

func (h *InvoiceHandler) CheckPaymentStatus(ctx context.Context, req *pb.CheckPaymentStatusRequest) (*pb.CheckPaymentStatusResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	if h.paymentService == nil {
		return nil, status.Errorf(codes.Unavailable, "payment service unavailable")
	}

	inv, err := h.invoiceService.GetInvoiceByID(ctx, req.GetInvoiceId(), payload.UserID)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "invoice not found: %v", err)
	}

	if inv.Status == domain.InvoiceStatusPaid {
		return &pb.CheckPaymentStatusResponse{
			InvoiceId:     inv.ID,
			Status:        "PAID",
			Amount:        fmt.Sprintf("%.0f", inv.TotalAmount),
			StatusCode:    "00",
			StatusMessage: "SUCCESS",
			IsPaid:        true,
		}, nil
	}

	// Check status with configured payment gateway
	statusResp, err := h.paymentService.CheckPaymentStatus(ctx, inv.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to check status with payment gateway: %v", err)
	}

	isPaid := statusResp.IsPaid
	if isPaid {
		_, err := h.invoiceService.PayInvoice(ctx, inv.ID, payload.UserID, inv.PaymentMethod)
		if err != nil {
			// Try by callback if permission error
			_, _ = h.invoiceService.PayInvoiceByCallback(ctx, inv.ID, inv.PaymentMethod)
		}
	}

	return &pb.CheckPaymentStatusResponse{
		InvoiceId:     inv.ID,
		Status:        statusResp.Status,
		Amount:        statusResp.Amount,
		StatusCode:    statusResp.StatusCode,
		StatusMessage: statusResp.StatusMessage,
		IsPaid:        isPaid,
		Provider:      statusResp.Provider,
	}, nil
}

func domainInvoiceToPB(inv *domain.Invoice) *pb.Invoice {
	if inv == nil {
		return nil
	}

	var invType pb.InvoiceType
	switch inv.Type {
	case domain.InvoiceTypeSubscription:
		invType = pb.InvoiceType_INVOICE_TYPE_SUBSCRIPTION
	case domain.InvoiceTypeRenewal:
		invType = pb.InvoiceType_INVOICE_TYPE_RENEWAL
	case domain.InvoiceTypeAddon:
		invType = pb.InvoiceType_INVOICE_TYPE_ADDON
	}

	var invStatus pb.InvoiceStatus
	switch inv.Status {
	case domain.InvoiceStatusPending:
		invStatus = pb.InvoiceStatus_INVOICE_STATUS_PENDING
	case domain.InvoiceStatusPaid:
		invStatus = pb.InvoiceStatus_INVOICE_STATUS_PAID
	case domain.InvoiceStatusFailed:
		invStatus = pb.InvoiceStatus_INVOICE_STATUS_CANCELLED
	case domain.InvoiceStatusCancelled:
		invStatus = pb.InvoiceStatus_INVOICE_STATUS_CANCELLED
	default:
		invStatus = pb.InvoiceStatus_INVOICE_STATUS_PENDING
	}

	var pStart, pEnd, paidAt string
	if inv.PeriodStart != nil {
		pStart = inv.PeriodStart.Format("2006-01-02T15:04:05Z07:00")
	}
	if inv.PeriodEnd != nil {
		pEnd = inv.PeriodEnd.Format("2006-01-02T15:04:05Z07:00")
	}
	if inv.PaidAt != nil {
		paidAt = inv.PaidAt.Format("2006-01-02T15:04:05Z07:00")
	}

	wsID := ""
	if inv.WorkspaceID != nil {
		wsID = *inv.WorkspaceID
	}

	invProducts := domain.NormalizeProducts(inv.Products, inv.Product)
	return &pb.Invoice{
		Id:             inv.ID,
		UserId:         inv.UserID,
		WorkspaceId:    wsID,
		PlanId:         inv.PlanID,
		PlanPricingId:  inv.PlanPricingID,
		BillingPeriod:  inv.BillingPeriod,
		Product:        invProducts[0],
		Products:       invProducts,
		Type:           invType,
		Amount:         int64(inv.TotalAmount),
		Price:          inv.Price,
		Seats:          int32(inv.Seats),
		PeriodStart:    pStart,
		PeriodEnd:      pEnd,
		Status:         invStatus,
		PaymentMethod:  inv.PaymentMethod,
		VoucherCode:    inv.VoucherCode,
		DiscountAmount: inv.DiscountAmount,
		PaidAt:         paidAt,
		CreatedAt:      inv.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:      inv.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *InvoiceHandler) ValidateVoucher(ctx context.Context, req *pb.ValidateVoucherRequest) (*pb.ValidateVoucherResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	if h.voucherService == nil {
		return &pb.ValidateVoucherResponse{
			Valid:   false,
			Message: "Voucher service is unavailable",
		}, nil
	}

	res, err := h.voucherService.ValidateVoucher(ctx, req.GetCode(), req.GetPlanId(), req.GetPlanPricingId(), payload.UserID)
	if err != nil {
		return nil, toStatusError(err)
	}

	return &pb.ValidateVoucherResponse{
		Valid:          res.Valid,
		Message:        res.Message,
		VoucherId:      res.VoucherID,
		Code:           res.Code,
		Description:    res.Description,
		DiscountType:   string(res.DiscountType),
		DiscountValue:  res.DiscountValue,
		OriginalAmount: res.OriginalAmount,
		DiscountAmount: res.DiscountAmount,
		FinalAmount:    res.FinalAmount,
		TrialDays:      int32(res.TrialDays),
	}, nil
}
