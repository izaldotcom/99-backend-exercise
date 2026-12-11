package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/99-backend-exercise/public-api/internal/client"
	"github.com/99-backend-exercise/public-api/internal/model"
)

type stubListingClient struct {
	listings      []model.Listing
	getErr        error
	createErr     error
	createCalled  atomic.Int32
	createdResult *model.Listing
}

func (s *stubListingClient) GetListings(_ context.Context, _, _ int, _ *int64) ([]model.Listing, error) {
	return s.listings, s.getErr
}

func (s *stubListingClient) CreateListing(_ context.Context, req model.CreateListingRequest) (*model.Listing, error) {
	s.createCalled.Add(1)
	if s.createErr != nil {
		return nil, s.createErr
	}
	if s.createdResult != nil {
		return s.createdResult, nil
	}
	return &model.Listing{
		ID:          143,
		UserID:      req.UserID,
		ListingType: req.ListingType,
		Price:       req.Price,
		CreatedAt:   1475820997000000,
		UpdatedAt:   1475820997000000,
	}, nil
}

type stubUserClient struct {
	users      map[int64]*model.User
	getErr     error
	createErr  error
	getCalls   atomic.Int32
}

func (s *stubUserClient) GetUserByID(_ context.Context, id int64) (*model.User, error) {
	s.getCalls.Add(1)
	if s.getErr != nil {
		return nil, s.getErr
	}
	u, ok := s.users[id]
	if !ok {
		return nil, &client.UpstreamError{
			Service:    "user-service",
			StatusCode: http.StatusNotFound,
			Errors:     []string{"user not found"},
		}
	}
	copyUser := *u
	return &copyUser, nil
}

