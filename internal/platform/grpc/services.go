package grpc

import (
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"google.golang.org/grpc"
)

// Deps are the gRPC handlers of the global platform module.
type Deps struct {
	AuthHandler     *AuthHandler
	InvoiceHandler  *InvoiceHandler
	ReleaseHandler  *ReleaseHandler
	FeedbackHandler *FeedbackHandler
}

// RegisterServices registers global platform gRPC services
// (auth, invoice/billing, releases, feedback).
func RegisterServices(srv *grpc.Server, d Deps) {
	pb.RegisterAuthServiceServer(srv, d.AuthHandler)
	pb.RegisterInvoiceServiceServer(srv, d.InvoiceHandler)
	pb.RegisterReleaseServiceServer(srv, d.ReleaseHandler)
	if d.FeedbackHandler != nil {
		pb.RegisterFeedbackServiceServer(srv, d.FeedbackHandler)
	}
}
