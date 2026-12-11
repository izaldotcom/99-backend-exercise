package service

import (
	"context"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/99-backend-exercise/user-service/internal/model"
	"github.com/99-backend-exercise/user-service/internal/repository"
)

const (
	maxPageSize   = 100
	maxNameLength = 255
)

// ErrUserNotFound re-exports the repository not-found sentinel error.
var ErrUserNotFound = repository.ErrUserNotFound

// ValidationError carries one or more client input validation errors.
type ValidationError struct {
	Errors []string
}

func (e *ValidationError) Error() string {
	return strings.Join(e.Errors, "; ")
}

// UserService defines business operations for managing users.
type UserService interface {
	GetUsers(ctx context.Context, pageNum, pageSize int) ([]model.User, error)
	GetUserByID(ctx context.Context, id int64) (*model.User, error)
	CreateUser(ctx context.Context, name string) (*model.User, error)
}

type userService struct {
	repo repository.UserRepository
	now  func() time.Time
}

// NewUserService constructs a UserService backed by the provided repository.
func NewUserService(repo repository.UserRepository) UserService {
	return &userService{
		repo: repo,
		now:  time.Now,
	}
}

func (s *userService) GetUsers(ctx context.Context, pageNum, pageSize int) ([]model.User, error) {
	var errs []string
	if pageNum < 1 {
		errs = append(errs, "invalid page_num")
	}
	if pageSize < 1 || pageSize > maxPageSize {
		errs = append(errs, "invalid page_size")
	}
	if pageNum >= 1 && pageSize >= 1 && pageSize <= maxPageSize && pageNum-1 > math.MaxInt/pageSize {
		errs = append(errs, "invalid page_num")
	}
	if len(errs) > 0 {
		return nil, &ValidationError{Errors: errs}
	}

	offset := (pageNum - 1) * pageSize
	return s.repo.FindAll(ctx, pageSize, offset)
}

func (s *userService) GetUserByID(ctx context.Context, id int64) (*model.User, error) {
	if id < 1 {
		return nil, &ValidationError{Errors: []string{"invalid user id"}}
	}
	return s.repo.FindByID(ctx, id)
}

func (s *userService) CreateUser(ctx context.Context, name string) (*model.User, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, &ValidationError{Errors: []string{"name is required"}}
	}
	if utf8.RuneCountInString(trimmed) > maxNameLength {
		return nil, &ValidationError{Errors: []string{"name must be at most 255 characters"}}
	}

	nowMicro := s.now().UnixMicro()
	return s.repo.Create(ctx, trimmed, nowMicro)
}
