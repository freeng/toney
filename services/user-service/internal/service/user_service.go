package service

import (
	"context"

	"user_persona/internal/platform/phone"
	"user_persona/services/user-service/internal/domain"
	"user_persona/services/user-service/internal/repository"
)

type UserService struct {
	repo *repository.UserRepository
}

func NewUserService(repo *repository.UserRepository) *UserService {
	return &UserService{repo: repo}
}

func (s *UserService) Init(ctx context.Context, rawPhone string) (*domain.User, error) {
	normalized, err := phone.Normalize(rawPhone)
	if err != nil {
		return nil, err
	}

	return s.repo.GetOrCreate(ctx, normalized)
}

func (s *UserService) GetByID(ctx context.Context, userID int64) (*domain.User, error) {
	return s.repo.GetByID(ctx, userID)
}

func (s *UserService) GetByPhone(ctx context.Context, rawPhone string) (*domain.User, error) {
	normalized, err := phone.Normalize(rawPhone)
	if err != nil {
		return nil, err
	}

	return s.repo.GetByPhone(ctx, normalized)
}
