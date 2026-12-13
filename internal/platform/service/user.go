package service

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

type userService struct {
	repo ports.UserRepository
}

func NewUserService(repo ports.UserRepository) ports.UserService {
	return &userService{
		repo: repo,
	}
}

func (s *userService) GetUserByID(ctx context.Context, id string) (*domain.UserResponse, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, domain.ErrInvalidInput
	}

	user, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to retrieve user", err)
	}

	return user.ToResponse(), nil
}

func (s *userService) LookupByEmail(ctx context.Context, email string) (*domain.UserResponse, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, domain.ErrInvalidInput
	}

	user, err := s.repo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to lookup user by email", err)
	}

	return user.ToResponse(), nil
}

func (s *userService) ListUsers(ctx context.Context, page, limit int) ([]*domain.UserResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	offset := (page - 1) * limit

	users, err := s.repo.List(ctx, limit, offset)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list users", err)
	}

	responses := make([]*domain.UserResponse, 0, len(users))
	for _, u := range users {
		responses = append(responses, u.ToResponse())
	}

	return responses, nil
}
