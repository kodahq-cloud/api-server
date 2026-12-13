package ports

import (
	"context"
	"time"
)

// UserProvisioner is an optional product hook invoked after a new user registers.
// Product modules (e.g. koda_api, koda_db) implement this to provision default
// product resources without platform depending on product packages.
type UserProvisioner interface {
	ProvisionNewUser(ctx context.Context, userID, name, publicKey string) error
}

// SubscriptionHook is an optional product hook invoked by billing/invoice flows
// to verify product-scoped subjects and notify product clients of plan changes.
type SubscriptionHook interface {
	VerifySubjectAccess(ctx context.Context, subjectID, userID string) error
	OnSubscriptionChanged(ctx context.Context, userID, plan string, subscriptionEndAt *time.Time)
}