func (s *stubUserClient) CreateUser(_ context.Context, name string) (*model.User, error) {
	if s.createErr != nil {
		return nil, s.createErr
	}
	return &model.User{
		ID:        1,
		Name:      name,
		CreatedAt: 1475820997000000,
		UpdatedAt: 1475820997000000,
	}, nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestPublicService_GetListings_DeduplicatesAndEnrichesUsers(t *testing.T) {
	lClient := &stubListingClient{
		listings: []model.Listing{
			{ID: 3, UserID: 1, ListingType: "sale", Price: 9000, CreatedAt: 300, UpdatedAt: 300},
			{ID: 2, UserID: 2, ListingType: "rent", Price: 6000, CreatedAt: 200, UpdatedAt: 200},
			{ID: 1, UserID: 1, ListingType: "rent", Price: 5000, CreatedAt: 100, UpdatedAt: 100},
		},
	}
	uClient := &stubUserClient{
		users: map[int64]*model.User{
			1: {ID: 1, Name: "Suresh", CreatedAt: 10, UpdatedAt: 10},
			2: {ID: 2, Name: "Lorel", CreatedAt: 20, UpdatedAt: 20},
		},
	}

	svc := NewPublicService(lClient, uClient, discardLogger())
	res, err := svc.GetListings(context.Background(), 1, 10, nil)
	if err != nil {
		t.Fatalf("GetListings failed: %v", err)
	}
	if len(res) != 3 {
		t.Fatalf("expected 3 listings, got %d", len(res))
	}
	// Verify deduplication: 3 listings across 2 unique users => only 2 user-service calls.
	if got := uClient.getCalls.Load(); got != 2 {
		t.Fatalf("expected 2 deduplicated user fetches, got %d", got)
	}
	// Verify ordering and hydration.
	if res[0].ID != 3 || res[0].User == nil || res[0].User.Name != "Suresh" {
		t.Fatalf("unexpected listing[0]: %+v", res[0])
	}
	if res[1].ID != 2 || res[1].User == nil || res[1].User.Name != "Lorel" {
		t.Fatalf("unexpected listing[1]: %+v", res[1])
	}
	if res[2].ID != 1 || res[2].User == nil || res[2].User.Name != "Suresh" {
		t.Fatalf("unexpected listing[2]: %+v", res[2])
	}
}

func TestPublicService_GetListings_HandlesOrphanedUserGracefully(t *testing.T) {
	lClient := &stubListingClient{
		listings: []model.Listing{
			{ID: 1, UserID: 999, ListingType: "rent", Price: 6000, CreatedAt: 100, UpdatedAt: 100},
		},
	}
	uClient := &stubUserClient{users: map[int64]*model.User{}}

	svc := NewPublicService(lClient, uClient, discardLogger())
	res, err := svc.GetListings(context.Background(), 1, 10, nil)
	if err != nil {
		t.Fatalf("expected graceful degradation on 404 user, got err=%v", err)
	}
	if len(res) != 1 || res[0].User != nil {
		t.Fatalf("expected listing with nil user, got %+v", res)
	}
}

func TestPublicService_GetListings_EmptySkipsUserFetch(t *testing.T) {
	lClient := &stubListingClient{listings: []model.Listing{}}
	uClient := &stubUserClient{}

	svc := NewPublicService(lClient, uClient, discardLogger())
	res, err := svc.GetListings(context.Background(), 1, 10, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res) != 0 || uClient.getCalls.Load() != 0 {
		t.Fatalf("expected 0 listings and 0 user fetches, got %d and %d", len(res), uClient.getCalls.Load())
	}
}

func TestPublicService_CreateListing_ValidatesAndChecksUserExists(t *testing.T) {
	lClient := &stubListingClient{}
	uClient := &stubUserClient{
		users: map[int64]*model.User{
			1: {ID: 1, Name: "Suresh"},
		},
	}
	svc := NewPublicService(lClient, uClient, discardLogger())

	// Invalid input should fail before hitting downstream services.
	_, err := svc.CreateListing(context.Background(), model.CreateListingRequest{
		UserID:      0,
		ListingType: "lease",
		Price:       0,
	})
	var valErr *ValidationError
	if !errors.As(err, &valErr) || len(valErr.Errors) != 3 {
		t.Fatalf("expected 3 validation errors, got %v", err)
	}
	if lClient.createCalled.Load() != 0 {
		t.Fatal("listing client should not be called on validation error")
	}

	// Non-existent user should fail with ValidationError and skip listing creation.
	_, err = svc.CreateListing(context.Background(), model.CreateListingRequest{
		UserID:      999,
		ListingType: "rent",
		Price:       6000,
	})
	if !errors.As(err, &valErr) {
		t.Fatalf("expected ValidationError for missing user, got %v", err)
	}
	if lClient.createCalled.Load() != 0 {
		t.Fatal("listing client should not be called when user does not exist")
	}

	// Valid user and payload should succeed.
	listing, err := svc.CreateListing(context.Background(), model.CreateListingRequest{
		UserID:      1,
		ListingType: "rent",
		Price:       6000,
	})
	if err != nil || listing.ID != 143 {
		t.Fatalf("expected created listing 143, got %+v, err=%v", listing, err)
	}
	if lClient.createCalled.Load() != 1 {
		t.Fatal("expected listing client to be called once")
	}
}

func TestPublicService_GetListings_PaginationBoundsAndCanceledContext(t *testing.T) {
	lClient := &stubListingClient{
		listings: []model.Listing{
			{ID: 1, UserID: 1, ListingType: "rent", Price: 6000, CreatedAt: 100, UpdatedAt: 100},
		},
	}
	uClient := &stubUserClient{
		users: map[int64]*model.User{
			1: {ID: 1, Name: "Suresh"},
		},
	}
	svc := NewPublicService(lClient, uClient, discardLogger())

	var valErr *ValidationError
	if _, err := svc.GetListings(context.Background(), 1, 101, nil); !errors.As(err, &valErr) {
		t.Fatalf("expected ValidationError for page_size > 100, got %v", err)
	}
	if _, err := svc.GetListings(context.Background(), math.MaxInt, 10, nil); !errors.As(err, &valErr) {
		t.Fatalf("expected ValidationError for overflowing page_num, got %v", err)
	}

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := svc.GetListings(canceledCtx, 1, 10, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got res=%+v err=%v", res, err)
	}
	if uClient.getCalls.Load() != 0 {
		t.Fatalf("expected 0 user calls for already-canceled context, got %d", uClient.getCalls.Load())
	}
}

func TestPublicService_CreateUser_MaxNameLength(t *testing.T) {
	svc := NewPublicService(&stubListingClient{}, &stubUserClient{}, discardLogger())

	var valErr *ValidationError
	_, err := svc.CreateUser(context.Background(), model.CreateUserRequest{
		Name: strings.Repeat("a", 256),
	})
	if !errors.As(err, &valErr) {
		t.Fatalf("expected ValidationError for name > 255 chars, got %v", err)
	}
}
