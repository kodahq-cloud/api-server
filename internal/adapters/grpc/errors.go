package grpc

import (
	"errors"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// toStatusError converts a service error into a gRPC status error.
// An expired workspace (read-only) maps to FailedPrecondition so clients can tell it apart from server failures.
func toStatusError(err error) error {
	if errors.Is(err, domain.ErrWorkspaceExpired) {
		return status.Error(codes.FailedPrecondition, domain.ErrWorkspaceExpired.Message)
	}
	return status.Errorf(codes.Internal, "%v", err)
}
