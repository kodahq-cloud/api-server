package grpc

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type FeedbackHandler struct {
	pb.UnimplementedFeedbackServiceServer
	feedbackService ports.FeedbackService
}

func NewFeedbackHandler(feedbackService ports.FeedbackService) *FeedbackHandler {
	return &FeedbackHandler{
		feedbackService: feedbackService,
	}
}

func domainFeedbackMessageToPB(m *domain.FeedbackMessage) *pb.FeedbackMessage {
	if m == nil {
		return nil
	}
	return &pb.FeedbackMessage{
		Id:         m.ID,
		FeedbackId: m.FeedbackID,
		SenderType: m.SenderType,
		SenderId:   m.SenderID,
		SenderName: m.SenderName,
		Message:    m.Message,
		CreatedAt:  m.CreatedAt.Format(time.RFC3339Nano),
	}
}

func domainFeedbackToPB(f *domain.Feedback) *pb.Feedback {
	if f == nil {
		return nil
	}
	msgs := make([]*pb.FeedbackMessage, len(f.Messages))
	for i := range f.Messages {
		msgs[i] = domainFeedbackMessageToPB(&f.Messages[i])
	}
	return &pb.Feedback{
		Id:           f.ID,
		UserId:       f.UserID,
		Subject:      f.Subject,
		Status:       f.Status,
		Os:           f.OS,
		OsVersion:    f.OSVersion,
		LinuxDistro:  f.LinuxDistro,
		HardwareInfo: f.HardwareInfo,
		AppVersion:   f.AppVersion,
		CreatedAt:    f.CreatedAt.Format(time.RFC3339Nano),
		UpdatedAt:    f.UpdatedAt.Format(time.RFC3339Nano),
		LastMessage:  f.LastMessage,
		MessageCount: int32(f.MessageCount),
		Messages:     msgs,
	}
}

func (h *FeedbackHandler) CreateFeedback(ctx context.Context, req *pb.CreateFeedbackRequest) (*pb.CreateFeedbackResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	res, err := h.feedbackService.CreateFeedback(ctx, payload.UserID, domain.CreateFeedbackRequest{
		Subject:      req.GetSubject(),
		Message:      req.GetMessage(),
		OS:           req.GetOs(),
		OSVersion:    req.GetOsVersion(),
		LinuxDistro:  req.GetLinuxDistro(),
		HardwareInfo: req.GetHardwareInfo(),
		AppVersion:   req.GetAppVersion(),
	})
	if err != nil {
		return nil, mapFeedbackError(err)
	}

	return &pb.CreateFeedbackResponse{
		Feedback: domainFeedbackToPB(res),
	}, nil
}

func (h *FeedbackHandler) ListMyFeedbacks(ctx context.Context, req *pb.ListMyFeedbacksRequest) (*pb.ListMyFeedbacksResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	res, err := h.feedbackService.ListUserFeedbacks(ctx, payload.UserID, domain.FeedbackListFilter{
		Status: req.GetStatus(),
		Page:   int(req.GetPage()),
		Limit:  int(req.GetLimit()),
	})
	if err != nil {
		return nil, mapFeedbackError(err)
	}

	items := make([]*pb.Feedback, len(res.Feedbacks))
	for i := range res.Feedbacks {
		items[i] = domainFeedbackToPB(&res.Feedbacks[i])
	}

	return &pb.ListMyFeedbacksResponse{
		Feedbacks:  items,
		Total:      res.Total,
		Page:       int32(res.Page),
		Limit:      int32(res.Limit),
		TotalPages: int32(res.TotalPages),
	}, nil
}

func (h *FeedbackHandler) GetFeedbackDetail(ctx context.Context, req *pb.GetFeedbackDetailRequest) (*pb.GetFeedbackDetailResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	res, err := h.feedbackService.GetUserFeedbackDetail(ctx, payload.UserID, req.GetFeedbackId())
	if err != nil {
		return nil, mapFeedbackError(err)
	}

	return &pb.GetFeedbackDetailResponse{
		Feedback: domainFeedbackToPB(res),
	}, nil
}

func (h *FeedbackHandler) ReplyFeedback(ctx context.Context, req *pb.ReplyFeedbackRequest) (*pb.ReplyFeedbackResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	msg, feedback, err := h.feedbackService.ReplyUserFeedback(ctx, payload.UserID, req.GetFeedbackId(), req.GetMessage())
	if err != nil {
		return nil, mapFeedbackError(err)
	}

	return &pb.ReplyFeedbackResponse{
		Message:  domainFeedbackMessageToPB(msg),
		Feedback: domainFeedbackToPB(feedback),
	}, nil
}

func mapFeedbackError(err error) error {
	var appErr *utils.AppError
	if errors.As(err, &appErr) {
		switch appErr.Code {
		case http.StatusBadRequest:
			return status.Error(codes.InvalidArgument, appErr.Message)
		case http.StatusUnauthorized:
			return status.Error(codes.Unauthenticated, appErr.Message)
		case http.StatusForbidden:
			return status.Error(codes.PermissionDenied, appErr.Message)
		case http.StatusNotFound:
			return status.Error(codes.NotFound, appErr.Message)
		}
	}
	return toStatusError(err)
}
