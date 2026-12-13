package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

// UserRepository defines driven/secondary port for user database storage
type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	Update(ctx context.Context, user *domain.User) error
	FindByID(ctx context.Context, id string) (*domain.User, error)
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	List(ctx context.Context, limit, offset int) ([]*domain.User, error)
}

// UserService defines driving/primary port for user business logic
type UserService interface {
	GetUserByID(ctx context.Context, id string) (*domain.UserResponse, error)
	LookupByEmail(ctx context.Context, email string) (*domain.UserResponse, error)
	ListUsers(ctx context.Context, page, limit int) ([]*domain.UserResponse, error)
}
