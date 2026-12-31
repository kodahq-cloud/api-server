package grpc

import (
	"fmt"
	"testing"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestToStatusError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code codes.Code
	}{
		{"expired", domain.ErrWorkspaceExpired, codes.FailedPrecondition},
		{"wrapped expired", fmt.Errorf("wrap: %w", domain.ErrWorkspaceExpired), codes.FailedPrecondition},
		{"workspace not found", domain.ErrWorkspaceNotFound, codes.NotFound},
		{"unauthorized", domain.ErrUnauthorized, codes.PermissionDenied},
		{"other", fmt.Errorf("boom"), codes.Internal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := status.Code(toStatusError(tc.err)); got != tc.code {
				t.Fatalf("expected %v, got %v", tc.code, got)
			}
		})
	}
}
