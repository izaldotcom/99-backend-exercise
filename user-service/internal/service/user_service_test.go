package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/99-backend-exercise/user-service/internal/model"
)

type stubUserRepo struct {
	users      []model.User
	lastLimit  int
	lastOffset int
	lastName   string
	lastNow    int64
	findErr    error
}

func (s *stubUserRepo) FindAll(_ context.Context, limit, offset int) ([]model.User, error) {
	s.lastLimit = limit
	s.lastOffset = offset
	return s.users, s.findErr
}

func (s *stubUserRepo) FindByID(_ context.Context, id int64) (*model.User, error) {
	if s.findErr != nil {
		return nil, s.findErr
	}
	for i := range s.users {
		if s.users[i].ID == id {
			u := s.users[i]
			return &u, nil
		}
	}
	return nil, ErrUserNotFound
}

func (s *stubUserRepo) Create(_ context.Context, name string, nowMicro int64) (*model.User, error) {
	s.lastName = name
	s.lastNow = nowMicro
	return &model.User{
		ID:        1,
		Name:      name,
		CreatedAt: nowMicro,
		UpdatedAt: nowMicro,
	}, nil
}

func TestUserService_GetUsersValidation(t *testing.T) {
	repo := &stubUserRepo{users: []model.User{}}
	svc := NewUserService(repo)

	if _, err := svc.GetUsers(context.Background(), 0, 10); err == nil {
		t.Fatal("expected validation error for page_num=0")
	} else {
		var valErr *ValidationError
		if !errors.As(err, &valErr) {
			t.Fatalf("expected ValidationError, got %T", err)
		}
	}

	if _, err := svc.GetUsers(context.Background(), 1, 0); err == nil {
		t.Fatal("expected validation error for page_size=0")
	}

	if _, err := svc.GetUsers(context.Background(), 1, 101); err == nil {
		t.Fatal("expected validation error for page_size=101")
	}

	if _, err := svc.GetUsers(context.Background(), math.MaxInt, 10); err == nil {
		t.Fatal("expected validation error for overflowing page_num")
	}

	if _, err := svc.GetUsers(context.Background(), 2, 5); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.lastLimit != 5 || repo.lastOffset != 5 {
		t.Fatalf("expected limit=5 offset=5, got limit=%d offset=%d", repo.lastLimit, repo.lastOffset)
	}
}

func TestUserService_CreateUser(t *testing.T) {
	repo := &stubUserRepo{}
	fixedTime := time.UnixMicro(1475820997000000)
	svc := &userService{
		repo: repo,
		now:  func() time.Time { return fixedTime },
	}

	if _, err := svc.CreateUser(context.Background(), "   "); err == nil {
		t.Fatal("expected validation error for whitespace name")
	}

	if _, err := svc.CreateUser(context.Background(), strings.Repeat("a", 256)); err == nil {
		t.Fatal("expected validation error for name > 255 runes")
	}

	if _, err := svc.CreateUser(context.Background(), strings.Repeat("é", 255)); err != nil {
		t.Fatalf("expected 255-rune UTF-8 name to succeed, got %v", err)
	}

	user, err := svc.CreateUser(context.Background(), "  Lorel Ipsum  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.Name != "Lorel Ipsum" {
		t.Fatalf("expected trimmed name, got %q", user.Name)
	}
	if user.CreatedAt != 1475820997000000 || user.UpdatedAt != 1475820997000000 {
		t.Fatalf("expected microsecond timestamp 1475820997000000, got %+v", user)
	}
}

func TestUserService_GetUserByID(t *testing.T) {
	repo := &stubUserRepo{
		users: []model.User{{ID: 1, Name: "Suresh"}},
	}
	svc := NewUserService(repo)

	if _, err := svc.GetUserByID(context.Background(), 0); err == nil {
		t.Fatal("expected validation error for id=0")
	}

	if _, err := svc.GetUserByID(context.Background(), 2); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}

	u, err := svc.GetUserByID(context.Background(), 1)
	if err != nil || u.Name != "Suresh" {
		t.Fatalf("expected Suresh, got %+v, err=%v", u, err)
	}
}
