package grpc

import (
	"errors"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ToStatusError converts a service error into a gRPC status error.
func ToStatusError(err error) error {
	return toStatusError(err)
}

// toStatusError converts a service error into a gRPC status error.
// An expired workspace (read-only) maps to FailedPrecondition so clients can tell it apart from server failures.
func toStatusError(err error) error {
	switch {
	case errors.Is(err, domain.ErrWorkspaceExpired):
		return status.Error(codes.FailedPrecondition, domain.ErrWorkspaceExpired.Message)
	case errors.Is(err, domain.ErrUserSubscriptionExpired):
		return status.Error(codes.FailedPrecondition, domain.ErrUserSubscriptionExpired.Message)
	case errors.Is(err, domain.ErrProSubscriptionRequired):
		return status.Error(codes.FailedPrecondition, domain.ErrProSubscriptionRequired.Message)
	case errors.Is(err, domain.ErrCannotDeleteDefaultWS):
		return status.Error(codes.InvalidArgument, domain.ErrCannotDeleteDefaultWS.Message)
	case errors.Is(err, domain.ErrWorkspaceNotFound):
		return status.Error(codes.NotFound, domain.ErrWorkspaceNotFound.Message)
	case errors.Is(err, domain.ErrUnauthorized):
		return status.Error(codes.PermissionDenied, domain.ErrUnauthorized.Message)
	default:
		return status.Errorf(codes.Internal, "%v", err)
	}
}
